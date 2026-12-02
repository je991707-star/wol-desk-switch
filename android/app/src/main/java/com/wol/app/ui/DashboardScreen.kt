package com.wol.app.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.wol.app.ui.theme.AccentGreen
import com.wol.app.ui.theme.BgDark
import com.wol.app.ui.theme.BorderSubtle
import com.wol.app.ui.theme.SurfaceDark
import com.wol.app.ui.theme.SurfaceElevated
import com.wol.app.ui.theme.TextPrimary
import com.wol.app.ui.theme.TextSecondary
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

@Composable
fun DashboardScreen(
    hostName: String,
    ipAddress: String?,
    onlineSinceMs: Long?,
    nowMs: Long,
    modifier: Modifier = Modifier,
) {
    val bootTimeText = remember(onlineSinceMs) {
        if (onlineSinceMs == null) {
            "--"
        } else {
            SimpleDateFormat("yyyy-MM-dd HH:mm:ss", Locale.getDefault()).format(Date(onlineSinceMs))
        }
    }
    val elapsedText = remember(onlineSinceMs, nowMs) {
        if (onlineSinceMs == null) {
            "--:--:--"
        } else {
            formatDuration(((nowMs - onlineSinceMs) / 1_000L).coerceAtLeast(0L))
        }
    }

    Column(
        modifier = modifier
            .fillMaxSize()
            .background(BgDark)
            .padding(horizontal = 20.dp, vertical = 28.dp),
        verticalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        // Header: Online status + Host name
        Column(modifier = Modifier.padding(top = 8.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Box(
                    modifier = Modifier
                        .size(12.dp)
                        .clip(CircleShape)
                        .background(AccentGreen),
                )
                Spacer(modifier = Modifier.width(8.dp))
                Text(
                    text = "已開機",
                    color = AccentGreen,
                    fontSize = 16.sp,
                    fontWeight = FontWeight.Bold,
                )
            }
            Spacer(modifier = Modifier.height(6.dp))
            Text(
                text = hostName,
                color = TextPrimary,
                fontSize = 26.sp,
                fontWeight = FontWeight.Bold,
            )
        }

        // Phase 1 Host Status Summary Card
        Surface(
            color = SurfaceDark,
            shape = RoundedCornerShape(16.dp),
            modifier = Modifier
                .fillMaxWidth()
                .border(1.dp, BorderSubtle, RoundedCornerShape(16.dp)),
        ) {
            Column(
                modifier = Modifier.padding(18.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                InfoRow(
                    label = "目前 IP",
                    value = ipAddress ?: "解析中...",
                    monospace = true,
                )
                InfoRow(
                    label = "開機時間",
                    value = bootTimeText,
                    monospace = true,
                )
                InfoRow(
                    label = "已運作時間",
                    value = elapsedText,
                    monospace = true,
                )
            }
        }

        // Reserved area for Phase 2 Monitoring Dashboard
        Surface(
            color = SurfaceDark.copy(alpha = 0.65f),
            shape = RoundedCornerShape(16.dp),
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f)
                .border(1.dp, BorderSubtle.copy(alpha = 0.7f), RoundedCornerShape(16.dp)),
        ) {
            Column(
                modifier = Modifier
                    .fillMaxSize()
                    .padding(18.dp),
                verticalArrangement = Arrangement.SpaceBetween,
            ) {
                Text(
                    text = "監控儀表板（Phase 2 預留區域）",
                    color = TextSecondary,
                    fontSize = 14.sp,
                    fontWeight = FontWeight.Medium,
                )

                Column(
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        PlaceholderTile(title = "CPU", modifier = Modifier.weight(1f))
                        PlaceholderTile(title = "RAM", modifier = Modifier.weight(1f))
                    }
                    Row(
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                        modifier = Modifier.fillMaxWidth(),
                    ) {
                        PlaceholderTile(title = "GPU", modifier = Modifier.weight(1f))
                        PlaceholderTile(title = "溫度 / 網路", modifier = Modifier.weight(1f))
                    }
                }

                Text(
                    text = "將在 Phase 2 串接主機 Agent 後啟用",
                    color = TextSecondary.copy(alpha = 0.65f),
                    fontSize = 12.sp,
                )
            }
        }
    }
}

@Composable
private fun InfoRow(
    label: String,
    value: String,
    monospace: Boolean = false,
) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = label,
            color = TextSecondary,
            fontSize = 14.sp,
        )
        Text(
            text = value,
            color = TextPrimary,
            fontSize = 15.sp,
            fontWeight = FontWeight.Medium,
            fontFamily = if (monospace) FontFamily.Monospace else FontFamily.Default,
        )
    }
}

@Composable
private fun PlaceholderTile(
    title: String,
    modifier: Modifier = Modifier,
) {
    Box(
        modifier = modifier
            .height(76.dp)
            .clip(RoundedCornerShape(12.dp))
            .background(SurfaceElevated.copy(alpha = 0.5f))
            .border(1.dp, BorderSubtle.copy(alpha = 0.5f), RoundedCornerShape(12.dp))
            .padding(12.dp),
    ) {
        Column(verticalArrangement = Arrangement.SpaceBetween, modifier = Modifier.fillMaxSize()) {
            Text(text = title, color = TextSecondary, fontSize = 12.sp)
            Text(text = "--", color = Color(0xFF484F58), fontSize = 20.sp, fontWeight = FontWeight.Bold)
        }
    }
}

private fun formatDuration(totalSeconds: Long): String {
    val hours = totalSeconds / 3600
    val minutes = (totalSeconds % 3600) / 60
    val seconds = totalSeconds % 60
    return "%02d:%02d:%02d".format(hours, minutes, seconds)
}
