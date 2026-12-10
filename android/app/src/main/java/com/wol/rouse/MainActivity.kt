package com.wol.rouse

import android.annotation.SuppressLint
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.graphics.Color
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.os.Build
import android.os.Bundle
import android.os.VibrationEffect
import android.os.Vibrator
import android.os.VibratorManager
import android.view.WindowManager
import android.webkit.JavascriptInterface
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.activity.viewModels
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import com.journeyapps.barcodescanner.ScanContract
import com.journeyapps.barcodescanner.ScanOptions
import com.wol.rouse.wol.PairingQrParser
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json

class MainActivity : ComponentActivity() {

    private val viewModel: HostViewModel by viewModels()
    private val json = Json { ignoreUnknownKeys = true; encodeDefaults = true }

    private lateinit var webView: WebView
    private var uiReady = false
    private var pendingQrMode: String = "add"
    private var pendingQrHostId: String = ""
    private var wifiCallback: ConnectivityManager.NetworkCallback? = null

    private val qrScanLauncher = registerForActivityResult(ScanContract()) { result ->
        val raw = result.contents ?: return@registerForActivityResult
        val parsed = PairingQrParser.parse(raw)
        if (parsed != null) {
            val payload = json.encodeToString(
                JsQrResult(
                    mode = pendingQrMode,
                    hostId = pendingQrHostId,
                    apiKey = parsed.apiKey,
                    mac = parsed.mac,
                    hostname = parsed.hostname,
                    certSha256 = parsed.certSha256,
                ),
            )
            runOnUiThread {
                webView.evaluateJavascript("window.onQrScanned($payload);", null)
            }
        } else {
            val msg = json.encodeToString("QR Code 無法辨識為配對資訊")
            runOnUiThread {
                webView.evaluateJavascript("window.onQrScanError($msg);", null)
            }
        }
    }

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        WindowCompat.setDecorFitsSystemWindows(window, false)
        applyImmersiveMode()

        webView = WebView(this).apply {
            setBackgroundColor(Color.parseColor("#EFEDE7"))
            isVerticalScrollBarEnabled = false
            isHorizontalScrollBarEnabled = false
            overScrollMode = WebView.OVER_SCROLL_NEVER
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = false
            settings.cacheMode = WebSettings.LOAD_NO_CACHE
            settings.allowFileAccess = true
            settings.builtInZoomControls = false
            settings.displayZoomControls = false
            settings.setSupportZoom(false)
            addJavascriptInterface(AndroidBridge(), "AndroidBridge")
            webViewClient = object : WebViewClient() {
                override fun onPageFinished(view: WebView?, url: String?) {
                    uiReady = true
                    if (viewModel.uiState.value.isLoaded) {
                        pushStateToWeb(viewModel.uiState.value)
                    }
                    pushMetricsToWeb(viewModel.metricsState.value)
                }
            }
        }
        setContentView(webView)
        webView.loadUrl("file:///android_asset/ui/index.html")

