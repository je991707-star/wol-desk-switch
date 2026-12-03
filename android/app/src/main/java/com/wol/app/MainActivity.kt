package com.wol.app

import android.annotation.SuppressLint
import android.content.Context
import android.graphics.Color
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
import com.wol.app.wol.PairingQrParser
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json

class MainActivity : ComponentActivity() {

    private val viewModel: HostViewModel by viewModels()
    private val json = Json { ignoreUnknownKeys = true; encodeDefaults = true }

    private lateinit var webView: WebView
    private var uiReady = false

    private val qrScanLauncher = registerForActivityResult(ScanContract()) { result ->
        val raw = result.contents ?: return@registerForActivityResult
        val parsed = PairingQrParser.parse(raw)
        if (parsed != null) {
            val payload = json.encodeToString(
                JsQrResult(
                    apiKey = parsed.apiKey,
                    mac = parsed.mac,
                    hostname = parsed.hostname,
                ),
            )
            runOnUiThread {
                webView.evaluateJavascript("window.onQrScanned($payload);", null)
            }
        } else {
            val msg = json.encodeToString("QR Code 無法辨識為 API Key")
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
                    pushStateToWeb(viewModel.uiState.value)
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
                    if (viewModel.uiState.value.isSettingsOpen) {
                        viewModel.closeSettings()
                    } else {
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
                        if (uiReady) {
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
        viewModel.setForeground(true)
    }

    override fun onStop() {
        viewModel.setForeground(false)
        super.onStop()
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

    private fun pushStateToWeb(state: HostUiState) {
        val dto = JsAppState(
            status = state.machine.status.name,
            hostName = state.host.name,
            mac = state.host.mac,
            apiKey = state.host.effectiveApiKey,
            fixedIp = state.host.fixedIp,
            broadcastOverride = state.host.broadcastOverride,
            detectedBroadcast = state.detectedBroadcast,
            bootTimeoutSec = state.host.bootTimeoutSec,
            isSettingsOpen = state.isSettingsOpen,
            isHostConfigured = state.isHostConfigured,
            transitionElapsedSec = state.transitionElapsedSec,
            errorMessage = state.machine.errorMessage ?: state.wolErrorMessage,
            resolvedIp = state.machine.resolvedIp ?: state.host.cachedIp,
            resolvedIpDisplay = state.resolvedIpDisplay,
            lastPingText = state.lastPingText,
            lastHealthResultText = state.lastHealthResultText,
        )
        val encoded = json.encodeToString(dto)
        webView.evaluateJavascript("window.renderAppState($encoded);", null)
    }

    private fun pushMetricsToWeb(metrics: MetricsUiPayload) {
        val encoded = json.encodeToString(metrics)
        webView.evaluateJavascript("window.onMetrics($encoded);", null)
    }

    private fun launchQrScanner() {
        val options = ScanOptions().apply {
            setDesiredBarcodeFormats(ScanOptions.QR_CODE)
            setPrompt("請掃描 Windows 畫面上的 API Key QR Code")
            setBeepEnabled(false)
            setOrientationLocked(false)
        }
        qrScanLauncher.launch(options)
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
                pushStateToWeb(viewModel.uiState.value)
                pushMetricsToWeb(viewModel.metricsState.value)
            }
        }

        @JavascriptInterface
        fun onPowerClick() {
            runOnUiThread { viewModel.onPowerButtonPressed() }
        }

        @JavascriptInterface
        fun onConfirmShutdown() {
            runOnUiThread { viewModel.onConfirmShutdown() }
        }

        @JavascriptInterface
        fun onOpenSettings() {
            runOnUiThread { viewModel.openSettings() }
        }

        @JavascriptInterface
        fun onCloseSettings() {
            runOnUiThread { viewModel.closeSettings() }
        }

        @JavascriptInterface
        fun onRefreshBroadcast() {
            runOnUiThread { viewModel.refreshDetectedBroadcast() }
        }

        @JavascriptInterface
        fun onScanQrCode() {
            runOnUiThread { launchQrScanner() }
        }

        @JavascriptInterface
        fun onSaveSettings(rawJson: String) {
            runOnUiThread {
                val parsed = runCatching { json.decodeFromString<JsSaveSettings>(rawJson) }.getOrNull()
                    ?: return@runOnUiThread
                viewModel.saveHostSettings(
                    name = parsed.name,
                    mac = parsed.mac,
                    fixedIp = parsed.fixedIp,
                    broadcastOverride = parsed.broadcastOverride,
                    apiKey = parsed.apiKey,
                    bootTimeoutSec = parsed.bootTimeoutSec,
                )
            }
        }

        @JavascriptInterface
        fun vibrate(durationMs: Int) {
            triggerVibration(durationMs.toLong().coerceIn(10L, 200L))
        }
    }
}

@Serializable
private data class JsAppState(
    val status: String,
    val hostName: String,
    val mac: String,
    val apiKey: String,
    val fixedIp: String,
    val broadcastOverride: String,
    val detectedBroadcast: String,
    val bootTimeoutSec: Int,
    val isSettingsOpen: Boolean,
    val isHostConfigured: Boolean,
    val transitionElapsedSec: Int,
    val errorMessage: String?,
    val resolvedIp: String?,
    val resolvedIpDisplay: String,
    val lastPingText: String,
    val lastHealthResultText: String,
)

@Serializable
private data class JsSaveSettings(
    val name: String = "",
    val mac: String = "",
    val fixedIp: String = "",
    val broadcastOverride: String = "",
    val apiKey: String = "",
    val bootTimeoutSec: Int = 120,
)

@Serializable
private data class JsQrResult(
    val apiKey: String,
    val mac: String?,
    val hostname: String?,
)
