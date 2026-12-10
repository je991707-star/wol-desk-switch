package com.wol.rouse.state

enum class HostStatus {
    OFF,
    BOOTING,
    WAITING_LOGIN,
    ONLINE,
    SHUTTING_DOWN,
}

data class HostMachineState(
    val status: HostStatus = HostStatus.OFF,
    val transitionStartedAtMs: Long? = null,
    val consecutiveFailures: Int = 0,
    val errorMessage: String? = null,
    val resolvedIp: String? = null,
    val apiKeyInvalid: Boolean = false,
    val certMismatch: Boolean = false,
) {
    val authBlocked: Boolean
        get() = apiKeyInvalid || certMismatch
}

sealed interface HostEvent {
    data class PowerButtonPressed(val nowMs: Long) : HostEvent
    data class ShutdownRequested(val nowMs: Long) : HostEvent
    data class ShutdownRequestFailed(val errorMessage: String) : HostEvent
    data class HealthSucceeded(val ip: String, val nowMs: Long, val shutdownTimeoutSec: Int) : HostEvent
    data class PingSucceeded(val ip: String, val nowMs: Long, val shutdownTimeoutSec: Int) : HostEvent
    data class HealthFailed(val nowMs: Long, val bootTimeoutSec: Int) : HostEvent
    data class TimeoutTick(val nowMs: Long, val bootTimeoutSec: Int, val shutdownTimeoutSec: Int) : HostEvent
    data object AuthFailed : HostEvent
    data object AuthRecovered : HostEvent
    data object CertMismatch : HostEvent
    data object CertRecovered : HostEvent
    data object ClearError : HostEvent
    data object HostConfigChanged : HostEvent
}

/**
 * Pure Kotlin state machine reducer for host power lifecycle:
 * OFF / BOOTING / WAITING_LOGIN / ONLINE / SHUTTING_DOWN.
 */
object HostStateMachine {
    const val POLL_INTERVAL_MS = 5_000L
    const val DEFAULT_SHUTDOWN_TIMEOUT_SEC = 120
    const val MAX_CONSECUTIVE_FAILURES = 3
    const val BOOT_FAILED_MESSAGE = "開機失敗"
    const val SHUTDOWN_FAILED_MESSAGE = "關機失敗"
    const val API_KEY_INVALID_MESSAGE = "API Key 已失效，請重新掃描"
    const val CERT_MISMATCH_MESSAGE = "主機憑證已變更，請重新掃描"

    fun canOpenDetail(status: HostStatus): Boolean = status == HostStatus.ONLINE

    private fun preservedAuthError(state: HostMachineState): String? = when {
        state.certMismatch -> CERT_MISMATCH_MESSAGE
        state.apiKeyInvalid -> API_KEY_INVALID_MESSAGE
        else -> null
    }

