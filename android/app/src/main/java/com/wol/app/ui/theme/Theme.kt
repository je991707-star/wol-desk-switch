package com.wol.app.ui.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

val BgDark = Color(0xFF0D1117)
val SurfaceDark = Color(0xFF161B22)
val SurfaceElevated = Color(0xFF1F2630)
val BorderSubtle = Color(0xFF30363D)
val AccentCyan = Color(0xFF38BDF8)
val AccentGreen = Color(0xFF22C55E)
val AccentAmber = Color(0xFFF59E0B)
val ErrorRed = Color(0xFFEF4444)
val TextPrimary = Color(0xFFF0F6FC)
val TextSecondary = Color(0xFF8B949E)

private val WolDarkColorScheme = darkColorScheme(
    primary = AccentCyan,
    onPrimary = Color(0xFF04131C),
    secondary = AccentGreen,
    onSecondary = Color(0xFF04180B),
    tertiary = AccentAmber,
    background = BgDark,
    onBackground = TextPrimary,
    surface = SurfaceDark,
    onSurface = TextPrimary,
    surfaceVariant = SurfaceElevated,
    onSurfaceVariant = TextSecondary,
    outline = BorderSubtle,
    error = ErrorRed,
    onError = Color.White,
)

@Composable
fun WolTheme(content: @Composable () -> Unit) {
    MaterialTheme(
        colorScheme = WolDarkColorScheme,
        content = content,
    )
}