        onBackPressedDispatcher.addCallback(
            this,
            object : OnBackPressedCallback(true) {
                override fun handleOnBackPressed() {
                    if (!viewModel.navigateBack()) {
                        isEnabled = false
                        onBackPressedDispatcher.onBackPressed()
                        isEnabled = true
                    }
                }
            },
        )

        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) {
                launch {
                    viewModel.uiState.collect { state ->
                        if (uiReady && state.isLoaded) {
                            pushStateToWeb(state)
                        }
                    }
                }
                launch {
                    viewModel.metricsState.collect { metrics ->
                        if (uiReady) {
                            pushMetricsToWeb(metrics)
                        }
                    }
                }
            }
        }
    }

    override fun onStart() {
        super.onStart()
        registerWifiCallback()
        viewModel.setForeground(true)
    }

    override fun onStop() {
        unregisterWifiCallback()
        viewModel.setForeground(false)
        super.onStop()
    }

    private fun registerWifiCallback() {
        if (wifiCallback != null) return
        val cm = getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return
        val req = NetworkRequest.Builder()
            .addTransportType(NetworkCapabilities.TRANSPORT_WIFI)
            .build()
        val cb = object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) {
                runOnUiThread { viewModel.onWifiConnectivityChanged(true) }
            }

            override fun onLost(network: Network) {
                runOnUiThread { viewModel.refreshWifiState() }
            }
        }
        runCatching {
            cm.registerNetworkCallback(req, cb)
            wifiCallback = cb
        }
    }

    private fun unregisterWifiCallback() {
        val cb = wifiCallback ?: return
        wifiCallback = null
        val cm = getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager ?: return
        runCatching { cm.unregisterNetworkCallback(cb) }
    }

    override fun onResume() {
        super.onResume()
        applyImmersiveMode()
        viewModel.refreshDetectedBroadcast()
    }

    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (hasFocus) {
            applyImmersiveMode()
        }
    }

    override fun onDestroy() {
        webView.removeJavascriptInterface("AndroidBridge")
        webView.destroy()
        super.onDestroy()
    }

    private fun applyImmersiveMode() {
        val controller = WindowInsetsControllerCompat(window, window.decorView)
        controller.isAppearanceLightStatusBars = true
        controller.isAppearanceLightNavigationBars = true
        controller.systemBarsBehavior =
            WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
        controller.hide(WindowInsetsCompat.Type.systemBars())
    }

    private fun pushStateToWeb(state: AppUiState) {
        val hostDtos = state.hosts.map { host ->
            val machine = state.machineFor(host.id)
            val diag = state.diagnosticsFor(host.id)
            JsHostItem(
                id = host.id,
                name = host.name,
                mac = host.mac,
                apiKey = host.effectiveApiKey,
                fixedIp = host.fixedIp,
                broadcastOverride = host.broadcastOverride,
                bootTimeoutSec = host.bootTimeoutSec,
                status = machine.status.name,
                apiKeyInvalid = machine.apiKeyInvalid,
                certMismatch = machine.certMismatch,
                hasCertPin = host.hasPinnedCert,
                transitionElapsedSec = diag.transitionElapsedSec,
                errorMessage = machine.errorMessage ?: diag.wolErrorMessage,
                resolvedIp = state.activeTargetIpFor(host),
                resolvedIpDisplay = state.resolvedIpDisplayFor(host),
                lastPingText = diag.lastPingText,
                lastHealthResultText = diag.lastHealthResultText,
            )
        }
        val dto = JsMultiHostState(
            screen = state.screen.name,
            selectedHostId = state.selectedHostId,
            hosts = hostDtos,
            detectedBroadcast = state.detectedBroadcast,
            wifiConnected = state.wifiConnected,
            toast = state.toastMessage,
            toastSeq = state.toastSeq,
        )
        val encoded = json.encodeToString(dto)
        webView.evaluateJavascript("window.renderAppState($encoded);", null)
    }

    private fun pushMetricsToWeb(metricsMap: Map<String, MetricsUiPayload>) {
        val encoded = json.encodeToString(metricsMap)
        webView.evaluateJavascript("window.onHostMetrics($encoded);", null)
    }

    private fun launchQrScanner(mode: String, hostId: String) {
        pendingQrMode = mode
        pendingQrHostId = hostId
        val options = ScanOptions().apply {
            setDesiredBarcodeFormats(ScanOptions.QR_CODE)
            setPrompt("請掃描 Windows 畫面上的配對 QR Code")
            setBeepEnabled(false)
            setOrientationLocked(true)
        }
        qrScanLauncher.launch(options)
    }

    private fun copyTextToClipboard(text: String) {
        runCatching {
            val cm = getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager ?: return
            cm.setPrimaryClip(ClipData.newPlainText("Rouse API Key", text))
        }
    }

    @Suppress("DEPRECATION")
    private fun triggerVibration(durationMs: Long) {
        runCatching {
            val vibrator: Vibrator? = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                val manager = getSystemService(Context.VIBRATOR_MANAGER_SERVICE) as? VibratorManager
                manager?.defaultVibrator
            } else {
                getSystemService(Context.VIBRATOR_SERVICE) as? Vibrator
            }
            if (vibrator == null || !vibrator.hasVibrator()) return
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                vibrator.vibrate(
                    VibrationEffect.createOneShot(durationMs, VibrationEffect.DEFAULT_AMPLITUDE),
                )
            } else {
                vibrator.vibrate(durationMs)
            }
        }
    }

    private inner class AndroidBridge {
        @JavascriptInterface
        fun onUiReady() {
            runOnUiThread {
                uiReady = true
                if (viewModel.uiState.value.isLoaded) {
                    pushStateToWeb(viewModel.uiState.value)
                }
                pushMetricsToWeb(viewModel.metricsState.value)
            }
        }

        @JavascriptInterface
        fun onSelectHost(hostId: String) {
            runOnUiThread { viewModel.selectHost(hostId) }
        }

        @JavascriptInterface
        fun onRefreshAll() {
            runOnUiThread { viewModel.refreshAllHosts() }
        }

        @JavascriptInterface
        fun onOpenList() {
            runOnUiThread { viewModel.openList() }
        }

        @JavascriptInterface
        fun onOpenSettings(hostId: String) {
            runOnUiThread { viewModel.openSettings(hostId) }
        }

        @JavascriptInterface
        fun onOpenAddHost() {
            runOnUiThread { viewModel.openAddHost() }
        }

        @JavascriptInterface
        fun onNavigateBack() {
            runOnUiThread { viewModel.navigateBack() }
        }

        @JavascriptInterface
        fun onPowerClick(hostId: String) {
            runOnUiThread { viewModel.onPowerButtonPressed(hostId) }
        }

        @JavascriptInterface
        fun onConfirmShutdown(hostId: String) {
            runOnUiThread { viewModel.onConfirmShutdown(hostId) }
        }

        @JavascriptInterface
        fun onDismissError(hostId: String) {
            runOnUiThread { viewModel.dismissError(hostId) }
        }

        @JavascriptInterface
        fun onSaveHost(hostId: String, rawJson: String) {
            runOnUiThread {
                val parsed = runCatching { json.decodeFromString<JsHostForm>(rawJson) }.getOrNull()
                    ?: return@runOnUiThread
                viewModel.saveHostSettings(
                    hostId = hostId,
                    name = parsed.name,
                    mac = parsed.mac,
                    fixedIp = parsed.fixedIp,
                    broadcastOverride = parsed.broadcastOverride,
                    apiKey = parsed.apiKey,
                    certSha256 = parsed.certSha256,
                    bootTimeoutSec = parsed.bootTimeoutSec,
                )
            }
        }

        @JavascriptInterface
        fun onAddHost(rawJson: String) {
            runOnUiThread {
                val parsed = runCatching { json.decodeFromString<JsHostForm>(rawJson) }.getOrNull()
                    ?: return@runOnUiThread
                viewModel.addHost(
                    name = parsed.name,
                    mac = parsed.mac,
                    fixedIp = parsed.fixedIp,
                    broadcastOverride = parsed.broadcastOverride,
                    apiKey = parsed.apiKey,
                    certSha256 = parsed.certSha256,
                    bootTimeoutSec = parsed.bootTimeoutSec,
                )
            }
        }

        @JavascriptInterface
        fun onDeleteHost(hostId: String) {
            runOnUiThread { viewModel.deleteHost(hostId) }
        }

        @JavascriptInterface
        fun onScanQrCode(mode: String, hostId: String) {
            runOnUiThread { launchQrScanner(mode, hostId) }
        }

        @JavascriptInterface
        fun copyToClipboard(text: String) {
            runOnUiThread { copyTextToClipboard(text) }
        }

        @JavascriptInterface
        fun vibrate(durationMs: Int) {
            triggerVibration(durationMs.toLong().coerceIn(10L, 200L))
        }
    }
}

