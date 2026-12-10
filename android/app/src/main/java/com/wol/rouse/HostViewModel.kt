package com.wol.rouse

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.wol.rouse.data.AddOrUpdateHostResult
import com.wol.rouse.data.Host
import com.wol.rouse.data.SettingsRepository
import com.wol.rouse.data.settingsDataStore
import com.wol.rouse.network.AgentMetricsPayload
import com.wol.rouse.network.AndroidHostNetworkClient
import com.wol.rouse.network.HealthCheckResult
import com.wol.rouse.network.HostNetworkClient
import com.wol.rouse.network.MetricsFetchResult
import com.wol.rouse.network.NetworkMath
import com.wol.rouse.network.PingResult
import com.wol.rouse.network.ShutdownResult
import com.wol.rouse.state.HostEvent
import com.wol.rouse.state.HostMachineState
import com.wol.rouse.state.HostStateMachine
import com.wol.rouse.state.HostStatus
import com.wol.rouse.state.MultiHostStateReducer
import com.wol.rouse.wol.MacAddress
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

enum class AppScreen {
    LIST,
    DETAIL,
    SETTINGS,
    ADD_HOST,
}

data class HostDiagnostics(
    val transitionElapsedSec: Int = 0,
    val wolErrorMessage: String? = null,
    val lastPingText: String = "尚未探測",
    val lastHealthResultText: String = "尚未探測",
)

