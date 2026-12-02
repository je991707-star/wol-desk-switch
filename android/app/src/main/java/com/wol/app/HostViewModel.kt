package com.wol.app

import android.app.Application
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import com.wol.app.data.Host
import com.wol.app.data.SettingsRepository
import com.wol.app.data.settingsDataStore
import com.wol.app.network.AndroidHostNetworkClient
import com.wol.app.network.HostNetworkClient
import com.wol.app.network.NetworkMath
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

data class HostUiState(
    val host: Host = Host(),
    val machine: HostMachineState = HostMachineState(),
    val detectedBroadcast: String = "",
    val isSettingsOpen: Boolean = false,
    val bootingElapsedSec: Int = 0,
    val nowMs: Long = System.currentTimeMillis(),
    val wolErrorMessage: String? = null,
    val isLoaded: Boolean = false,
) {
    val effectiveBroadcast: String
        get() = host.broadcastOverride.trim()
            .ifEmpty { detectedBroadcast.ifEmpty { NetworkMath.DEFAULT_BROADCAST_FALLBACK } }

    val isHostConfigured: Boolean
        get() = MacAddress.isValid(host.mac)
}

class HostViewModel(
    application: Application,
) : AndroidViewModel(application) {

    private val settingsRepository = SettingsRepository(application.settingsDataStore)
    private val networkClient: HostNetworkClient = AndroidHostNetworkClient(application)

    private val _uiState = MutableStateFlow(HostUiState())
    val uiState: StateFlow<HostUiState> = _uiState.asStateFlow()

    private var pollingJob: Job? = null
    private var tickerJob: Job? = null
    private var lastConfiguredMac: String? = null
    private var offPollCycleCount: Int = 0

    init {
        refreshDetectedBroadcast()
        observeSettings()
        startTicker()
        restartPolling(immediate = true)
    }

    private fun observeSettings() {
        viewModelScope.launch {
            settingsRepository.primaryHostFlow.collect { host ->
                val normalizedMac = MacAddress.normalizeOrNull(host.mac)
                val macChanged = lastConfiguredMac != null && normalizedMac != lastConfiguredMac
                lastConfiguredMac = normalizedMac

                _uiState.update { current ->
                    val nextMachine = if (macChanged) {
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

                if (macChanged) {
                    offPollCycleCount = 0
                    restartPolling(immediate = true)
                }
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
        broadcastOverride: String,
        probePorts: List<Int>,
        bootTimeoutSec: Int,
    ) {
        val currentHost = _uiState.value.host
        val normalizedMac = MacAddress.normalize(mac)
        val macChanged = MacAddress.normalizeOrNull(currentHost.mac) != normalizedMac
        val updated = currentHost.copy(
            name = name.trim().ifEmpty { "Windows 主機" },
            mac = normalizedMac,
            broadcastOverride = broadcastOverride.trim(),
            probePorts = probePorts.ifEmpty { Host.DEFAULT_PROBE_PORTS },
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
                bootingElapsedSec = 0,
                wolErrorMessage = null,
            )
        }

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

    private fun startTicker() {
        tickerJob?.cancel()
        tickerJob = viewModelScope.launch {
            while (isActive) {
                delay(TICKER_INTERVAL_MS)
                val now = System.currentTimeMillis()
                _uiState.update { current ->
                    if (current.machine.status == HostStatus.BOOTING) {
                        val nextMachine = HostStateMachine.reduce(
                            current.machine,
                            HostEvent.BootTimeoutTick(
                                nowMs = now,
                                bootTimeoutSec = current.host.bootTimeoutSec,
                            ),
                        )
                        val startedAt = nextMachine.bootingStartedAtMs ?: now
                        val elapsed = ((now - startedAt) / 1_000L).toInt().coerceAtLeast(0)
                        current.copy(
                            machine = nextMachine,
                            bootingElapsedSec = if (nextMachine.status == HostStatus.BOOTING) elapsed else 0,
                            nowMs = now,
                        )
                    } else {
                        current.copy(nowMs = now)
                    }
                }
            }
        }
    }

    private fun restartPolling(immediate: Boolean) {
        pollingJob?.cancel()
        pollingJob = viewModelScope.launch {
            if (!immediate) {
                delay(HostStateMachine.pollIntervalMs(_uiState.value.machine.status))
            }
            while (isActive) {
                val snapshot = _uiState.value
                if (snapshot.isLoaded && snapshot.isHostConfigured) {
                    val reachableIp = probeHost(snapshot.host, snapshot.machine.status)
                    val now = System.currentTimeMillis()
                    _uiState.update { current ->
                        val event = if (reachableIp != null) {
                            HostEvent.ProbeSucceeded(ip = reachableIp, nowMs = now)
                        } else {
                            HostEvent.ProbeFailed(
                                nowMs = now,
                                bootTimeoutSec = current.host.bootTimeoutSec,
                            )
                        }
                        val nextMachine = HostStateMachine.reduce(current.machine, event)
                        current.copy(
                            machine = nextMachine,
                            nowMs = now,
                            wolErrorMessage = if (nextMachine.status == HostStatus.ONLINE) null else current.wolErrorMessage,
                        )
                    }
                }

                val interval = HostStateMachine.pollIntervalMs(_uiState.value.machine.status)
                delay(interval)
            }
        }
    }

    /**
     * Resolves host IP using cache first, then subnet UDP scan + `/proc/net/arp` on failure.
     * ARP is NEVER used to determine power state; only a successful TCP connect returns non-null.
     */
    private suspend fun probeHost(host: Host, status: HostStatus): String? {
        val ports = host.probePorts.ifEmpty { Host.DEFAULT_PROBE_PORTS }
        val cachedIp = host.cachedIp?.takeIf { NetworkMath.isValidIpv4(it) }

        if (cachedIp != null) {
            if (networkClient.probeTcpAny(cachedIp, ports)) {
                offPollCycleCount = 0
                return cachedIp
            }
        }

        val shouldResolveArp = when (status) {
            HostStatus.BOOTING, HostStatus.ONLINE -> true
            HostStatus.OFF -> {
                if (cachedIp == null) {
                    true
                } else {
                    offPollCycleCount = (offPollCycleCount + 1) % OFF_ARP_RESCAN_EVERY_N_CYCLES
                    offPollCycleCount == 0
                }
            }
        }

        if (!shouldResolveArp) return null

        val discoveredIp = networkClient.resolveIpByMac(host.mac) ?: return null
        if (discoveredIp != cachedIp) {
            settingsRepository.updateCachedIp(host.id, discoveredIp)
            return if (networkClient.probeTcpAny(discoveredIp, ports)) discoveredIp else null
        }

        // Same IP as cached: only re-probe during BOOTING in case host came up during ARP scan window
        if (status == HostStatus.BOOTING && networkClient.probeTcpAny(discoveredIp, ports)) {
            return discoveredIp
        }
        return null
    }

    companion object {
        private const val TICKER_INTERVAL_MS = 1_000L
        private const val OFF_ARP_RESCAN_EVERY_N_CYCLES = 3
    }
}