@Serializable
private data class JsMultiHostState(
    val screen: String,
    val selectedHostId: String?,
    val hosts: List<JsHostItem>,
    val detectedBroadcast: String,
    val wifiConnected: Boolean = true,
    val toast: String?,
    val toastSeq: Long,
)

@Serializable
private data class JsHostItem(
    val id: String,
    val name: String,
    val mac: String,
    val apiKey: String,
    val fixedIp: String,
    val broadcastOverride: String,
    val bootTimeoutSec: Int,
    val status: String,
    val apiKeyInvalid: Boolean = false,
    val certMismatch: Boolean = false,
    val hasCertPin: Boolean = false,
    val transitionElapsedSec: Int,
    val errorMessage: String?,
    val resolvedIp: String?,
    val resolvedIpDisplay: String,
    val lastPingText: String,
    val lastHealthResultText: String,
)

@Serializable
private data class JsHostForm(
    val name: String = "",
    val mac: String = "",
    val fixedIp: String = "",
    val broadcastOverride: String = "",
    val apiKey: String = "",
    val certSha256: String = "",
    val bootTimeoutSec: Int = 90,
)

@Serializable
private data class JsQrResult(
    val mode: String,
    val hostId: String,
    val apiKey: String,
    val mac: String?,
    val hostname: String?,
    val certSha256: String? = null,
)