data class AppUiState(
    val hosts: List<Host> = emptyList(),
    val machines: Map<String, HostMachineState> = emptyMap(),
    val diagnostics: Map<String, HostDiagnostics> = emptyMap(),
    val screen: AppScreen = AppScreen.LIST,
    val selectedHostId: String? = null,
    val detectedBroadcast: String = "",
    val wifiConnected: Boolean = true,
    val toastMessage: String? = null,
    val toastSeq: Long = 0L,
    val isLoaded: Boolean = false,
) {
    fun hostById(hostId: String?): Host? = hosts.firstOrNull { it.id == hostId }

    fun machineFor(hostId: String): HostMachineState = machines[hostId] ?: HostMachineState()

    fun diagnosticsFor(hostId: String): HostDiagnostics = diagnostics[hostId] ?: HostDiagnostics()

    fun effectiveBroadcastFor(host: Host): String =
        host.broadcastOverride.trim()
            .ifEmpty { detectedBroadcast.ifEmpty { NetworkMath.DEFAULT_BROADCAST_FALLBACK } }

    fun resolvedIpDisplayFor(host: Host): String {
        val fixed = host.fixedIp.trim()
        if (fixed.isNotEmpty()) return fixed
        val ip = machineFor(host.id).resolvedIp ?: host.cachedIp
        return ip ?: "尚未解析"
    }

    fun activeTargetIpFor(host: Host): String? =
        host.fixedIp.trim().takeIf { NetworkMath.isValidIpv4(it) }
            ?: machineFor(host.id).resolvedIp?.takeIf { NetworkMath.isValidIpv4(it) }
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

    private val _uiState = MutableStateFlow(AppUiState())
    val uiState: StateFlow<AppUiState> = _uiState.asStateFlow()

    private val _metricsState = MutableStateFlow<Map<String, MetricsUiPayload>>(emptyMap())
    val metricsState: StateFlow<Map<String, MetricsUiPayload>> = _metricsState.asStateFlow()

    private data class HostConfigSignature(
        val mac: String?,
        val fixedIp: String,
        val apiKey: String,
        val certSha256: String,
    )

    private val healthPollingJobs = mutableMapOf<String, Job>()
    private val metricsPollingJobs = mutableMapOf<String, Pair<Long, Job>>() // hostId -> (intervalMs, Job)
    private var tickerJob: Job? = null
    private val lastConfigSignatures = mutableMapOf<String, HostConfigSignature>()
    private var isInForeground: Boolean = false
    private var metricsSeq: Long = 0L
    private var toastSeq: Long = 0L
    private var initialRouteApplied: Boolean = false

    init {
        viewModelScope.launch {
            settingsRepository.ensureMigrated()
            observeSettings()
        }
        refreshDetectedBroadcastAsync()
        startTicker()
    }

    fun setForeground(foreground: Boolean) {
        if (isInForeground == foreground) return
        isInForeground = foreground
        if (foreground) {
            refreshDetectedBroadcastAsync()
            syncHealthPolling(immediate = true)
            syncMetricsPolling()
        } else {
            stopAllPolling()
        }
    }

    private fun observeSettings() {
        viewModelScope.launch {
            settingsRepository.hostsFlow.collect { hosts ->
                val hostIds = hosts.map { it.id }
                val changedIds = mutableSetOf<String>()
                val keyChangedIds = mutableSetOf<String>()
                val certChangedIds = mutableSetOf<String>()

                for (host in hosts) {
                    val sig = HostConfigSignature(
                        mac = MacAddress.normalizeOrNull(host.mac),
                        fixedIp = host.fixedIp.trim(),
                        apiKey = host.effectiveApiKey,
                        certSha256 = host.normalizedCertSha256,
                    )
                    val prev = lastConfigSignatures[host.id]
                    if (prev != null) {
                        if (prev.mac != sig.mac || prev.fixedIp != sig.fixedIp) {
                            changedIds.add(host.id)
                        } else {
                            if (prev.apiKey != sig.apiKey) {
                                keyChangedIds.add(host.id)
                            }
                            if (prev.certSha256 != sig.certSha256) {
                                certChangedIds.add(host.id)
                            }
                        }
                    }
                    lastConfigSignatures[host.id] = sig
                }
                lastConfigSignatures.keys.retainAll(hostIds.toSet())

                _uiState.update { current ->
                    var nextMachines = MultiHostStateReducer.syncHosts(current.machines, hostIds)
                    for (id in changedIds) {
                        nextMachines = MultiHostStateReducer.reduce(nextMachines, id, HostEvent.HostConfigChanged)
                    }
                    for (id in keyChangedIds) {
                        nextMachines = MultiHostStateReducer.reduce(nextMachines, id, HostEvent.AuthRecovered)
                    }
                    for (id in certChangedIds) {
                        nextMachines = MultiHostStateReducer.reduce(nextMachines, id, HostEvent.CertRecovered)
                    }

                    val nextDiag = LinkedHashMap<String, HostDiagnostics>(hosts.size)
                    for (id in hostIds) {
                        nextDiag[id] = if (id in changedIds) HostDiagnostics() else (current.diagnostics[id] ?: HostDiagnostics())
                    }

                    var nextScreen = current.screen
                    var nextSelected = current.selectedHostId
                    if (!initialRouteApplied) {
                        initialRouteApplied = true
                        nextScreen = AppScreen.LIST
                        nextSelected = hosts.firstOrNull()?.id
                    } else {
                        if (nextSelected != null && hosts.none { it.id == nextSelected }) {
                            nextSelected = hosts.firstOrNull()?.id
                            if (nextScreen == AppScreen.DETAIL || nextScreen == AppScreen.SETTINGS) {
                                nextScreen = AppScreen.LIST
                            }
                        }
                        if (hosts.isEmpty() && nextScreen != AppScreen.ADD_HOST) {
                            nextScreen = AppScreen.LIST
                            nextSelected = null
                        }
                    }

                    current.copy(
                        hosts = hosts,
                        machines = nextMachines,
                        diagnostics = nextDiag,
                        screen = nextScreen,
                        selectedHostId = nextSelected,
                        isLoaded = true,
                    )
                }

                // Prune stale metrics entries for deleted hosts and reset blocked entries on key/cert update
                _metricsState.update { map ->
                    val filtered = map.filterKeys { it in hostIds }.toMutableMap()
                    for (id in (keyChangedIds + certChangedIds)) {
                        val st = filtered[id]?.state
                        if (st == "unauthorized" || st == "cert_mismatch") {
                            filtered[id] = MetricsUiPayload(state = "idle", seq = ++metricsSeq)
                        }
                    }
                    filtered.toMap()
                }

                if (isInForeground) {
                    syncHealthPolling(immediate = changedIds.isNotEmpty() || certChangedIds.isNotEmpty())
                    syncMetricsPolling()
                }
            }
        }
    }

    fun refreshDetectedBroadcast() {
        val wifiOk = networkClient.isWifiConnected()
        val detected = if (wifiOk) networkClient.detectWifiSubnet()?.broadcastAddress.orEmpty() else ""
        _uiState.update { it.copy(detectedBroadcast = detected, wifiConnected = wifiOk) }
    }

    private fun refreshDetectedBroadcastAsync() {
        viewModelScope.launch {
            val (wifiOk, detected) = withContext(Dispatchers.IO) {
                val ok = networkClient.isWifiConnected()
                val bcast = if (ok) networkClient.detectWifiSubnet()?.broadcastAddress.orEmpty() else ""
                ok to bcast
            }
            _uiState.update { it.copy(detectedBroadcast = detected, wifiConnected = wifiOk) }
        }
    }

    fun onWifiConnectivityChanged(connected: Boolean) {
        val wasConnected = _uiState.value.wifiConnected
        _uiState.update { it.copy(wifiConnected = connected) }
        if (connected) {
            refreshDetectedBroadcastAsync()
            if (!wasConnected && isInForeground) {
                refreshAllHosts()
            }
        }
    }

    fun refreshWifiState() {
        viewModelScope.launch {
            val connected = withContext(Dispatchers.IO) { networkClient.isWifiConnected() }
            onWifiConnectivityChanged(connected)
        }
    }

    fun refreshAllHosts() {
        refreshDetectedBroadcastAsync()
        if (!isInForeground) return
        syncHealthPolling(immediate = true, forceSubnetScan = true)
        for ((_, job) in metricsPollingJobs.values) {
            job.cancel()
        }
        metricsPollingJobs.clear()
        syncMetricsPolling()
    }

    fun selectHost(hostId: String) {
        val snap = _uiState.value
        if (snap.hostById(hostId) == null) return
        if (!HostStateMachine.canOpenDetail(snap.machineFor(hostId).status)) return
        _uiState.update {
            it.copy(
                selectedHostId = hostId,
                screen = AppScreen.DETAIL,
            )
        }
        syncMetricsPolling()
    }

    fun openList() {
        _uiState.update { it.copy(screen = AppScreen.LIST) }
        syncMetricsPolling()
    }

    fun openSettings(hostId: String) {
        if (_uiState.value.hostById(hostId) == null) return
        refreshDetectedBroadcast()
        _uiState.update {
            it.copy(
                selectedHostId = hostId,
                screen = AppScreen.SETTINGS,
            )
        }
        syncMetricsPolling()
    }

    fun openAddHost() {
        refreshDetectedBroadcast()
        _uiState.update { it.copy(screen = AppScreen.ADD_HOST) }
        syncMetricsPolling()
    }

    /**
     * Handles back navigation across screens; returns true if consumed internally.
     */
    fun navigateBack(): Boolean {
        val snap = _uiState.value
        return when (snap.screen) {
            AppScreen.SETTINGS -> {
                _uiState.update { it.copy(screen = AppScreen.DETAIL) }
                syncMetricsPolling()
                true
            }
            AppScreen.ADD_HOST -> {
                _uiState.update { it.copy(screen = AppScreen.LIST) }
                syncMetricsPolling()
                true
            }
            AppScreen.DETAIL -> {
                _uiState.update { it.copy(screen = AppScreen.LIST) }
                syncMetricsPolling()
                true
            }
            AppScreen.LIST -> false
        }
    }

    fun addHost(
        name: String,
        mac: String,
        fixedIp: String,
        broadcastOverride: String,
        apiKey: String,
        certSha256: String = "",
        bootTimeoutSec: Int,
    ) {
        if (!MacAddress.isValid(mac)) return
        val draft = Host(
            name = name.trim().ifEmpty { "Windows 主機" },
            mac = MacAddress.normalize(mac),
            fixedIp = fixedIp.trim(),
            broadcastOverride = broadcastOverride.trim(),
            apiKey = apiKey.trim(),
            certSha256 = certSha256.trim(),
            bootTimeoutSec = bootTimeoutSec.coerceIn(10, 600),
        )
        viewModelScope.launch {
            when (val res = settingsRepository.addOrUpdateByMac(draft)) {
                is AddOrUpdateHostResult.UpdatedExisting -> {
                    _uiState.update { current ->
                        var nextMachines = MultiHostStateReducer.reduce(current.machines, res.host.id, HostEvent.AuthRecovered)
                        nextMachines = MultiHostStateReducer.reduce(nextMachines, res.host.id, HostEvent.CertRecovered)
                        current.copy(
                            machines = nextMachines,
                            selectedHostId = res.host.id,
                            screen = AppScreen.DETAIL,
                            toastMessage = "已更新：${res.host.name}",
                            toastSeq = ++toastSeq,
                        )
                    }
                    _metricsState.update { map ->
                        val st = map[res.host.id]?.state
                        if (st == "unauthorized" || st == "cert_mismatch") {
                            map + (res.host.id to MetricsUiPayload(state = "idle", seq = ++metricsSeq))
                        } else {
                            map
                        }
                    }
                    restartHostHealthPolling(res.host.id, immediate = true)
                    syncMetricsPolling()
                }
                is AddOrUpdateHostResult.Added -> {
                    _uiState.update {
                        it.copy(
                            selectedHostId = res.host.id,
                            screen = AppScreen.LIST,
                        )
                    }
                    restartHostHealthPolling(res.host.id, immediate = true)
                    syncMetricsPolling()
                }
            }
        }
    }

    fun saveHostSettings(
        hostId: String,
        name: String,
        mac: String,
        fixedIp: String,
        broadcastOverride: String,
        apiKey: String,
        certSha256: String = "",
        bootTimeoutSec: Int,
    ) {
        val currentHost = _uiState.value.hostById(hostId) ?: return
        if (!MacAddress.isValid(mac)) return
        val updated = currentHost.copy(
            name = name.trim().ifEmpty { "Windows 主機" },
            mac = MacAddress.normalize(mac),
            fixedIp = fixedIp.trim(),
            broadcastOverride = broadcastOverride.trim(),
            apiKey = apiKey.trim(),
            certSha256 = certSha256.trim().ifEmpty { currentHost.normalizedCertSha256 },
            token = "",
            bootTimeoutSec = bootTimeoutSec.coerceIn(10, 600),
        )
        viewModelScope.launch {
            settingsRepository.updateHost(updated)
            _uiState.update { current ->
                val wasBlocked = current.machineFor(hostId).authBlocked
                var nextMachines = MultiHostStateReducer.reduce(current.machines, hostId, HostEvent.AuthRecovered)
                nextMachines = MultiHostStateReducer.reduce(nextMachines, hostId, HostEvent.CertRecovered)
                current.copy(
                    machines = nextMachines,
                    screen = AppScreen.DETAIL,
                    selectedHostId = hostId,
                    diagnostics = current.diagnostics + (hostId to current.diagnosticsFor(hostId).copy(wolErrorMessage = null)),
                    toastMessage = if (wasBlocked) "已更新：${updated.name}" else current.toastMessage,
                    toastSeq = if (wasBlocked) ++toastSeq else current.toastSeq,
                )
            }
            _metricsState.update { map ->
                val st = map[hostId]?.state
                if (st == "unauthorized" || st == "cert_mismatch") {
                    map + (hostId to MetricsUiPayload(state = "idle", seq = ++metricsSeq))
                } else {
                    map
                }
            }
            restartHostHealthPolling(hostId, immediate = true)
            syncMetricsPolling()
        }
    }

    fun deleteHost(hostId: String) {
        viewModelScope.launch {
            healthPollingJobs.remove(hostId)?.cancel()
            metricsPollingJobs.remove(hostId)?.second?.cancel()
            val remaining = settingsRepository.deleteHost(hostId)
            _uiState.update { current ->
                current.copy(
                    screen = AppScreen.LIST,
                    selectedHostId = remaining.firstOrNull()?.id,
                )
            }
            syncMetricsPolling()
        }
    }

    fun dismissError(hostId: String) {
        _uiState.update { current ->
            current.copy(
                machines = MultiHostStateReducer.reduce(current.machines, hostId, HostEvent.ClearError),
                diagnostics = current.diagnostics + (
                    hostId to current.diagnosticsFor(hostId).copy(wolErrorMessage = null)
                    ),
            )
        }
    }

    fun onPowerButtonPressed(hostId: String) {
        val snapshot = _uiState.value
        val host = snapshot.hostById(hostId) ?: return
        val machine = snapshot.machineFor(hostId)
        if (machine.status != HostStatus.OFF) return

        if (!MacAddress.isValid(host.mac)) {
            _uiState.update { current ->
                current.copy(
                    diagnostics = current.diagnostics + (
                        hostId to current.diagnosticsFor(hostId).copy(wolErrorMessage = "請先設定有效的主機 MAC 位址")
                        ),
                )
            }
            return
        }

        val now = System.currentTimeMillis()
        refreshDetectedBroadcast()
        val broadcast = _uiState.value.effectiveBroadcastFor(host)

        _uiState.update { current ->
            current.copy(
                machines = MultiHostStateReducer.reduce(
                    current.machines,
                    hostId,
                    HostEvent.PowerButtonPressed(nowMs = now),
                ),
                diagnostics = current.diagnostics + (
                    hostId to current.diagnosticsFor(hostId).copy(
                        transitionElapsedSec = 0,
                        wolErrorMessage = null,
                    )
                    ),
            )
        }
        syncMetricsPolling()

        viewModelScope.launch {
            runCatching {
                networkClient.sendMagicPacket(
                    mac = host.mac,
                    broadcastAddress = broadcast,
                )
            }.onFailure { err ->
                _uiState.update { current ->
                    current.copy(
                        diagnostics = current.diagnostics + (
                            hostId to current.diagnosticsFor(hostId).copy(
                                wolErrorMessage = "WOL 送出失敗：${err.message ?: "請檢查 Wi-Fi 連線"}",
                            )
                            ),
                    )
                }
            }
        }

        restartHostHealthPolling(hostId, immediate = false)
    }

    fun onConfirmShutdown(hostId: String) {
        val snapshot = _uiState.value
        val host = snapshot.hostById(hostId) ?: return
        val machine = snapshot.machineFor(hostId)
        if (machine.status != HostStatus.ONLINE || machine.authBlocked) return

        val targetIp = snapshot.activeTargetIpFor(host).orEmpty()
        if (!NetworkMath.isValidIpv4(targetIp)) {
            _uiState.update { current ->
                current.copy(
                    machines = MultiHostStateReducer.reduce(
                        current.machines,
                        hostId,
                        HostEvent.ShutdownRequestFailed("無法取得主機 IP"),
                    ),
                )
            }
            return
        }

        val pinnedCert = host.normalizedCertSha256.ifEmpty { null }
        viewModelScope.launch {
            when (val result = networkClient.requestShutdown(targetIp, host.effectiveApiKey, pinnedCert)) {
                ShutdownResult.Accepted -> {
                    val now = System.currentTimeMillis()
                    _uiState.update { current ->
                        current.copy(
                            machines = MultiHostStateReducer.reduce(
                                current.machines,
                                hostId,
                                HostEvent.ShutdownRequested(nowMs = now),
                            ),
                            diagnostics = current.diagnostics + (
                                hostId to current.diagnosticsFor(hostId).copy(
                                    transitionElapsedSec = 0,
                                    wolErrorMessage = null,
                                )
                                ),
                        )
                    }
                    syncMetricsPolling()
                    restartHostHealthPolling(hostId, immediate = false)
                }

                ShutdownResult.Unauthorized -> {
                    _uiState.update { current ->
                        current.copy(
                            machines = MultiHostStateReducer.reduce(
                                current.machines,
                                hostId,
                                HostEvent.AuthFailed,
                            ),
                        )
                    }
                    _metricsState.update {
                        it + (
                            hostId to MetricsUiPayload(
                                state = "unauthorized",
                                message = HostStateMachine.API_KEY_INVALID_MESSAGE,
                                data = null,
                                seq = ++metricsSeq,
                            )
                            )
                    }
                    syncMetricsPolling()
                }

                ShutdownResult.CertMismatch -> {
                    _uiState.update { current ->
                        current.copy(
                            machines = MultiHostStateReducer.reduce(
                                current.machines,
                                hostId,
                                HostEvent.CertMismatch,
                            ),
                        )
                    }
                    _metricsState.update {
                        it + (
                            hostId to MetricsUiPayload(
                                state = "cert_mismatch",
                                message = HostStateMachine.CERT_MISMATCH_MESSAGE,
                                data = null,
                                seq = ++metricsSeq,
                            )
                            )
                    }
                    syncMetricsPolling()
                }

                is ShutdownResult.Failure -> {
                    _uiState.update { current ->
                        current.copy(
                            machines = MultiHostStateReducer.reduce(
                                current.machines,
                                hostId,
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
                var anyStatusChanged = false
                _uiState.update { current ->
                    var nextMachines = current.machines
                    var nextDiag = current.diagnostics
                    var mutated = false

                    for (host in current.hosts) {
                        val m = nextMachines[host.id] ?: continue
                        if (m.status == HostStatus.BOOTING || m.status == HostStatus.SHUTTING_DOWN) {
                            val updated = HostStateMachine.reduce(
                                m,
                                HostEvent.TimeoutTick(
                                    nowMs = now,
                                    bootTimeoutSec = host.bootTimeoutSec,
                                    shutdownTimeoutSec = HostStateMachine.DEFAULT_SHUTDOWN_TIMEOUT_SEC,
                                ),
                            )
                            if (updated.status != m.status) {
                                anyStatusChanged = true
                            }
                            val startedAt = updated.transitionStartedAtMs ?: now
                            val elapsed = if (
                                updated.status == HostStatus.BOOTING ||
                                updated.status == HostStatus.SHUTTING_DOWN
                            ) {
                                ((now - startedAt) / 1_000L).toInt().coerceAtLeast(0)
                            } else {
                                0
                            }
                            if (updated != m) {
                                nextMachines = nextMachines + (host.id to updated)
                                mutated = true
                            }
                            val prevDiag = nextDiag[host.id] ?: HostDiagnostics()
                            if (prevDiag.transitionElapsedSec != elapsed) {
                                nextDiag = nextDiag + (host.id to prevDiag.copy(transitionElapsedSec = elapsed))
                                mutated = true
                            }
                        }
                    }

                    if (mutated) current.copy(machines = nextMachines, diagnostics = nextDiag) else current
                }
                if (anyStatusChanged && isInForeground) {
                    syncMetricsPolling()
                }
            }
        }
    }

    private fun stopAllPolling() {
        for (job in healthPollingJobs.values) {
            job.cancel()
        }
        healthPollingJobs.clear()
        for ((_, job) in metricsPollingJobs.values) {
            job.cancel()
        }
        metricsPollingJobs.clear()
    }

    private fun syncHealthPolling(immediate: Boolean, forceSubnetScan: Boolean = false) {
        if (!isInForeground) {
            stopAllPolling()
            return
        }
        val configuredIds = _uiState.value.hosts
            .filter { MacAddress.isValid(it.mac) }
            .map { it.id }
            .toSet()

        val stale = healthPollingJobs.keys - configuredIds
        for (id in stale) {
            healthPollingJobs.remove(id)?.cancel()
        }

        for (id in configuredIds) {
            val existing = healthPollingJobs[id]
            val hasActiveJob = existing != null && existing.isActive
            if (shouldStartHealthPollImmediately(hasActiveJob = hasActiveJob, forceImmediate = immediate)) {
                restartHostHealthPolling(id, immediate = true, forceSubnetScan = forceSubnetScan)
            }
        }
    }

    private fun restartHostHealthPolling(
        hostId: String,
        immediate: Boolean,
        forceSubnetScan: Boolean = false,
    ) {
        healthPollingJobs.remove(hostId)?.cancel()
        if (!isInForeground) return

        healthPollingJobs[hostId] = viewModelScope.launch {
            if (!immediate) {
                delay(HostStateMachine.POLL_INTERVAL_MS)
            }
            var useForceScan = forceSubnetScan
            while (isActive && isInForeground) {
                val host = _uiState.value.hostById(hostId) ?: break
                if (MacAddress.isValid(host.mac)) {
                    val outcome = pollAgentHealth(host, forceSubnetScan = useForceScan)
                    useForceScan = false
                    val now = System.currentTimeMillis()
                    _uiState.update { current ->
                        val curHost = current.hostById(hostId) ?: return@update current
                        val event = when {
                            outcome.certMismatch -> HostEvent.CertMismatch
                            outcome.onlineIp != null -> HostEvent.HealthSucceeded(
                                ip = outcome.onlineIp,
                                nowMs = now,
                                shutdownTimeoutSec = HostStateMachine.DEFAULT_SHUTDOWN_TIMEOUT_SEC,
                            )
                            outcome.pingReachableIp != null -> HostEvent.PingSucceeded(
                                ip = outcome.pingReachableIp,
                                nowMs = now,
                                shutdownTimeoutSec = HostStateMachine.DEFAULT_SHUTDOWN_TIMEOUT_SEC,
                            )
                            else -> HostEvent.HealthFailed(
                                nowMs = now,
                                bootTimeoutSec = curHost.bootTimeoutSec,
                            )
                        }
                        val nextMachines = MultiHostStateReducer.reduce(current.machines, hostId, event)
                        val nextStatus = nextMachines[hostId]?.status ?: HostStatus.OFF
                        val prevDiag = current.diagnosticsFor(hostId)
                        val nextDiag = prevDiag.copy(
                            lastPingText = outcome.pingSummary?.let { formatTimestamped(now, it) }
                                ?: prevDiag.lastPingText,
                            lastHealthResultText = formatTimestamped(now, outcome.summary),
                            wolErrorMessage = if (
                                nextStatus == HostStatus.ONLINE ||
                                nextStatus == HostStatus.WAITING_LOGIN
                            ) {
                                null
                            } else {
                                prevDiag.wolErrorMessage
                            },
                        )
                        current.copy(
                            machines = nextMachines,
                            diagnostics = current.diagnostics + (hostId to nextDiag),
                        )
                    }
                    if (outcome.certMismatch) {
                        _metricsState.update {
                            it + (
                                hostId to MetricsUiPayload(
                                    state = "cert_mismatch",
                                    message = HostStateMachine.CERT_MISMATCH_MESSAGE,
                                    data = null,
                                    seq = ++metricsSeq,
                                )
                                )
                        }
                    }
                    syncMetricsPolling()
                }
                delay(HostStateMachine.POLL_INTERVAL_MS)
            }
        }
    }

    /**
     * Metrics polling policy:
     * - Background: stop all.
     * - DETAIL screen: poll ONLY selected ONLINE host (with valid auth & cert) every 2 seconds.
     * - LIST screen: poll each ONLINE host (with valid auth & cert) every 5 seconds (for CPU ring).
     * - SETTINGS / ADD_HOST: stop metrics polling.
     */
    private fun syncMetricsPolling() {
        val snap = _uiState.value
        val desired = mutableMapOf<String, Long>() // hostId -> intervalMs

        if (isInForeground) {
            when (snap.screen) {
                AppScreen.DETAIL -> {
                    val selId = snap.selectedHostId
                    if (selId != null) {
                        val m = snap.machineFor(selId)
                        if (m.status == HostStatus.ONLINE && !m.authBlocked) {
                            desired[selId] = DETAIL_METRICS_INTERVAL_MS
                        }
                    }
                }
                AppScreen.LIST -> {
                    for (host in snap.hosts) {
                        val m = snap.machineFor(host.id)
                        if (m.status == HostStatus.ONLINE && !m.authBlocked) {
                            desired[host.id] = LIST_METRICS_INTERVAL_MS
                        }
                    }
                }
                AppScreen.SETTINGS, AppScreen.ADD_HOST -> {
                    // No metrics polling while editing settings or adding host
                }
            }
        }

        // Cancel jobs that are no longer needed or changed interval
        for (id in metricsPollingJobs.keys.toList()) {
            val wantInterval = desired[id]
            val existing = metricsPollingJobs[id]
            if (wantInterval == null || existing == null || existing.first != wantInterval || !existing.second.isActive) {
                metricsPollingJobs.remove(id)?.second?.cancel()
            }
        }

        // Reset metrics to idle for hosts that left ONLINE
        _metricsState.update { current ->
            var next = current
            for (host in snap.hosts) {
                val status = snap.machineFor(host.id).status
                if (status != HostStatus.ONLINE && status != HostStatus.SHUTTING_DOWN) {
                    val prev = next[host.id]
                    if (prev != null && prev.state != "idle") {
                        next = next + (host.id to MetricsUiPayload(state = "idle", seq = ++metricsSeq))
                    }
                }
            }
            next
        }

        // Launch missing desired jobs
        for ((hostId, intervalMs) in desired) {
            if (metricsPollingJobs[hostId]?.second?.isActive == true) continue
            val job = viewModelScope.launch {
                while (isActive && isInForeground) {
                    val curSnap = _uiState.value
                    val curHost = curSnap.hostById(hostId) ?: break
                    val curMachine = curSnap.machineFor(hostId)
                    if (curMachine.status != HostStatus.ONLINE || curMachine.authBlocked) break
                    val ip = curSnap.activeTargetIpFor(curHost)
                    val pinnedCert = curHost.normalizedCertSha256.ifEmpty { null }
                    if (ip != null) {
                        when (val res = networkClient.fetchMetrics(ip, curHost.effectiveApiKey, pinnedCert)) {
                            is MetricsFetchResult.Success -> {
                                if (isInForeground && _uiState.value.machineFor(hostId).status == HostStatus.ONLINE) {
                                    _metricsState.update {
                                        it + (
                                            hostId to MetricsUiPayload(
                                                state = "ok",
                                                message = null,
                                                data = res.payload,
                                                seq = ++metricsSeq,
                                            )
                                            )
                                    }
                                }
                            }
                            MetricsFetchResult.Unauthorized -> {
                                _uiState.update { current ->
                                    current.copy(
                                        machines = MultiHostStateReducer.reduce(
                                            current.machines,
                                            hostId,
                                            HostEvent.AuthFailed,
                                        ),
                                    )
                                }
                                _metricsState.update {
                                    it + (
                                        hostId to MetricsUiPayload(
                                            state = "unauthorized",
                                            message = HostStateMachine.API_KEY_INVALID_MESSAGE,
                                            data = null,
                                            seq = ++metricsSeq,
                                        )
                                        )
                                }
                                syncMetricsPolling()
                                break
                            }
                            MetricsFetchResult.CertMismatch -> {
                                _uiState.update { current ->
                                    current.copy(
                                        machines = MultiHostStateReducer.reduce(
                                            current.machines,
                                            hostId,
                                            HostEvent.CertMismatch,
                                        ),
                                    )
                                }
                                _metricsState.update {
                                    it + (
                                        hostId to MetricsUiPayload(
                                            state = "cert_mismatch",
                                            message = HostStateMachine.CERT_MISMATCH_MESSAGE,
                                            data = null,
                                            seq = ++metricsSeq,
                                        )
                                        )
                                }
                                syncMetricsPolling()
                                break
                            }
                            is MetricsFetchResult.Failure -> {
                                if (isInForeground && _uiState.value.machineFor(hostId).status == HostStatus.ONLINE) {
                                    _metricsState.update {
                                        it + (
                                            hostId to MetricsUiPayload(
                                                state = "unavailable",
                                                message = "暫無資料",
                                                data = null,
                                                seq = ++metricsSeq,
                                            )
                                            )
                                    }
                                }
                            }
                        }
                    }
                    delay(intervalMs)
                }
            }
            metricsPollingJobs[hostId] = intervalMs to job
        }
    }

    private suspend fun pollAgentHealth(host: Host, forceSubnetScan: Boolean = false): HealthPollOutcome {
        val pinnedCert = host.normalizedCertSha256.ifEmpty { null }
        val fixedIp = host.fixedIp.trim()
        if (NetworkMath.isValidIpv4(fixedIp)) {
            return when (val res = networkClient.checkAgentHealth(fixedIp, host.mac, pinnedCert)) {
                is HealthCheckResult.Online ->
                    HealthPollOutcome(onlineIp = res.ip, summary = "200 OK")
                is HealthCheckResult.MacMismatch ->
                    HealthPollOutcome(summary = "MAC 不符")
                is HealthCheckResult.CertMismatch ->
                    HealthPollOutcome(certMismatch = true, summary = "憑證不符")
                is HealthCheckResult.Failure ->
                    probePingFallback(fixedIp, "連線失敗")
            }
        }

        val cachedIp = host.cachedIp?.takeIf { NetworkMath.isValidIpv4(it) }
        var firstFailureSummary: String? = null
        var clearedDueToMismatch = false

        if (cachedIp != null) {
            when (val res = networkClient.checkAgentHealth(cachedIp, host.mac, pinnedCert)) {
                is HealthCheckResult.Online -> {
                    return HealthPollOutcome(onlineIp = res.ip, summary = "200 OK")
                }
                is HealthCheckResult.MacMismatch -> {
                    settingsRepository.updateCachedIp(host.id, null)
                    clearedDueToMismatch = true
                    firstFailureSummary = "MAC 不符"
                }
                is HealthCheckResult.CertMismatch -> {
                    return HealthPollOutcome(certMismatch = true, summary = "憑證不符")
                }
                is HealthCheckResult.Failure -> {
                    firstFailureSummary = "連線失敗"
                }
            }
        }

        val discoveredIp = networkClient.resolveIpByMac(
            mac = host.mac,
            nowMs = System.currentTimeMillis(),
            forceSubnetScan = forceSubnetScan,
        )
        if (discoveredIp == null) {
            if (cachedIp != null && !clearedDueToMismatch) {
                return probePingFallback(cachedIp, firstFailureSummary ?: "連線失敗")
            }
            return HealthPollOutcome(
                summary = firstFailureSummary ?: "找不到 IP",
            )
        }

        if (discoveredIp != cachedIp || clearedDueToMismatch) {
            settingsRepository.updateCachedIp(host.id, discoveredIp)
            return when (val res = networkClient.checkAgentHealth(discoveredIp, host.mac, pinnedCert)) {
                is HealthCheckResult.Online ->
                    HealthPollOutcome(onlineIp = res.ip, summary = "200 OK")
                is HealthCheckResult.MacMismatch -> {
                    settingsRepository.updateCachedIp(host.id, null)
                    HealthPollOutcome(summary = "MAC 不符")
                }
                is HealthCheckResult.CertMismatch ->
                    HealthPollOutcome(certMismatch = true, summary = "憑證不符")
                is HealthCheckResult.Failure ->
                    probePingFallback(discoveredIp, "連線失敗")
            }
        }

        return probePingFallback(discoveredIp, firstFailureSummary ?: "連線失敗")
    }

    private suspend fun probePingFallback(ip: String, healthSummary: String): HealthPollOutcome {
        return when (val ping = networkClient.pingHost(ip)) {
            is PingResult.Reachable -> {
                val pingDesc = when (val rtt = ping.rttMs) {
                    null -> "回應正常"
                    0 -> "< 1 ms"
                    else -> "$rtt ms"
                }
                HealthPollOutcome(
                    pingReachableIp = ping.ip,
                    summary = healthSummary,
                    pingSummary = pingDesc,
                )
            }
            is PingResult.Unreachable -> HealthPollOutcome(
                summary = healthSummary,
                pingSummary = "無回應",
            )
        }
    }

    private fun formatTimestamped(nowMs: Long, summary: String): String {
        val time = SimpleDateFormat("HH:mm:ss", Locale.getDefault()).format(Date(nowMs))
        return "[$time] $summary"
    }

    private data class HealthPollOutcome(
        val onlineIp: String? = null,
        val pingReachableIp: String? = null,
        val certMismatch: Boolean = false,
        val summary: String,
        val pingSummary: String? = null,
    )

    companion object {
        private const val TICKER_INTERVAL_MS = 1_000L
        private const val DETAIL_METRICS_INTERVAL_MS = 2_000L
        private const val LIST_METRICS_INTERVAL_MS = 5_000L

        /**
         * Determines whether [syncHealthPolling] should launch an immediate health check
         * for a host:
         * - Cold start / newly added host (`hasActiveJob == false`): ALWAYS probe immediately
         *   instead of waiting [HostStateMachine.POLL_INTERVAL_MS] (5 seconds).
         * - Already-active job when non-forced (e.g. cachedIp saved): keep running uninterrupted.
         * - Forced refresh (manual reload / foreground / config changed): re-probe immediately.
         */
        internal fun shouldStartHealthPollImmediately(
            hasActiveJob: Boolean,
            forceImmediate: Boolean,
        ): Boolean = !hasActiveJob || forceImmediate
    }
}
