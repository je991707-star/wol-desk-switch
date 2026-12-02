package com.wol.app.state

enum class HostStatus {
    OFF,
    BOOTING,
    ONLINE,
}

data class HostMachineState(
    val status: HostStatus = HostStatus.OFF,
    val bootingStartedAtMs: Long? = null,
    val onlineSinceMs: Long? = null,
    val consecutiveOnlineFailures: Int = 0,
    val errorMessage: String? = null,
    val resolvedIp: String? = null,
)

sealed interface HostEvent {
    data class PowerButtonPressed(val nowMs: Long) : HostEvent
    data class ProbeSucceeded(val ip: String, val nowMs: Long) : HostEvent
    data class ProbeFailed(val nowMs: Long, val bootTimeoutSec: Int) : HostEvent
    data class BootTimeoutTick(val nowMs: Long, val bootTimeoutSec: Int) : HostEvent
    data object HostConfigChanged : HostEvent
}

/**
 * Pure Kotlin state machine reducer for Phase 1 host lifecycle (OFF / BOOTING / ONLINE).
 */
object HostStateMachine {
    const val OFF_POLL_INTERVAL_MS = 5_000L
    const val BOOTING_POLL_INTERVAL_MS = 2_000L
    const val ONLINE_POLL_INTERVAL_MS = 5_000L
    const val MAX_CONSECUTIVE_ONLINE_FAILURES = 3
    const val BOOT_TIMEOUT_ERROR_MESSAGE = "開機失敗，再按一次"

    fun pollIntervalMs(status: HostStatus): Long = when (status) {
        HostStatus.OFF -> OFF_POLL_INTERVAL_MS
        HostStatus.BOOTING -> BOOTING_POLL_INTERVAL_MS
        HostStatus.ONLINE -> ONLINE_POLL_INTERVAL_MS
    }

    fun reduce(state: HostMachineState, event: HostEvent): HostMachineState {
        return when (event) {
            HostEvent.HostConfigChanged -> HostMachineState()

            is HostEvent.PowerButtonPressed -> {
                if (state.status != HostStatus.OFF) {
                    state
                } else {
                    state.copy(
                        status = HostStatus.BOOTING,
                        bootingStartedAtMs = event.nowMs,
                        onlineSinceMs = null,
                        consecutiveOnlineFailures = 0,
                        errorMessage = null,
                    )
                }
            }

            is HostEvent.ProbeSucceeded -> {
                when (state.status) {
                    HostStatus.OFF, HostStatus.BOOTING -> state.copy(
                        status = HostStatus.ONLINE,
                        bootingStartedAtMs = null,
                        onlineSinceMs = event.nowMs,
                        consecutiveOnlineFailures = 0,
                        errorMessage = null,
                        resolvedIp = event.ip,
                    )

                    HostStatus.ONLINE -> state.copy(
                        consecutiveOnlineFailures = 0,
                        errorMessage = null,
                        resolvedIp = event.ip,
                    )
                }
            }

            is HostEvent.ProbeFailed -> {
                when (state.status) {
                    HostStatus.OFF -> state

                    HostStatus.BOOTING -> checkBootTimeout(
                        state = state,
                        nowMs = event.nowMs,
                        bootTimeoutSec = event.bootTimeoutSec,
                    )

                    HostStatus.ONLINE -> {
                        val failures = state.consecutiveOnlineFailures + 1
                        if (failures >= MAX_CONSECUTIVE_ONLINE_FAILURES) {
                            state.copy(
                                status = HostStatus.OFF,
                                bootingStartedAtMs = null,
                                onlineSinceMs = null,
                                consecutiveOnlineFailures = 0,
                                errorMessage = null,
                            )
                        } else {
                            state.copy(consecutiveOnlineFailures = failures)
                        }
                    }
                }
            }

            is HostEvent.BootTimeoutTick -> {
                if (state.status != HostStatus.BOOTING) {
                    state
                } else {
                    checkBootTimeout(
                        state = state,
                        nowMs = event.nowMs,
                        bootTimeoutSec = event.bootTimeoutSec,
                    )
                }
            }
        }
    }

    private fun checkBootTimeout(
        state: HostMachineState,
        nowMs: Long,
        bootTimeoutSec: Int,
    ): HostMachineState {
        val startedAt = state.bootingStartedAtMs ?: nowMs
        val timeoutMs = bootTimeoutSec.coerceAtLeast(1) * 1000L
        return if (nowMs - startedAt >= timeoutMs) {
            state.copy(
                status = HostStatus.OFF,
                bootingStartedAtMs = null,
                onlineSinceMs = null,
                consecutiveOnlineFailures = 0,
                errorMessage = BOOT_TIMEOUT_ERROR_MESSAGE,
            )
        } else {
            state
        }
    }
}