    fun reduce(state: HostMachineState, event: HostEvent): HostMachineState {
        return when (event) {
            HostEvent.HostConfigChanged -> HostMachineState()

            HostEvent.AuthFailed -> state.copy(
                apiKeyInvalid = true,
                errorMessage = if (state.certMismatch) CERT_MISMATCH_MESSAGE else API_KEY_INVALID_MESSAGE,
            )

            HostEvent.AuthRecovered -> {
                val next = state.copy(apiKeyInvalid = false)
                next.copy(
                    errorMessage = if (state.errorMessage == API_KEY_INVALID_MESSAGE) {
                        preservedAuthError(next)
                    } else {
                        state.errorMessage
                    },
                )
            }

            HostEvent.CertMismatch -> state.copy(
                certMismatch = true,
                errorMessage = CERT_MISMATCH_MESSAGE,
            )

            HostEvent.CertRecovered -> {
                val next = state.copy(certMismatch = false)
                next.copy(
                    errorMessage = if (state.errorMessage == CERT_MISMATCH_MESSAGE) {
                        preservedAuthError(next)
                    } else {
                        state.errorMessage
                    },
                )
            }

            HostEvent.ClearError -> state.copy(errorMessage = null)

            is HostEvent.PowerButtonPressed -> {
                if (state.status != HostStatus.OFF) {
                    state
                } else {
                    state.copy(
                        status = HostStatus.BOOTING,
                        transitionStartedAtMs = event.nowMs,
                        consecutiveFailures = 0,
                        errorMessage = preservedAuthError(state),
                    )
                }
            }

            is HostEvent.ShutdownRequested -> {
                if (state.status != HostStatus.ONLINE) {
                    state
                } else {
                    state.copy(
                        status = HostStatus.SHUTTING_DOWN,
                        transitionStartedAtMs = event.nowMs,
                        consecutiveFailures = 0,
                        errorMessage = null,
                    )
                }
            }

            is HostEvent.ShutdownRequestFailed -> {
                if (state.status != HostStatus.ONLINE) {
                    state
                } else {
                    state.copy(errorMessage = event.errorMessage)
                }
            }

            is HostEvent.HealthSucceeded -> {
                when (state.status) {
                    HostStatus.OFF, HostStatus.BOOTING, HostStatus.WAITING_LOGIN -> state.copy(
                        status = HostStatus.ONLINE,
                        transitionStartedAtMs = null,
                        consecutiveFailures = 0,
                        errorMessage = preservedAuthError(state),
                        resolvedIp = event.ip,
                    )

                    HostStatus.ONLINE -> state.copy(
                        consecutiveFailures = 0,
                        resolvedIp = event.ip,
                    )

                    HostStatus.SHUTTING_DOWN -> {
                        val startedAt = state.transitionStartedAtMs ?: event.nowMs
                        val timeoutMs = event.shutdownTimeoutSec.coerceAtLeast(1) * 1_000L
                        if (event.nowMs - startedAt >= timeoutMs) {
                            state.copy(
                                status = HostStatus.ONLINE,
                                transitionStartedAtMs = null,
                                consecutiveFailures = 0,
                                errorMessage = SHUTDOWN_FAILED_MESSAGE,
                                resolvedIp = event.ip,
                            )
                        } else {
                            state.copy(
                                consecutiveFailures = 0,
                                resolvedIp = event.ip,
                            )
                        }
                    }
                }
            }

            is HostEvent.PingSucceeded -> {
                when (state.status) {
                    HostStatus.OFF, HostStatus.BOOTING -> state.copy(
                        status = HostStatus.WAITING_LOGIN,
                        transitionStartedAtMs = null,
                        consecutiveFailures = 0,
                        errorMessage = preservedAuthError(state),
                        resolvedIp = event.ip,
                    )

                    HostStatus.WAITING_LOGIN -> state.copy(
                        consecutiveFailures = 0,
                        resolvedIp = event.ip,
                    )

                    HostStatus.ONLINE -> {
                        val failures = state.consecutiveFailures + 1
                        if (failures >= MAX_CONSECUTIVE_FAILURES) {
                            state.copy(
                                status = HostStatus.WAITING_LOGIN,
                                transitionStartedAtMs = null,
                                consecutiveFailures = 0,
                                errorMessage = preservedAuthError(state),
                                resolvedIp = event.ip,
                            )
                        } else {
                            state.copy(
                                consecutiveFailures = failures,
                                resolvedIp = event.ip,
                            )
                        }
                    }

                    HostStatus.SHUTTING_DOWN -> {
                        val startedAt = state.transitionStartedAtMs ?: event.nowMs
                        val timeoutMs = event.shutdownTimeoutSec.coerceAtLeast(1) * 1_000L
                        if (event.nowMs - startedAt >= timeoutMs) {
                            state.copy(
                                status = HostStatus.WAITING_LOGIN,
                                transitionStartedAtMs = null,
                                consecutiveFailures = 0,
                                errorMessage = SHUTDOWN_FAILED_MESSAGE,
                                resolvedIp = event.ip,
                            )
                        } else {
                            state.copy(
                                consecutiveFailures = 0,
                                resolvedIp = event.ip,
                            )
                        }
                    }
                }
            }

            is HostEvent.HealthFailed -> {
                when (state.status) {
                    HostStatus.OFF -> state

                    HostStatus.BOOTING -> checkBootTimeout(
                        state = state,
                        nowMs = event.nowMs,
                        bootTimeoutSec = event.bootTimeoutSec,
                    )

                    HostStatus.WAITING_LOGIN, HostStatus.ONLINE, HostStatus.SHUTTING_DOWN -> {
                        val failures = state.consecutiveFailures + 1
                        if (failures >= MAX_CONSECUTIVE_FAILURES) {
                            state.copy(
                                status = HostStatus.OFF,
                                transitionStartedAtMs = null,
                                consecutiveFailures = 0,
                                errorMessage = preservedAuthError(state),
                            )
                        } else {
                            state.copy(consecutiveFailures = failures)
                        }
                    }
                }
            }

            is HostEvent.TimeoutTick -> {
                when (state.status) {
                    HostStatus.BOOTING -> checkBootTimeout(
                        state = state,
                        nowMs = event.nowMs,
                        bootTimeoutSec = event.bootTimeoutSec,
                    )

                    HostStatus.SHUTTING_DOWN -> {
                        val startedAt = state.transitionStartedAtMs ?: event.nowMs
                        val timeoutMs = event.shutdownTimeoutSec.coerceAtLeast(1) * 1_000L
                        if (event.nowMs - startedAt >= timeoutMs && state.consecutiveFailures == 0) {
                            state.copy(
                                status = HostStatus.ONLINE,
                                transitionStartedAtMs = null,
                                consecutiveFailures = 0,
                                errorMessage = SHUTDOWN_FAILED_MESSAGE,
                            )
                        } else {
                            state
                        }
                    }

                    HostStatus.OFF, HostStatus.WAITING_LOGIN, HostStatus.ONLINE -> state
                }
            }
        }
    }

    private fun checkBootTimeout(
        state: HostMachineState,
        nowMs: Long,
        bootTimeoutSec: Int,
    ): HostMachineState {
        val startedAt = state.transitionStartedAtMs ?: nowMs
        val timeoutMs = bootTimeoutSec.coerceAtLeast(1) * 1_000L
        return if (nowMs - startedAt >= timeoutMs) {
            state.copy(
                status = HostStatus.OFF,
                transitionStartedAtMs = null,
                consecutiveFailures = 0,
                errorMessage = BOOT_FAILED_MESSAGE,
            )
        } else {
            state
        }
    }
}

/**
 * Pure Kotlin per-host state map helper ensuring events for one host never affect other hosts.
 */
object MultiHostStateReducer {
    fun reduce(
        states: Map<String, HostMachineState>,
        hostId: String,
        event: HostEvent,
    ): Map<String, HostMachineState> {
        val current = states[hostId] ?: HostMachineState()
        val next = HostStateMachine.reduce(current, event)
        if (next == current && hostId in states) return states
        return states + (hostId to next)
    }

    fun syncHosts(
        states: Map<String, HostMachineState>,
        hostIds: Collection<String>,
    ): Map<String, HostMachineState> {
        val idSet = hostIds.toSet()
        val next = LinkedHashMap<String, HostMachineState>(hostIds.size)
        for (id in hostIds) {
            next[id] = states[id] ?: HostMachineState()
        }
        return if (next.keys == idSet && next == states) states else next
    }
}
