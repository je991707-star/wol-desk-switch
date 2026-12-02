package com.wol.app.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.wol.app.data.Host
import com.wol.app.network.NetworkMath
import com.wol.app.ui.theme.AccentCyan
import com.wol.app.ui.theme.BgDark
import com.wol.app.ui.theme.BorderSubtle
import com.wol.app.ui.theme.ErrorRed
import com.wol.app.ui.theme.SurfaceDark
import com.wol.app.ui.theme.TextPrimary
import com.wol.app.ui.theme.TextSecondary
import com.wol.app.wol.MacAddress

@Composable
fun SettingsScreen(
    host: Host,
    detectedBroadcast: String,
    resolvedIpDisplay: String,
    lastHealthResultText: String,
    onRefreshBroadcast: () -> Unit,
    onSave: (
        name: String,
        mac: String,
        fixedIp: String,
        broadcastOverride: String,
        token: String,
        bootTimeoutSec: Int,
    ) -> Unit,
    onCancel: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var name by remember(host.id, host.name) { mutableStateOf(host.name) }
    var mac by remember(host.id, host.mac) { mutableStateOf(host.mac) }
    var fixedIp by remember(host.id, host.fixedIp) { mutableStateOf(host.fixedIp) }
    var broadcastOverride by remember(host.id, host.broadcastOverride) {
        mutableStateOf(host.broadcastOverride)
    }
    var token by remember(host.id, host.token) { mutableStateOf(host.token) }
    var timeoutText by remember(host.id, host.bootTimeoutSec) {
        mutableStateOf(host.bootTimeoutSec.toString())
    }

    val isMacValid = MacAddress.isValid(mac)
    val macError = when {
        mac.isBlank() -> "請輸入 MAC 位址（例如 AA:BB:CC:DD:EE:FF 或 AA-BB-CC-DD-EE-FF）"
        !isMacValid -> "MAC 格式錯誤，需為 6 組 16 進位並以 : 或 - 分隔"
        else -> null
    }

    val trimmedFixedIp = fixedIp.trim()
    val isFixedIpValid = trimmedFixedIp.isEmpty() || NetworkMath.isValidIpv4(trimmedFixedIp)
    val fixedIpError = if (!isFixedIpValid) "請輸入有效的 IPv4 位址，或留空改由 ARP 自動解析" else null

    val trimmedBroadcast = broadcastOverride.trim()
    val isBroadcastValid = trimmedBroadcast.isEmpty() || NetworkMath.isValidIpv4(trimmedBroadcast)
    val broadcastError = if (!isBroadcastValid) "請輸入有效的 IPv4 廣播位址，或留空使用自動推算" else null

    val parsedTimeout = timeoutText.trim().toIntOrNull()?.takeIf { it in 10..600 }
    val timeoutError = if (parsedTimeout == null) "請輸入 10 到 600 之間的秒數" else null

    val canSave = isMacValid && isFixedIpValid && isBroadcastValid && parsedTimeout != null

    Column(
        modifier = modifier
            .fillMaxSize()
            .background(BgDark)
            .imePadding()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 20.dp, vertical = 24.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        Text(
            text = "主機設定",
            color = TextPrimary,
            fontSize = 24.sp,
            fontWeight = FontWeight.Bold,
        )

        // Diagnostics card for on-device debugging
        Surface(
            color = SurfaceDark,
            shape = RoundedCornerShape(12.dp),
            modifier = Modifier
                .fillMaxWidth()
                .border(1.dp, BorderSubtle, RoundedCornerShape(12.dp)),
        ) {
            Column(
                modifier = Modifier.padding(14.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Text(
                    text = "連線診斷資訊",
                    color = AccentCyan,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.SemiBold,
                )
                Text(
                    text = "目前解析到的 IP：$resolvedIpDisplay",
                    color = TextPrimary,
                    fontSize = 13.sp,
                    fontFamily = FontFamily.Monospace,
                )
                Text(
                    text = "最後一次 /health 結果：$lastHealthResultText",
                    color = TextSecondary,
                    fontSize = 12.sp,
                    fontFamily = FontFamily.Monospace,
                )
            }
        }

        OutlinedTextField(
            value = name,
            onValueChange = { name = it },
            label = { Text("主機名稱") },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )

        OutlinedTextField(
            value = mac,
            onValueChange = { mac = it },
            label = { Text("MAC 位址") },
            placeholder = { Text("AA:BB:CC:DD:EE:FF 或 AA-BB-CC-DD-EE-FF") },
            isError = macError != null && mac.isNotEmpty(),
            supportingText = {
                if (macError != null) {
                    Text(
                        text = macError,
                        color = if (mac.isEmpty()) TextSecondary else ErrorRed,
                    )
                } else {
                    Text("正規化結果：${MacAddress.normalize(mac)}", color = AccentCyan)
                }
            },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )

        OutlinedTextField(
            value = fixedIp,
            onValueChange = { fixedIp = it },
            label = { Text("固定 IP（選填）") },
            placeholder = { Text("例如 192.168.1.109，留空則自動查 ARP") },
            isError = fixedIpError != null,
            supportingText = {
                if (fixedIpError != null) {
                    Text(fixedIpError, color = ErrorRed)
                } else {
                    Text("填寫後將直接連向此 IP，不做 ARP 掃描", color = TextSecondary)
                }
            },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )

        OutlinedTextField(
            value = token,
            onValueChange = { token = it },
            label = { Text("Agent Token（關機驗證用）") },
            placeholder = { Text("貼上 install.ps1 產生的 Token") },
            supportingText = {
                Text("送出關機指令時以 X-Token Header 傳送給 Windows Agent", color = TextSecondary)
            },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )

        Column(modifier = Modifier.fillMaxWidth()) {
            OutlinedTextField(
                value = broadcastOverride,
                onValueChange = { broadcastOverride = it },
                label = { Text("廣播位址（選填，留空自動推算）") },
                placeholder = {
                    Text(
                        if (detectedBroadcast.isNotEmpty()) {
                            "自動推算：$detectedBroadcast"
                        } else {
                            "例如 192.168.1.255"
                        },
                    )
                },
                isError = broadcastError != null,
                supportingText = {
                    if (broadcastError != null) {
                        Text(broadcastError, color = ErrorRed)
                    } else {
                        val autoText = detectedBroadcast.ifEmpty { "尚未偵測到 Wi-Fi DHCP（預設 255.255.255.255）" }
                        Text("目前自動推算：$autoText", color = TextSecondary)
                    }
                },
                singleLine = true,
                modifier = Modifier.fillMaxWidth(),
            )
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.End,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                if (broadcastOverride.isNotEmpty()) {
                    TextButton(onClick = { broadcastOverride = "" }) {
                        Text("清除覆寫")
                    }
                }
                TextButton(onClick = onRefreshBroadcast) {
                    Text("重新偵測 Wi-Fi")
                }
            }
        }

        OutlinedTextField(
            value = timeoutText,
            onValueChange = { timeoutText = it.filter { ch -> ch.isDigit() } },
            label = { Text("開機逾時（秒）") },
            placeholder = { Text("120") },
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
            isError = timeoutError != null,
            supportingText = {
                if (timeoutError != null) {
                    Text(timeoutError, color = ErrorRed)
                } else {
                    Text("預設 120 秒，逾時未偵測到 /health 回應會回到開機鍵並提示失敗", color = TextSecondary)
                }
            },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )

        Spacer(modifier = Modifier.height(8.dp))

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            OutlinedButton(
                onClick = onCancel,
                modifier = Modifier.weight(1f),
            ) {
                Text("取消")
            }
            Button(
                onClick = {
                    if (canSave) {
                        onSave(
                            name,
                            mac,
                            trimmedFixedIp,
                            trimmedBroadcast,
                            token,
                            parsedTimeout,
                        )
                    }
                },
                enabled = canSave,
                modifier = Modifier.weight(1f),
            ) {
                Text("儲存")
            }
        }
    }
}
