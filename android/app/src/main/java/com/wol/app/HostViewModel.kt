package com.wol.app

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.wol.app.data.Host
import com.wol.app.data.SettingsRepository
import com.wol.app.data.settingsDataStore
import com.wol.app.network.AgentMetricsPayload
import com.wol.app.network.AndroidHostNetworkClient
import com.wol.app.network.HealthCheckResult
import com.wol.app.network.HostNetworkClient
import com.wol.app.network.MetricsFetchResult
import com.wol.app.network.NetworkMath
import com.wol.app.network.ShutdownResult
import com.wol.app.state.HostEvent
import com.wol.app.state.HostMachineState
import com.wol.app.state.HostStateMachine
import com.wol.app.state.HostStatus
import com.wol.app.wol.MacAddress
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

data class HostUiState(
    val host: Host = Host(),
    val machine: HostMachineState = HostMachineState(),
    val detectedBroadcast: String = "",
    val isSettingsOpen: Boolean = false,
    val transitionElapsedSec: Int = 0,
    val wolErrorMessage: String? = null,
    val lastHealthResultText: String = "尚未探測",
    val isLoaded: Boolean = false,
) {
    val effectiveBroadcast: String
        get() = host.broadcastOverride.trim()
            .ifEmpty { detectedBroadcast.ifEmpty { NetworkMath.DEFAULT_BROADCAST_FALLBACK } }

    val isHostConfigured: Boolean
        get() = MacAddress.isValid(host.mac)

    val resolvedIpDisplay: String
        get() {
            val fixed = host.fixedIp.trim()
            if (fixed.isNotEmpty()) return "$fixed（固定 IP）"
            val ip = machine.resolvedIp ?: host.cachedIp
            return ip ?: "尚未解析"
        }

    val activeTargetIp: String?
        get() = host.fixedIp.trim().takeIf { NetworkMath.isValidIpv4(it) }
            ?: machine.resolvedIp?.takeIf { NetworkMath.isValidIpv4(it) }
            ?: host.cachedIp?.takeIf { NetworkMath.isValidIpv4(it) }
}

@Serializable
data class MetricsUiPayload(
    val state: String = "idle", // "idle" | "ok" | "unauthorized" | "unavailable"
    val message: String? = null,
    val data: AgentMetricsPayload? = null,
    val seq: Long = 0L,
)

