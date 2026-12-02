package com.wol.app

import android.os.Bundle
import android.view.WindowManager
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.viewModels
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.wol.app.ui.PowerButtonScreen
import com.wol.app.ui.SettingsScreen
import com.wol.app.ui.theme.AccentCyan
import com.wol.app.ui.theme.TextSecondary
import com.wol.app.ui.theme.WolTheme
import com.wol.app.ui.triggerVibration
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

class MainActivity : ComponentActivity() {

    private val viewModel: HostViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        WindowCompat.setDecorFitsSystemWindows(window, false)
        applyImmersiveMode()

        setContent {
            WolTheme {
                val uiState by viewModel.uiState.collectAsStateWithLifecycle()

                BackHandler(enabled = uiState.isSettingsOpen) {
                    viewModel.closeSettings()
                }

                WolAppRoot(
                    uiState = uiState,
                    onPowerClick = viewModel::onPowerButtonPressed,
                    onConfirmShutdown = viewModel::onConfirmShutdown,
                    onOpenSettings = viewModel::openSettings,
                    onCloseSettings = viewModel::closeSettings,
                    onRefreshBroadcast = viewModel::refreshDetectedBroadcast,
                    onSaveSettings = viewModel::saveHostSettings,
                )
            }
        }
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

    private fun applyImmersiveMode() {
        val controller = WindowInsetsControllerCompat(window, window.decorView)
        controller.systemBarsBehavior =
            WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
        controller.hide(WindowInsetsCompat.Type.systemBars())
    }
}

@Composable
private fun WolAppRoot(
    uiState: HostUiState,
    onPowerClick: () -> Unit,
    onConfirmShutdown: () -> Unit,
    onOpenSettings: () -> Unit,
    onCloseSettings: () -> Unit,
    onRefreshBroadcast: () -> Unit,
    onSaveSettings: (
        name: String,
        mac: String,
        fixedIp: String,
        broadcastOverride: String,
        token: String,
        bootTimeoutSec: Int,
    ) -> Unit,
) {
    Box(modifier = Modifier.fillMaxSize()) {
        if (uiState.isSettingsOpen) {
            SettingsScreen(
                host = uiState.host,
                detectedBroadcast = uiState.detectedBroadcast,
                resolvedIpDisplay = uiState.resolvedIpDisplay,
                lastHealthResultText = uiState.lastHealthResultText,
                onRefreshBroadcast = onRefreshBroadcast,
                onSave = onSaveSettings,
                onCancel = onCloseSettings,
            )
        } else {
            PowerButtonScreen(
                hostName = uiState.host.name,
                status = uiState.machine.status,
                isHostConfigured = uiState.isHostConfigured,
                transitionElapsedSec = uiState.transitionElapsedSec,
                errorMessage = uiState.machine.errorMessage ?: uiState.wolErrorMessage,
                onPowerClick = onPowerClick,
                onConfirmShutdown = onConfirmShutdown,
                onOpenSettingsClick = onOpenSettings,
            )

            SettingsCornerLongPressTrigger(
                onTriggered = onOpenSettings,
                modifier = Modifier
                    .align(Alignment.TopEnd)
                    .padding(top = 12.dp, end = 12.dp),
            )
        }
    }
}

/**
 * Top-right 2-second long-press hotspot to enter Settings safely without accidental touches.
 */
@Composable
private fun SettingsCornerLongPressTrigger(
    onTriggered: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var holdProgress by remember { mutableFloatStateOf(0f) }

    Box(
        contentAlignment = Alignment.Center,
        modifier = modifier
            .size(64.dp)
            .pointerInput(onTriggered) {
                detectTapGestures(
                    onPress = {
                        val startTime = System.currentTimeMillis()
                        val timerJob = scope.launch {
                            while (true) {
                                val elapsed = System.currentTimeMillis() - startTime
                                val progress = (elapsed.toFloat() / SETTINGS_HOLD_DURATION_MS).coerceIn(0f, 1f)
                                holdProgress = progress
                                if (elapsed >= SETTINGS_HOLD_DURATION_MS) {
                                    triggerVibration(context, durationMs = 45L)
                                    onTriggered()
                                    break
                                }
                                delay(25L)
                            }
                        }
                        tryAwaitRelease()
                        timerJob.cancel()
                        holdProgress = 0f
                    },
                )
            },
    ) {
        Canvas(modifier = Modifier.size(34.dp)) {
            val center = Offset(size.width / 2f, size.height / 2f)
            drawCircle(
                color = TextSecondary.copy(alpha = 0.28f),
                radius = 4.dp.toPx(),
                center = center,
            )
            if (holdProgress > 0f) {
                val stroke = 3.dp.toPx()
                drawArc(
                    color = AccentCyan,
                    startAngle = -90f,
                    sweepAngle = 360f * holdProgress,
                    useCenter = false,
                    topLeft = Offset(stroke, stroke),
                    size = Size(size.width - stroke * 2f, size.height - stroke * 2f),
                    style = Stroke(width = stroke, cap = StrokeCap.Round),
                )
            }
        }
    }
}

private const val SETTINGS_HOLD_DURATION_MS = 2_000L
