package com.wol.rouse.network

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

@Serializable
data class AgentHealthPayload(
    val hostname: String = "",
    val mac: String = "",
    val uptimeSec: Long = 0L,
)

@Serializable
data class AgentMetricsPayload(
    val ts: String? = null,
    val cpu: CpuMetricsPayload? = null,
    val mem: MemMetricsPayload? = null,
    val gpu: GpuMetricsPayload? = null,
    val disks: List<DiskMetricsPayload>? = null,
    val net: NetMetricsPayload? = null,
    val uptimeSec: Long? = null,
)

@Serializable
data class CpuMetricsPayload(
    val usage: Double? = null,
    val name: String? = null,
)

@Serializable
data class MemMetricsPayload(
    val usedMB: Long? = null,
    val totalMB: Long? = null,
)

@Serializable
data class GpuMetricsPayload(
    val name: String? = null,
    val usage: Double? = null,
    val vramUsedMB: Long? = null,
    val vramTotalMB: Long? = null,
    val tempC: Double? = null,
)

@Serializable
data class DiskMetricsPayload(
    val name: String? = null,
    val usedGB: Double? = null,
    val totalGB: Double? = null,
)

@Serializable
data class NetMetricsPayload(
    val rxKBps: Double? = null,
    val txKBps: Double? = null,
)

object AgentMetricsParser {
    private val json = Json {
        ignoreUnknownKeys = true
    }

    fun parse(rawJson: String): AgentMetricsPayload {
        return json.decodeFromString(rawJson)
    }
}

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

    data class CertMismatch(
        val ip: String,
    ) : HealthCheckResult

    data class Failure(
        val ip: String,
        val reason: String,
    ) : HealthCheckResult
}

sealed interface ShutdownResult {
    data object Accepted : ShutdownResult
    data object Unauthorized : ShutdownResult
    data object CertMismatch : ShutdownResult
    data class Failure(val reason: String) : ShutdownResult
}

sealed interface MetricsFetchResult {
    data class Success(val payload: AgentMetricsPayload) : MetricsFetchResult
    data object Unauthorized : MetricsFetchResult
    data object CertMismatch : MetricsFetchResult
    data class Failure(val reason: String) : MetricsFetchResult
}

sealed interface PingResult {
    data class Reachable(val ip: String, val rttMs: Int?) : PingResult
    data class Unreachable(val ip: String) : PingResult
}

object PingOutputParser {
    private val timeRegex = Regex("""time\s*[=<]\s*([0-9]+(?:\.[0-9]+)?)\s*ms""", RegexOption.IGNORE_CASE)

    fun parseRttMs(output: String): Int? {
        val match = timeRegex.find(output) ?: return null
        val value = match.groupValues.getOrNull(1)?.toDoubleOrNull() ?: return null
        return kotlin.math.round(value).toInt().coerceAtLeast(0)
    }
}
