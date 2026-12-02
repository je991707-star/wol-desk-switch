package com.wol.app.ui

import android.content.Context
import android.os.Build
import android.os.VibrationEffect
import android.os.Vibrator
import android.os.VibratorManager
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.scale
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.wol.app.state.HostStatus
import com.wol.app.ui.theme.AccentAmber
import com.wol.app.ui.theme.AccentCyan
import com.wol.app.ui.theme.AccentGreen
import com.wol.app.ui.theme.BgDark
import com.wol.app.ui.theme.BorderSubtle
import com.wol.app.ui.theme.ErrorRed
import com.wol.app.ui.theme.SurfaceDark
import com.wol.app.ui.theme.TextPrimary
import com.wol.app.ui.theme.TextSecondary
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

@Composable
fun PowerButtonScreen(
    hostName: String,
    status: HostStatus,
    isHostConfigured: Boolean,
    transitionElapsedSec: Int,
    errorMessage: String?,
    onPowerClick: () -> Unit,
    onConfirmShutdown: () -> Unit,
    onOpenSettingsClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var isPressed by remember { mutableStateOf(false) }
    var shutdownHoldProgress by remember { mutableFloatStateOf(0f) }
    var showShutdownDialog by remember { mutableStateOf(false) }

    val scale by animateFloatAsState(
        targetValue = if (isPressed) 0.94f else 1f,
        label = "powerButtonScale",
    )

    val ringColor = when (status) {
        HostStatus.OFF -> if (isHostConfigured) AccentCyan else BorderSubtle
        HostStatus.BOOTING -> AccentCyan
        HostStatus.ONLINE -> AccentGreen
        HostStatus.SHUTTING_DOWN -> AccentAmber
    }

    val iconColor = when (status) {
        HostStatus.OFF -> if (isHostConfigured) AccentCyan else TextSecondary
        HostStatus.BOOTING -> AccentCyan
        HostStatus.ONLINE -> AccentGreen
        HostStatus.SHUTTING_DOWN -> AccentAmber
    }

    val buttonLabel = when (status) {
        HostStatus.OFF -> "開機"
        HostStatus.BOOTING -> "開機中…"
        HostStatus.ONLINE -> "已開機（長按關機）"
        HostStatus.SHUTTING_DOWN -> "關機中…"
    }

    Column(
        modifier = modifier
            .fillMaxSize()
            .background(BgDark)
            .padding(horizontal = 24.dp, vertical = 32.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.SpaceBetween,
    ) {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            Spacer(modifier = Modifier.height(16.dp))
            Text(
                text = hostName,
                color = TextPrimary,
                fontSize = 24.sp,
                fontWeight = FontWeight.SemiBold,
                textAlign = TextAlign.Center,
            )
        }

        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            Box(
                contentAlignment = Alignment.Center,
                modifier = Modifier.size(252.dp),
            ) {
                if (status == HostStatus.BOOTING || status == HostStatus.SHUTTING_DOWN) {
                    CircularProgressIndicator(
                        modifier = Modifier.size(252.dp),
                        color = ringColor,
                        trackColor = BorderSubtle,
                        strokeWidth = 5.dp,
                    )
                }

                Box(
                    contentAlignment = Alignment.Center,
                    modifier = Modifier
                        .scale(scale)
                        .size(232.dp)
                        .clip(CircleShape)
                        .background(
                            Brush.radialGradient(
                                colors = listOf(
                                    SurfaceDark,
                                    Color(0xFF0A0E14),
                                ),
                            ),
                        )
                        .border(width = 4.dp, color = ringColor, shape = CircleShape)
                        .pointerInput(status, isHostConfigured) {
                            detectTapGestures(
                                onTap = {
                                    if (status == HostStatus.OFF) {
                                        triggerVibration(context, durationMs = 60L)
                                        onPowerClick()
                                    }
                                },
                                onPress = {
                                    isPressed = true
                                    if (status == HostStatus.ONLINE) {
                                        val startTime = System.currentTimeMillis()
                                        val timerJob = scope.launch {
                                            while (true) {
                                                val elapsed = System.currentTimeMillis() - startTime
                                                shutdownHoldProgress =
                                                    (elapsed.toFloat() / SHUTDOWN_HOLD_DURATION_MS).coerceIn(0f, 1f)
                                                if (elapsed >= SHUTDOWN_HOLD_DURATION_MS) {
                                                    triggerVibration(context, durationMs = 65L)
                                                    showShutdownDialog = true
                                                    break
                                                }
                                                delay(25L)
                                            }
                                        }
                                        tryAwaitRelease()
                                        timerJob.cancel()
                                        shutdownHoldProgress = 0f
                                    } else {
                                        tryAwaitRelease()
                                    }
                                    isPressed = false
                                },
                            )
                        },
                ) {
                    if (status == HostStatus.ONLINE && shutdownHoldProgress > 0f) {
                        Canvas(modifier = Modifier.fillMaxSize()) {
                            val stroke = 6.dp.toPx()
                            drawArc(
                                color = ErrorRed,
                                startAngle = -90f,
                                sweepAngle = 360f * shutdownHoldProgress,
                                useCenter = false,
                                topLeft = Offset(stroke, stroke),
                                size = Size(size.width - stroke * 2f, size.height - stroke * 2f),
                                style = Stroke(width = stroke, cap = StrokeCap.Round),
                            )
                        }
                    }

                    Column(
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.Center,
                        modifier = Modifier.padding(horizontal = 20.dp),
                    ) {
                        PowerSymbolIcon(
                            color = iconColor,
                            modifier = Modifier.size(72.dp),
                        )
                        Spacer(modifier = Modifier.height(14.dp))
                        Text(
                            text = buttonLabel,
                            color = if (status == HostStatus.OFF && !isHostConfigured) TextSecondary else TextPrimary,
                            fontSize = if (status == HostStatus.ONLINE) 18.sp else 22.sp,
                            fontWeight = FontWeight.Bold,
                            textAlign = TextAlign.Center,
                        )
                        if (status == HostStatus.BOOTING || status == HostStatus.SHUTTING_DOWN) {
                            Spacer(modifier = Modifier.height(6.dp))
                            Text(
                                text = "$transitionElapsedSec 秒",
                                color = TextSecondary,
                                fontSize = 14.sp,
                            )
                        }
                    }
                }
            }

            Spacer(modifier = Modifier.height(28.dp))

            if (!errorMessage.isNullOrBlank()) {
                Surface(
                    color = Color(0xFF2B1C10),
                    shape = RoundedCornerShape(12.dp),
                    modifier = Modifier.border(1.dp, AccentAmber, RoundedCornerShape(12.dp)),
                ) {
                    Text(
                        text = errorMessage,
                        color = AccentAmber,
                        fontSize = 16.sp,
                        fontWeight = FontWeight.Medium,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.padding(horizontal = 18.dp, vertical = 10.dp),
                    )
                }
            } else if (!isHostConfigured) {
                Text(
                    text = "尚未設定主機 MAC 位址",
                    color = AccentAmber,
                    fontSize = 15.sp,
                    textAlign = TextAlign.Center,
                )
                Spacer(modifier = Modifier.height(12.dp))
                OutlinedButton(onClick = onOpenSettingsClick) {
                    Text(text = "前往設定", color = AccentCyan)
                }
            } else {
                Spacer(modifier = Modifier.height(44.dp))
            }
        }

        Text(
            text = "長按右上角 2 秒進入設定",
            color = TextSecondary.copy(alpha = 0.65f),
            fontSize = 12.sp,
            textAlign = TextAlign.Center,
        )
    }

    if (showShutdownDialog && status == HostStatus.ONLINE) {
        AlertDialog(
            onDismissRequest = { showShutdownDialog = false },
            title = { Text("確認關機") },
            text = { Text("確定要關閉「$hostName」嗎？主機將在 10 秒後關機。") },
            confirmButton = {
                Button(
                    onClick = {
                        showShutdownDialog = false
                        onConfirmShutdown()
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = ErrorRed),
                ) {
                    Text("確定")
                }
            },
            dismissButton = {
                TextButton(onClick = { showShutdownDialog = false }) {
                    Text("取消")
                }
            },
        )
    }
}

