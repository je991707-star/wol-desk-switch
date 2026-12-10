package com.wol.rouse.state

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class HostStateMachineTest {
    @Test
    fun offToBootingToOnlineHappyPath() {
        var state = HostMachineState()
        assertEquals(HostStatus.OFF, state.status)

        state = HostStateMachine.reduce(state, HostEvent.PowerButtonPressed(nowMs = 1_000L))
        assertEquals(HostStatus.BOOTING, state.status)
        assertEquals(1_000L, state.transitionStartedAtMs)
        assertNull(state.errorMessage)

        // Health fails before timeout -> remains BOOTING
        state = HostStateMachine.reduce(
            state,
            HostEvent.HealthFailed(nowMs = 15_000L, bootTimeoutSec = 120),
        )
        assertEquals(HostStatus.BOOTING, state.status)

        // Health succeeds -> ONLINE
        state = HostStateMachine.reduce(
            state,
            HostEvent.HealthSucceeded(ip = "192.168.1.109", nowMs = 20_000L, shutdownTimeoutSec = 120),
        )
        assertEquals(HostStatus.ONLINE, state.status)
        assertEquals("192.168.1.109", state.resolvedIp)
        assertNull(state.transitionStartedAtMs)
        assertEquals(0, state.consecutiveFailures)
    }

    @Test
    fun bootingTimesOutToOffWithErrorAndClearsOnRetry() {
        var state = HostStateMachine.reduce(
            HostMachineState(),
            HostEvent.PowerButtonPressed(nowMs = 10_000L),
        )

        state = HostStateMachine.reduce(
            state,
            HostEvent.TimeoutTick(nowMs = 129_999L, bootTimeoutSec = 120, shutdownTimeoutSec = 120),
        )
        assertEquals(HostStatus.BOOTING, state.status)

        state = HostStateMachine.reduce(
            state,
            HostEvent.HealthFailed(nowMs = 130_000L, bootTimeoutSec = 120),
        )
        assertEquals(HostStatus.OFF, state.status)
        assertEquals(HostStateMachine.BOOT_FAILED_MESSAGE, state.errorMessage)
        assertNull(state.transitionStartedAtMs)

        // Pressing power again clears error and re-enters BOOTING
        state = HostStateMachine.reduce(state, HostEvent.PowerButtonPressed(nowMs = 140_000L))
        assertEquals(HostStatus.BOOTING, state.status)
        assertNull(state.errorMessage)
    }

    @Test
    fun offDetectsManualBootWhenHealthSucceeds() {
        val state = HostStateMachine.reduce(
            HostMachineState(errorMessage = HostStateMachine.BOOT_FAILED_MESSAGE),
            HostEvent.HealthSucceeded(ip = "192.168.1.109", nowMs = 50_000L, shutdownTimeoutSec = 120),
        )
        assertEquals(HostStatus.ONLINE, state.status)
        assertEquals("192.168.1.109", state.resolvedIp)
        assertNull(state.errorMessage)
    }

    @Test
    fun onlineReturnsToOffAfterThreeConsecutiveFailuresAndResetsOnSuccess() {
        var state = HostStateMachine.reduce(
            HostMachineState(),
            HostEvent.HealthSucceeded(ip = "192.168.1.109", nowMs = 1_000L, shutdownTimeoutSec = 120),
        )

        state = HostStateMachine.reduce(state, HostEvent.HealthFailed(nowMs = 6_000L, bootTimeoutSec = 120))
        state = HostStateMachine.reduce(state, HostEvent.HealthFailed(nowMs = 11_000L, bootTimeoutSec = 120))
        assertEquals(HostStatus.ONLINE, state.status)
        assertEquals(2, state.consecutiveFailures)

        // Single success resets failure count
        state = HostStateMachine.reduce(
            state,
            HostEvent.HealthSucceeded(ip = "192.168.1.110", nowMs = 16_000L, shutdownTimeoutSec = 120),
        )
        assertEquals(HostStatus.ONLINE, state.status)
        assertEquals(0, state.consecutiveFailures)
        assertEquals("192.168.1.110", state.resolvedIp)

        // Three consecutive failures -> OFF
        state = HostStateMachine.reduce(state, HostEvent.HealthFailed(nowMs = 21_000L, bootTimeoutSec = 120))
        state = HostStateMachine.reduce(state, HostEvent.HealthFailed(nowMs = 26_000L, bootTimeoutSec = 120))
        assertEquals(HostStatus.ONLINE, state.status)
        state = HostStateMachine.reduce(state, HostEvent.HealthFailed(nowMs = 31_000L, bootTimeoutSec = 120))
        assertEquals(HostStatus.OFF, state.status)
        assertEquals(0, state.consecutiveFailures)
        assertNull(state.errorMessage)
    }

    @Test
    fun shutdownHappyPathTransitionsToOffAfterThreeFailures() {
        var state = HostStateMachine.reduce(
            HostMachineState(),
            HostEvent.HealthSucceeded(ip = "192.168.1.109", nowMs = 1_000L, shutdownTimeoutSec = 120),
        )

        state = HostStateMachine.reduce(state, HostEvent.ShutdownRequested(nowMs = 10_000L))
        assertEquals(HostStatus.SHUTTING_DOWN, state.status)
        assertEquals(10_000L, state.transitionStartedAtMs)

        // Host still responds during 10s shutdown countdown -> stays SHUTTING_DOWN
        state = HostStateMachine.reduce(
            state,
            HostEvent.HealthSucceeded(ip = "192.168.1.109", nowMs = 15_000L, shutdownTimeoutSec = 120),
        )
        assertEquals(HostStatus.SHUTTING_DOWN, state.status)

        // 3 consecutive health failures -> OFF
        state = HostStateMachine.reduce(state, HostEvent.HealthFailed(nowMs = 25_000L, bootTimeoutSec = 120))
        state = HostStateMachine.reduce(state, HostEvent.HealthFailed(nowMs = 30_000L, bootTimeoutSec = 120))
        assertEquals(HostStatus.SHUTTING_DOWN, state.status)
        state = HostStateMachine.reduce(state, HostEvent.HealthFailed(nowMs = 35_000L, bootTimeoutSec = 120))
        assertEquals(HostStatus.OFF, state.status)
        assertNull(state.transitionStartedAtMs)
        assertNull(state.errorMessage)
    }

    @Test
    fun shutdownTimesOutBackToOnlineWithErrorWhenHostStillResponds() {
        var state = HostStateMachine.reduce(
            HostMachineState(),
            HostEvent.HealthSucceeded(ip = "192.168.1.109", nowMs = 1_000L, shutdownTimeoutSec = 120),
        )
        state = HostStateMachine.reduce(state, HostEvent.ShutdownRequested(nowMs = 10_000L))

        // Still healthy after 120s -> returns to ONLINE with "關機失敗"
        state = HostStateMachine.reduce(
            state,
            HostEvent.HealthSucceeded(ip = "192.168.1.109", nowMs = 130_000L, shutdownTimeoutSec = 120),
        )
        assertEquals(HostStatus.ONLINE, state.status)
        assertEquals(HostStateMachine.SHUTDOWN_FAILED_MESSAGE, state.errorMessage)
        assertNull(state.transitionStartedAtMs)
    }

    @Test
    fun shutdownRequestErrorKeepsOnlineAndDisplaysMessage() {
        var state = HostStateMachine.reduce(
            HostMachineState(),
            HostEvent.HealthSucceeded(ip = "192.168.1.109", nowMs = 1_000L, shutdownTimeoutSec = 120),
        )
        state = HostStateMachine.reduce(state, HostEvent.ShutdownRequestFailed("API Key 錯誤"))
        assertEquals(HostStatus.ONLINE, state.status)
        assertEquals("API Key 錯誤", state.errorMessage)
    }

    @Test
    fun hostConfigChangedResetsState() {
        val online = HostStateMachine.reduce(
            HostMachineState(),
            HostEvent.HealthSucceeded(ip = "192.168.1.109", nowMs = 1_000L, shutdownTimeoutSec = 120),
        )
        val reset = HostStateMachine.reduce(online, HostEvent.HostConfigChanged)
        assertEquals(HostMachineState(), reset)
    }

    @Test
    fun bootingEntersWaitingLoginOnPingThenOnlineOnHealth() {
        var state = HostStateMachine.reduce(
            HostMachineState(),
            HostEvent.PowerButtonPressed(nowMs = 1_000L),
        )
        assertEquals(HostStatus.BOOTING, state.status)

        // Windows booted to login screen -> ping responds while /health fails
        state = HostStateMachine.reduce(
            state,
            HostEvent.PingSucceeded(ip = "192.168.1.109", nowMs = 20_000L, shutdownTimeoutSec = 120),
        )
        assertEquals(HostStatus.WAITING_LOGIN, state.status)
        assertEquals("192.168.1.109", state.resolvedIp)
        assertNull(state.transitionStartedAtMs)
        assertNull(state.errorMessage)

        // User logs in -> /health returns 200 OK -> ONLINE
        state = HostStateMachine.reduce(
            state,
            HostEvent.HealthSucceeded(ip = "192.168.1.109", nowMs = 40_000L, shutdownTimeoutSec = 120),
        )
        assertEquals(HostStatus.ONLINE, state.status)
    }

    @Test
    fun waitingLoginReturnsToOffAfterThreeFailuresAndOnlineFallsBackToWaitingLogin() {
        // OFF detects PC already at login screen via ping
        var state = HostStateMachine.reduce(
            HostMachineState(),
            HostEvent.PingSucceeded(ip = "192.168.1.109", nowMs = 5_000L, shutdownTimeoutSec = 120),
        )
        assertEquals(HostStatus.WAITING_LOGIN, state.status)

        // 3 consecutive full failures -> OFF
        state = HostStateMachine.reduce(state, HostEvent.HealthFailed(nowMs = 10_000L, bootTimeoutSec = 120))
        state = HostStateMachine.reduce(state, HostEvent.HealthFailed(nowMs = 15_000L, bootTimeoutSec = 120))
        assertEquals(HostStatus.WAITING_LOGIN, state.status)
        state = HostStateMachine.reduce(state, HostEvent.HealthFailed(nowMs = 20_000L, bootTimeoutSec = 120))
        assertEquals(HostStatus.OFF, state.status)

        // ONLINE + 3 consecutive health failures while ping still succeeds -> WAITING_LOGIN
        state = HostStateMachine.reduce(
            HostMachineState(),
            HostEvent.HealthSucceeded(ip = "192.168.1.109", nowMs = 30_000L, shutdownTimeoutSec = 120),
        )
        state = HostStateMachine.reduce(state, HostEvent.PingSucceeded("192.168.1.109", 35_000L, 120))
        state = HostStateMachine.reduce(state, HostEvent.PingSucceeded("192.168.1.109", 40_000L, 120))
        assertEquals(HostStatus.ONLINE, state.status)
        state = HostStateMachine.reduce(state, HostEvent.PingSucceeded("192.168.1.109", 45_000L, 120))
        assertEquals(HostStatus.WAITING_LOGIN, state.status)
    }

    @Test
    fun multiHostStatesAreIsolatedAndOneBootFailureDoesNotAffectAnother() {
        val hostA = "11111111-1111-4111-8111-111111111111"
        val hostB = "22222222-2222-4222-8222-222222222222"

        var states = MultiHostStateReducer.syncHosts(emptyMap(), listOf(hostA, hostB))
        assertEquals(HostStatus.OFF, states[hostA]?.status)
        assertEquals(HostStatus.OFF, states[hostB]?.status)

        // Both hosts start booting independently
        states = MultiHostStateReducer.reduce(states, hostA, HostEvent.PowerButtonPressed(nowMs = 1_000L))
        states = MultiHostStateReducer.reduce(states, hostB, HostEvent.PowerButtonPressed(nowMs = 2_000L))
        assertEquals(HostStatus.BOOTING, states[hostA]?.status)
        assertEquals(HostStatus.BOOTING, states[hostB]?.status)

        // Host A comes ONLINE while Host B times out with boot failure
        states = MultiHostStateReducer.reduce(
            states,
            hostA,
            HostEvent.HealthSucceeded(ip = "192.168.1.101", nowMs = 20_000L, shutdownTimeoutSec = 120),
        )
        states = MultiHostStateReducer.reduce(
            states,
            hostB,
            HostEvent.TimeoutTick(nowMs = 130_000L, bootTimeoutSec = 90, shutdownTimeoutSec = 120),
        )

        assertEquals(HostStatus.ONLINE, states[hostA]?.status)
        assertEquals("192.168.1.101", states[hostA]?.resolvedIp)
        assertNull(states[hostA]?.errorMessage)

        assertEquals(HostStatus.OFF, states[hostB]?.status)
        assertEquals(HostStateMachine.BOOT_FAILED_MESSAGE, states[hostB]?.errorMessage)

        // Clearing error on Host B leaves Host A untouched
        states = MultiHostStateReducer.reduce(states, hostB, HostEvent.ClearError)
        assertNull(states[hostB]?.errorMessage)
        assertEquals(HostStatus.ONLINE, states[hostA]?.status)
    }

    @Test
    fun authFailedMarksApiKeyInvalidWithoutAffectingPowerStatusAndRecoversOnRescan() {
        // Host comes ONLINE via /health
        var state = HostStateMachine.reduce(
            HostMachineState(),
            HostEvent.HealthSucceeded(ip = "192.168.1.105", nowMs = 1_000L, shutdownTimeoutSec = 120),
        )
        assertEquals(HostStatus.ONLINE, state.status)
        assertFalse(state.apiKeyInvalid)

        // 401 on /metrics or /power/shutdown -> apiKeyInvalid=true, status stays ONLINE
        state = HostStateMachine.reduce(state, HostEvent.AuthFailed)
        assertEquals(HostStatus.ONLINE, state.status)
        assertTrue(state.apiKeyInvalid)
        assertEquals(HostStateMachine.API_KEY_INVALID_MESSAGE, state.errorMessage)

        // Subsequent /health and ping transitions still work normally while preserving apiKeyInvalid
        state = HostStateMachine.reduce(state, HostEvent.HealthFailed(nowMs = 6_000L, bootTimeoutSec = 90))
        state = HostStateMachine.reduce(state, HostEvent.HealthFailed(nowMs = 11_000L, bootTimeoutSec = 90))
        state = HostStateMachine.reduce(state, HostEvent.HealthFailed(nowMs = 16_000L, bootTimeoutSec = 90))
        assertEquals(HostStatus.OFF, state.status)
        assertTrue(state.apiKeyInvalid)
        assertEquals(HostStateMachine.API_KEY_INVALID_MESSAGE, state.errorMessage)

        state = HostStateMachine.reduce(
            state,
            HostEvent.PingSucceeded(ip = "192.168.1.105", nowMs = 21_000L, shutdownTimeoutSec = 120),
        )
        assertEquals(HostStatus.WAITING_LOGIN, state.status)
        assertTrue(state.apiKeyInvalid)

        state = HostStateMachine.reduce(
            state,
            HostEvent.HealthSucceeded(ip = "192.168.1.105", nowMs = 26_000L, shutdownTimeoutSec = 120),
        )
        assertEquals(HostStatus.ONLINE, state.status)
        assertTrue(state.apiKeyInvalid)
        assertEquals(HostStateMachine.API_KEY_INVALID_MESSAGE, state.errorMessage)

        // Rescan QR -> AuthRecovered clears apiKeyInvalid and errorMessage while keeping ONLINE
        state = HostStateMachine.reduce(state, HostEvent.AuthRecovered)
        assertEquals(HostStatus.ONLINE, state.status)
        assertFalse(state.apiKeyInvalid)
        assertNull(state.errorMessage)
    }

    @Test
    fun authFailedIsIsolatedPerHostInMultiHostReducer() {
        val hostA = "11111111-1111-4111-8111-111111111111"
        val hostB = "22222222-2222-4222-8222-222222222222"

        var states = MultiHostStateReducer.syncHosts(emptyMap(), listOf(hostA, hostB))
        states = MultiHostStateReducer.reduce(
            states,
            hostA,
            HostEvent.HealthSucceeded(ip = "192.168.1.101", nowMs = 1_000L, shutdownTimeoutSec = 120),
        )
        states = MultiHostStateReducer.reduce(
            states,
            hostB,
            HostEvent.HealthSucceeded(ip = "192.168.1.102", nowMs = 1_000L, shutdownTimeoutSec = 120),
        )

        states = MultiHostStateReducer.reduce(states, hostA, HostEvent.AuthFailed)
        assertTrue(states[hostA]?.apiKeyInvalid == true)
        assertEquals(HostStateMachine.API_KEY_INVALID_MESSAGE, states[hostA]?.errorMessage)
        assertFalse(states[hostB]?.apiKeyInvalid == true)
        assertNull(states[hostB]?.errorMessage)
    }

    @Test
    fun certMismatchBlocksAuthRequestsPreservesErrorAndRecoversOnRescan() {
        var state = HostStateMachine.reduce(
            HostMachineState(),
            HostEvent.HealthSucceeded(ip = "192.168.1.105", nowMs = 1_000L, shutdownTimeoutSec = 120),
        )
        assertEquals(HostStatus.ONLINE, state.status)
        assertFalse(state.certMismatch)
        assertFalse(state.authBlocked)

        state = HostStateMachine.reduce(state, HostEvent.CertMismatch)
        assertTrue(state.certMismatch)
        assertTrue(state.authBlocked)
        assertEquals(HostStateMachine.CERT_MISMATCH_MESSAGE, state.errorMessage)

        // Ping / OFF transitions preserve certMismatch error (never silently clears)
        state = HostStateMachine.reduce(state, HostEvent.PingSucceeded("192.168.1.105", 6_000L, 120))
        state = HostStateMachine.reduce(state, HostEvent.PingSucceeded("192.168.1.105", 11_000L, 120))
        state = HostStateMachine.reduce(state, HostEvent.PingSucceeded("192.168.1.105", 16_000L, 120))
        assertEquals(HostStatus.WAITING_LOGIN, state.status)
        assertTrue(state.certMismatch)
        assertEquals(HostStateMachine.CERT_MISMATCH_MESSAGE, state.errorMessage)

        // Rescan QR with updated fingerprint -> CertRecovered clears certMismatch and message
        state = HostStateMachine.reduce(state, HostEvent.CertRecovered)
        assertFalse(state.certMismatch)
        assertFalse(state.authBlocked)
        assertNull(state.errorMessage)
    }

    @Test
    fun onlyOnlineStatusCanOpenDetailScreen() {
        assertTrue(HostStateMachine.canOpenDetail(HostStatus.ONLINE))
        assertFalse(HostStateMachine.canOpenDetail(HostStatus.OFF))
        assertFalse(HostStateMachine.canOpenDetail(HostStatus.BOOTING))
        assertFalse(HostStateMachine.canOpenDetail(HostStatus.WAITING_LOGIN))
        assertFalse(HostStateMachine.canOpenDetail(HostStatus.SHUTTING_DOWN))
    }
}
