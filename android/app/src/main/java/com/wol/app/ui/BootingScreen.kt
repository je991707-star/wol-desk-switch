package com.wol.app.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.wol.app.ui.theme.AccentAmber
import com.wol.app.ui.theme.AccentCyan
import com.wol.app.ui.theme.BgDark
import com.wol.app.ui.theme.BorderSubtle
import com.wol.app.ui.theme.SurfaceDark
import com.wol.app.ui.theme.TextPrimary
import com.wol.app.ui.theme.TextSecondary

@Composable
fun BootingScreen(
    hostName: String,
    elapsedSec: Int,
    timeoutSec: Int,
    probePorts: List<Int>,
    wolErrorMessage: String?,
    modifier: Modifier = Modifier,
) {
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
            )
            Spacer(modifier = Modifier.height(8.dp))
            Surface(
                color = SurfaceDark,
                shape = RoundedCornerShape(999.dp),
                modifier = Modifier.border(1.dp, AccentCyan, RoundedCornerShape(999.dp)),
            ) {
                Text(
                    text = "開機中",
                    color = AccentCyan,
                    fontSize = 13.sp,
                    modifier = Modifier.padding(horizontal = 14.dp, vertical = 4.dp),
                )
            }
        }

        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            Box(
                contentAlignment = Alignment.Center,
                modifier = Modifier.size(200.dp),
            ) {
                CircularProgressIndicator(
                    modifier = Modifier.size(200.dp),
                    color = AccentCyan,
                    trackColor = BorderSubtle,
                    strokeWidth = 6.dp,
                )
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    Text(
                        text = "$elapsedSec 秒",
                        color = TextPrimary,
                        fontSize = 36.sp,
                        fontWeight = FontWeight.Bold,
                    )
                    Spacer(modifier = Modifier.height(4.dp))
                    Text(
                        text = "逾時 $timeoutSec 秒",
                        color = TextSecondary,
                        fontSize = 13.sp,
                    )
                }
            }

            Spacer(modifier = Modifier.height(28.dp))

            Text(
                text = "已送出 Magic Packet，正在等待主機回應...",
                color = TextPrimary,
                fontSize = 15.sp,
                textAlign = TextAlign.Center,
            )

            Spacer(modifier = Modifier.height(8.dp))

            Text(
                text = "TCP 探測 Port：${probePorts.joinToString(", ")}",
                color = TextSecondary,
                fontSize = 13.sp,
            )

            if (!wolErrorMessage.isNullOrBlank()) {
                Spacer(modifier = Modifier.height(16.dp))
                Text(
                    text = wolErrorMessage,
                    color = AccentAmber,
                    fontSize = 13.sp,
                    textAlign = TextAlign.Center,
                )
            }
        }

        Text(
            text = "長按右上角 2 秒進入設定",
            color = TextSecondary.copy(alpha = 0.65f),
            fontSize = 12.sp,
        )
    }
}