@Composable
private fun PowerSymbolIcon(
    color: Color,
    modifier: Modifier = Modifier,
) {
    Canvas(modifier = modifier) {
        val strokeWidth = size.minDimension * 0.11f
        val inset = strokeWidth * 1.1f
        val arcSize = size.minDimension - inset * 2f

        drawArc(
            color = color,
            startAngle = -52f,
            sweepAngle = 284f,
            useCenter = false,
            topLeft = Offset(inset, inset),
            size = Size(arcSize, arcSize),
            style = Stroke(width = strokeWidth, cap = StrokeCap.Round),
        )
        drawLine(
            color = color,
            start = Offset(size.width / 2f, strokeWidth * 0.7f),
            end = Offset(size.width / 2f, size.height * 0.48f),
            strokeWidth = strokeWidth,
            cap = StrokeCap.Round,
        )
    }
}

@Suppress("DEPRECATION")
fun triggerVibration(context: Context, durationMs: Long) {
    runCatching {
        val vibrator: Vibrator? = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            val manager = context.getSystemService(Context.VIBRATOR_MANAGER_SERVICE) as? VibratorManager
            manager?.defaultVibrator
        } else {
            context.getSystemService(Context.VIBRATOR_SERVICE) as? Vibrator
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

private const val SHUTDOWN_HOLD_DURATION_MS = 2_000L
