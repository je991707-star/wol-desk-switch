package com.wol.app.state

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class HostStateMachineTest {
    @Test
    fun pollIntervalsMatchPhase1Spec() {
        assertEquals(5_000L, HostStateMachine.pollIntervalMs(HostStatus.OFF))
        assertEquals(2_000L, HostStateMachine.pollIntervalMs(HostStatus.BOOTING))
        assertEquals(5_000L, HostStateMachine.pollIntervalMs(HostStatus.ONLINE))
    }

    @Test
    fun offToBootingToOnlineHappyPath() {
        var state = HostMachineState()
        assertEquals(HostStatus.OFF, state.status)

        state = HostStateMachine.reduce(state, HostEvent.PowerButtonPressed(nowMs = 1_000L))
        assertEquals(HostStatus.BOOTING, state.status)
        assertEquals(1_000L, state.bootingStartedAtMs)
        assertNull(state.errorMessage)

        // Probe fails before timeout -> remains BOOTING
        state = HostStateMachine.reduce(
            state,
            HostEvent.ProbeFailed(nowMs = 15_000L, bootTimeoutSec = 120),
        )
        assertEquals(HostStatus.BOOTING, state.status)

        // Probe succeeds -> transitions to ONLINE
        state = HostStateMachine.reduce(
            state,
            HostEvent.ProbeSucceeded(ip = "192.168.1.42", nowMs = 20_000L),
        )
        assertEquals(HostStatus.ONLINE, state.status)
        assertEquals("192.168.1.42", state.resolvedIp)
        assertEquals(20_000L, state.onlineSinceMs)
        assertNull(state.bootingStartedAtMs)
        assertEquals(0, state.consecutiveOnlineFailures)
    }

    @Test
    fun bootingTimesOutToOffWithErrorAndClearsOnRetry() {
        var state = HostStateMachine.reduce(
            HostMachineState(),
            HostEvent.PowerButtonPressed(nowMs = 10_000L),
        )

        // Just before 120s timeout
        state = HostStateMachine.reduce(
            state,
            HostEvent.BootTimeoutTick(nowMs = 129_999L, bootTimeoutSec = 120),
        )
        assertEquals(HostStatus.BOOTING, state.status)

        // At 120s timeout
        state = HostStateMachine.reduce(
            state,
            HostEvent.ProbeFailed(nowMs = 130_000L, bootTimeoutSec = 120),
        )
        assertEquals(HostStatus.OFF, state.status)
        assertEquals(HostStateMachine.BOOT_TIMEOUT_ERROR_MESSAGE, state.errorMessage)
        assertNull(state.bootingStartedAtMs)

        // Pressing power again clears error and re-enters BOOTING
        state = HostStateMachine.reduce(state, HostEvent.PowerButtonPressed(nowMs = 140_000L))
        assertEquals(HostStatus.BOOTING, state.status)
        assertNull(state.errorMessage)
    }

    @Test
    fun offDetectsManualBootWhenProbeSucceeds() {
        val state = HostStateMachine.reduce(
            HostMachineState(errorMessage = HostStateMachine.BOOT_TIMEOUT_ERROR_MESSAGE),
            HostEvent.ProbeSucceeded(ip = "192.168.1.77", nowMs = 50_000L),
        )
        assertEquals(HostStatus.ONLINE, state.status)
        assertEquals("192.168.1.77", state.resolvedIp)
        assertEquals(50_000L, state.onlineSinceMs)
        assertNull(state.errorMessage)
    }

    @Test
    fun onlineReturnsToOffAfterThreeConsecutiveFailuresAndResetsOnSuccess() {
        var state = HostStateMachine.reduce(
            HostMachineState(),
            HostEvent.ProbeSucceeded(ip = "192.168.1.42", nowMs = 1_000L),
        )

        // Two transient failures stay ONLINE
        state = HostStateMachine.reduce(state, HostEvent.ProbeFailed(nowMs = 6_000L, bootTimeoutSec = 120))
        assertEquals(HostStatus.ONLINE, state.status)
        assertEquals(1, state.consecutiveOnlineFailures)

        state = HostStateMachine.reduce(state, HostEvent.ProbeFailed(nowMs = 11_000L, bootTimeoutSec = 120))
        assertEquals(HostStatus.ONLINE, state.status)
        assertEquals(2, state.consecutiveOnlineFailures)

        // Success resets failure counter and keeps original onlineSinceMs
        state = HostStateMachine.reduce(state, HostEvent.ProbeSucceeded(ip = "192.168.1.43", nowMs = 16_000L))
        assertEquals(HostStatus.ONLINE, state.status)
        assertEquals(0, state.consecutiveOnlineFailures)
        assertEquals(1_000L, state.onlineSinceMs)
        assertEquals("192.168.1.43", state.resolvedIp)

        // Three consecutive failures transition back to OFF
        state = HostStateMachine.reduce(state, HostEvent.ProbeFailed(nowMs = 21_000L, bootTimeoutSec = 120))
        state = HostStateMachine.reduce(state, HostEvent.ProbeFailed(nowMs = 26_000L, bootTimeoutSec = 120))
        assertEquals(HostStatus.ONLINE, state.status)
        state = HostStateMachine.reduce(state, HostEvent.ProbeFailed(nowMs = 31_000L, bootTimeoutSec = 120))
        assertEquals(HostStatus.OFF, state.status)
        assertNull(state.onlineSinceMs)
        assertEquals(0, state.consecutiveOnlineFailures)
        assertNull(state.errorMessage)
    }

    @Test
    fun hostConfigChangedResetsState() {
        val online = HostStateMachine.reduce(
            HostMachineState(),
            HostEvent.ProbeSucceeded(ip = "192.168.1.42", nowMs = 1_000L),
        )
        val reset = HostStateMachine.reduce(online, HostEvent.HostConfigChanged)
        assertEquals(HostMachineState(), reset)
    }
}