class HostViewModel(
    application: Application,
) : AndroidViewModel(application) {

    private val settingsRepository = SettingsRepository(application.settingsDataStore)
    private val networkClient: HostNetworkClient = AndroidHostNetworkClient(application)

    private val _uiState = MutableStateFlow(HostUiState())
    val uiState: StateFlow<HostUiState> = _uiState.asStateFlow()

    private val _metricsState = MutableStateFlow(MetricsUiPayload())
    val metricsState: StateFlow<MetricsUiPayload> = _metricsState.asStateFlow()

    private var pollingJob: Job? = null
    private var metricsPollingJob: Job? = null
    private var tickerJob: Job? = null
    private var lastConfigSignature: Pair<String?, String>? = null
    private var isInForeground: Boolean = false
    private var metricsSeq: Long = 0L

    init {
        refreshDetectedBroadcast()
        observeSettings()
        startTicker()
        restartPolling(immediate = true)
    }

    fun setForeground(foreground: Boolean) {
        if (isInForeground == foreground) return
        isInForeground = foreground
        syncMetricsPolling()
    }

    private fun observeSettings() {
        viewModelScope.launch {
            settingsRepository.primaryHostFlow.collect { host ->
                val signature = MacAddress.normalizeOrNull(host.mac) to host.fixedIp.trim()
                val configChanged = lastConfigSignature != null && signature != lastConfigSignature
                lastConfigSignature = signature

                _uiState.update { current ->
                    val nextMachine = if (configChanged) {
                        HostStateMachine.reduce(current.machine, HostEvent.HostConfigChanged)
                    } else {
                        current.machine
                    }
                    current.copy(
                        host = host,
                        machine = nextMachine,
                        isLoaded = true,
                    )
                }

                if (configChanged) {
                    restartPolling(immediate = true)
                }
                syncMetricsPolling()
            }
        }
    }

    fun refreshDetectedBroadcast() {
        val detected = networkClient.detectWifiSubnet()?.broadcastAddress.orEmpty()
        _uiState.update { it.copy(detectedBroadcast = detected) }
    }

    fun openSettings() {
        refreshDetectedBroadcast()
        _uiState.update { it.copy(isSettingsOpen = true) }
    }

    fun closeSettings() {
        _uiState.update { it.copy(isSettingsOpen = false) }
    }

    fun saveHostSettings(
        name: String,
        mac: String,
        fixedIp: String,
        broadcastOverride: String,
        apiKey: String,
        bootTimeoutSec: Int,
    ) {
        val currentHost = _uiState.value.host
        val normalizedMac = MacAddress.normalize(mac)
        val macChanged = MacAddress.normalizeOrNull(currentHost.mac) != normalizedMac
        val trimmedFixedIp = fixedIp.trim()
        val updated = currentHost.copy(
            name = name.trim().ifEmpty { "Windows 主機" },
            mac = normalizedMac,
            fixedIp = trimmedFixedIp,
            broadcastOverride = broadcastOverride.trim(),
            apiKey = apiKey.trim(),
            token = "",
            bootTimeoutSec = bootTimeoutSec.coerceIn(10, 600),
            cachedIp = if (macChanged) null else currentHost.cachedIp,
        )

        viewModelScope.launch {
            settingsRepository.savePrimaryHost(updated)
            _uiState.update { it.copy(isSettingsOpen = false, wolErrorMessage = null) }
            restartPolling(immediate = true)
        }
    }

    fun onPowerButtonPressed() {
        val snapshot = _uiState.value
        if (snapshot.machine.status != HostStatus.OFF) return

        if (!MacAddress.isValid(snapshot.host.mac)) {
            _uiState.update { it.copy(wolErrorMessage = "請先設定有效的主機 MAC 位址") }
            return
        }

        val now = System.currentTimeMillis()
        refreshDetectedBroadcast()
        val broadcast = _uiState.value.effectiveBroadcast

        _uiState.update { current ->
            current.copy(
                machine = HostStateMachine.reduce(
                    current.machine,
                    HostEvent.PowerButtonPressed(nowMs = now),
                ),
                transitionElapsedSec = 0,
                wolErrorMessage = null,
            )
        }
        syncMetricsPolling()

        viewModelScope.launch {
            runCatching {
                networkClient.sendMagicPacket(
                    mac = snapshot.host.mac,
                    broadcastAddress = broadcast,
                )
            }.onFailure { err ->
                _uiState.update {
                    it.copy(wolErrorMessage = "WOL 送出失敗：${err.message ?: "請檢查 Wi-Fi 連線"}")
                }
            }
        }

        restartPolling(immediate = false)
    }

    fun onConfirmShutdown() {
        val snapshot = _uiState.value
        if (snapshot.machine.status != HostStatus.ONLINE) return

        val targetIp = snapshot.activeTargetIp.orEmpty()
        if (!NetworkMath.isValidIpv4(targetIp)) {
            _uiState.update { current ->
                current.copy(
                    machine = HostStateMachine.reduce(
                        current.machine,
                        HostEvent.ShutdownRequestFailed("無法取得主機 IP"),
                    ),
                )
            }
            return
        }

        viewModelScope.launch {
            when (val result = networkClient.requestShutdown(targetIp, snapshot.host.effectiveApiKey)) {
                ShutdownResult.Accepted -> {
                    val now = System.currentTimeMillis()
                    _uiState.update { current ->
                        current.copy(
                            machine = HostStateMachine.reduce(
                                current.machine,
                                HostEvent.ShutdownRequested(nowMs = now),
                            ),
                            transitionElapsedSec = 0,
                            wolErrorMessage = null,
                        )
                    }
                    syncMetricsPolling()
                    restartPolling(immediate = false)
                }

                ShutdownResult.Unauthorized -> {
                    _uiState.update { current ->
                        current.copy(
                            machine = HostStateMachine.reduce(
                                current.machine,
                                HostEvent.ShutdownRequestFailed("API Key 錯誤"),
                            ),
                        )
                    }
                }

                is ShutdownResult.Failure -> {
                    _uiState.update { current ->
                        current.copy(
                            machine = HostStateMachine.reduce(
                                current.machine,
                                HostEvent.ShutdownRequestFailed("連線失敗：${result.reason}"),
                            ),
                        )
                    }
                }
            }
        }
    }

    private fun startTicker() {
        tickerJob?.cancel()
        tickerJob = viewModelScope.launch {
            while (isActive) {
                delay(TICKER_INTERVAL_MS)
                val now = System.currentTimeMillis()
                var statusChanged = false
                _uiState.update { current ->
                    val status = current.machine.status
                    if (status == HostStatus.BOOTING || status == HostStatus.SHUTTING_DOWN) {
                        val nextMachine = HostStateMachine.reduce(
                            current.machine,
                            HostEvent.TimeoutTick(
                                nowMs = now,
                                bootTimeoutSec = current.host.bootTimeoutSec,
                                shutdownTimeoutSec = HostStateMachine.DEFAULT_SHUTDOWN_TIMEOUT_SEC,
                            ),
                        )
                        if (nextMachine.status != status) {
                            statusChanged = true
                        }
                        val startedAt = nextMachine.transitionStartedAtMs ?: now
                        val elapsed = ((now - startedAt) / 1_000L).toInt().coerceAtLeast(0)
                        current.copy(
                            machine = nextMachine,
                            transitionElapsedSec = if (
                                nextMachine.status == HostStatus.BOOTING ||
                                nextMachine.status == HostStatus.SHUTTING_DOWN
                            ) {
                                elapsed
                            } else {
                                0
                            },
                        )
                    } else {
                        current
                    }
                }
                if (statusChanged) {
                    syncMetricsPolling()
                }
            }
        }
    }

    private fun restartPolling(immediate: Boolean) {
        pollingJob?.cancel()
        pollingJob = viewModelScope.launch {
            if (!immediate) {
                delay(HostStateMachine.POLL_INTERVAL_MS)
            }
            while (isActive) {
                val snapshot = _uiState.value
                if (snapshot.isLoaded && snapshot.isHostConfigured) {
                    val outcome = pollAgentHealth(snapshot.host)
                    val now = System.currentTimeMillis()
                    _uiState.update { current ->
                        val event = if (outcome.onlineIp != null) {
                            HostEvent.HealthSucceeded(
                                ip = outcome.onlineIp,
                                nowMs = now,
                                shutdownTimeoutSec = HostStateMachine.DEFAULT_SHUTDOWN_TIMEOUT_SEC,
                            )
                        } else {
                            HostEvent.HealthFailed(
                                nowMs = now,
                                bootTimeoutSec = current.host.bootTimeoutSec,
                            )
                        }
                        val nextMachine = HostStateMachine.reduce(current.machine, event)
                        current.copy(
                            machine = nextMachine,
                            lastHealthResultText = formatHealthSummary(now, outcome.summary),
                            wolErrorMessage = if (nextMachine.status == HostStatus.ONLINE) null else current.wolErrorMessage,
                        )
                    }
                    syncMetricsPolling()
                }
                delay(HostStateMachine.POLL_INTERVAL_MS)
            }
        }
    }

    /**
     * Polls GET /metrics every 2 seconds ONLY while status == ONLINE and Activity is in foreground.
     * Failures never alter the power state machine.
     */
    private fun syncMetricsPolling() {
        val shouldPoll = isInForeground && _uiState.value.machine.status == HostStatus.ONLINE
        if (!shouldPoll) {
            metricsPollingJob?.cancel()
            metricsPollingJob = null
            if (_uiState.value.machine.status != HostStatus.ONLINE && _metricsState.value.state != "idle") {
                _metricsState.value = MetricsUiPayload(
                    state = "idle",
                    message = null,
                    data = null,
                    seq = ++metricsSeq,
                )
            }
            return
        }

        if (metricsPollingJob?.isActive == true) {
            return
        }

        metricsPollingJob = viewModelScope.launch {
            while (isActive && isInForeground && _uiState.value.machine.status == HostStatus.ONLINE) {
                val snapshot = _uiState.value
                val ip = snapshot.activeTargetIp
                if (ip != null) {
                    val nextPayload = when (val res = networkClient.fetchMetrics(ip, snapshot.host.effectiveApiKey)) {
                        is MetricsFetchResult.Success -> MetricsUiPayload(
                            state = "ok",
                            message = null,
                            data = res.payload,
                            seq = ++metricsSeq,
                        )
                        MetricsFetchResult.Unauthorized -> MetricsUiPayload(
                            state = "unauthorized",
                            message = "API Key 錯誤",
                            data = null,
                            seq = ++metricsSeq,
                        )
                        is MetricsFetchResult.Failure -> MetricsUiPayload(
                            state = "unavailable",
                            message = "暫無資料",
                            data = null,
                            seq = ++metricsSeq,
                        )
                    }
                    // Guard against emitting after leaving ONLINE or entering background
                    if (isInForeground && _uiState.value.machine.status == HostStatus.ONLINE) {
                        _metricsState.value = nextPayload
                    }
                }
                delay(METRICS_POLL_INTERVAL_MS)
            }
        }
    }

    /**
     * IP lookup & /health check order:
     * 1. Fixed IP (if configured): query /health directly; never run ARP scan.
     * 2. Cached IP: query /health; on MAC mismatch clear cache and re-resolve via ARP.
     * 3. ARP lookup (only on cache miss, connection failure, or MAC mismatch):
     *    reads /proc/net/arp first, scans subnet at most once every 60s if missing, then verifies via /health.
     */
    private suspend fun pollAgentHealth(host: Host): HealthPollOutcome {
        val fixedIp = host.fixedIp.trim()
        if (NetworkMath.isValidIpv4(fixedIp)) {
            return when (val res = networkClient.checkAgentHealth(fixedIp, host.mac)) {
                is HealthCheckResult.Online ->
                    HealthPollOutcome(res.ip, "200 OK (MAC 相符, ${res.ip}, ${res.hostname})")
                is HealthCheckResult.MacMismatch ->
                    HealthPollOutcome(null, "MAC 不符 (${res.ip} 回報 ${res.reportedMac})")
                is HealthCheckResult.Failure ->
                    HealthPollOutcome(null, "連線失敗 (${res.ip}: ${res.reason})")
            }
        }

        val cachedIp = host.cachedIp?.takeIf { NetworkMath.isValidIpv4(it) }
        var firstFailureSummary: String? = null
        var clearedDueToMismatch = false

        if (cachedIp != null) {
            when (val res = networkClient.checkAgentHealth(cachedIp, host.mac)) {
                is HealthCheckResult.Online -> {
                    return HealthPollOutcome(res.ip, "200 OK (MAC 相符, ${res.ip}, ${res.hostname})")
                }
                is HealthCheckResult.MacMismatch -> {
                    settingsRepository.updateCachedIp(host.id, null)
                    clearedDueToMismatch = true
                    firstFailureSummary = "MAC 不符 (${res.ip} 回報 ${res.reportedMac}，已清快取重查)"
                }
                is HealthCheckResult.Failure -> {
                    firstFailureSummary = "連線失敗 (${res.ip}: ${res.reason})"
                }
            }
        }

        val discoveredIp = networkClient.resolveIpByMac(host.mac, System.currentTimeMillis())
        if (discoveredIp == null) {
            return HealthPollOutcome(
                onlineIp = null,
                summary = firstFailureSummary ?: "ARP 找不到對應 MAC 的 IP",
            )
        }

        if (discoveredIp != cachedIp || clearedDueToMismatch) {
            settingsRepository.updateCachedIp(host.id, discoveredIp)
            return when (val res = networkClient.checkAgentHealth(discoveredIp, host.mac)) {
                is HealthCheckResult.Online ->
                    HealthPollOutcome(res.ip, "200 OK (MAC 相符, ${res.ip}, ${res.hostname})")
                is HealthCheckResult.MacMismatch -> {
                    settingsRepository.updateCachedIp(host.id, null)
                    HealthPollOutcome(null, "MAC 不符 (${res.ip} 回報 ${res.reportedMac})")
                }
                is HealthCheckResult.Failure ->
                    HealthPollOutcome(null, "連線失敗 (${res.ip}: ${res.reason})")
            }
        }

        return HealthPollOutcome(
            onlineIp = null,
            summary = firstFailureSummary ?: "連線失敗 ($discoveredIp)",
        )
    }

    private fun formatHealthSummary(nowMs: Long, summary: String): String {
        val time = SimpleDateFormat("HH:mm:ss", Locale.getDefault()).format(Date(nowMs))
        return "[$time] $summary"
    }

    private data class HealthPollOutcome(
        val onlineIp: String?,
        val summary: String,
    )

    companion object {
        private const val TICKER_INTERVAL_MS = 1_000L
        private const val METRICS_POLL_INTERVAL_MS = 2_000L
    }
}
