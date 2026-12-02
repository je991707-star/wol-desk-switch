package com.wol.app.network

import kotlinx.serialization.Serializable

@Serializable
data class AgentHealthPayload(
    val hostname: String = "",
    val mac: String = "",
    val uptimeSec: Long = 0L,
)

sealed interface HealthCheckResult {
    data class Online(
        val ip: String,
        val hostname: String,
        val mac: String,
        val uptimeSec: Long,
    ) : HealthCheckResult

    data class MacMismatch(
        val ip: String,
        val reportedMac: String,
    ) : HealthCheckResult

    data class Failure(
        val ip: String,
        val reason: String,
    ) : HealthCheckResult
}

sealed interface ShutdownResult {
    data object Accepted : ShutdownResult
    data object Unauthorized : ShutdownResult
    data class Failure(val reason: String) : ShutdownResult
}
