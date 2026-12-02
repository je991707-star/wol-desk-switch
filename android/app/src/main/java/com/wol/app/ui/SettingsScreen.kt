package com.wol.app.ui

import androidx.compose.foundation.background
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
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.wol.app.data.Host
import com.wol.app.network.NetworkMath
import com.wol.app.ui.theme.AccentCyan
import com.wol.app.ui.theme.BgDark
import com.wol.app.ui.theme.ErrorRed
import com.wol.app.ui.theme.TextPrimary
import com.wol.app.ui.theme.TextSecondary
import com.wol.app.wol.MacAddress

@Composable
fun SettingsScreen(
    host: Host,
    detectedBroadcast: String,
    onRefreshBroadcast: () -> Unit,
    onSave: (
        name: String,
        mac: String,
        broadcastOverride: String,
        probePorts: List<Int>,
        bootTimeoutSec: Int,
    ) -> Unit,
    onCancel: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var name by remember(host.id, host.name) { mutableStateOf(host.name) }
    var mac by remember(host.id, host.mac) { mutableStateOf(host.mac) }
    var broadcastOverride by remember(host.id, host.broadcastOverride) {
        mutableStateOf(host.broadcastOverride)
    }
    var portsText by remember(host.id, host.probePorts) {
        mutableStateOf(host.probePorts.joinToString(", "))
    }
    var timeoutText by remember(host.id, host.bootTimeoutSec) {
        mutableStateOf(host.bootTimeoutSec.toString())
    }

    val isMacValid = MacAddress.isValid(mac)
    val macError = when {
        mac.isBlank() -> "請輸入 MAC 位址（例如 AA:BB:CC:DD:EE:FF 或 AA-BB-CC-DD-EE-FF）"
        !isMacValid -> "MAC 格式錯誤，需為 6 組 16 進位並以 : 或 - 分隔"
        else -> null
    }

    val trimmedBroadcast = broadcastOverride.trim()
    val isBroadcastValid = trimmedBroadcast.isEmpty() || NetworkMath.isValidIpv4(trimmedBroadcast)
    val broadcastError = if (!isBroadcastValid) "請輸入有效的 IPv4 廣播位址，或留空使用自動推算" else null

    val parsedPorts = parsePorts(portsText)
    val portsError = if (parsedPorts == null) "請輸入有效 port（1–65535），多組請以逗號分隔" else null

    val parsedTimeout = timeoutText.trim().toIntOrNull()?.takeIf { it in 10..600 }
    val timeoutError = if (parsedTimeout == null) "請輸入 10 到 600 之間的秒數" else null

    val canSave = isMacValid && isBroadcastValid && parsedPorts != null && parsedTimeout != null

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
            value = portsText,
            onValueChange = { portsText = it },
            label = { Text("TCP 探測 Port") },
            placeholder = { Text("3389, 445") },
            isError = portsError != null,
            supportingText = {
                if (portsError != null) {
                    Text(portsError, color = ErrorRed)
                } else {
                    Text("預設 3389（RDP）、445（SMB），任一連線成功即判定為已開機", color = TextSecondary)
                }
            },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )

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
                    Text("預設 120 秒，逾時未回應會回到開機鍵並提示失敗", color = TextSecondary)
                }
            },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )

        if (!host.cachedIp.isNullOrBlank()) {
            Text(
                text = "目前快取 IP：${host.cachedIp}",
                color = TextSecondary,
                fontSize = 13.sp,
            )
        }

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
                            trimmedBroadcast,
                            parsedPorts,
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

private fun parsePorts(input: String): List<Int>? {
    val tokens = input.split(',', ' ', '，').map { it.trim() }.filter { it.isNotEmpty() }
    if (tokens.isEmpty()) return null
    val ports = mutableListOf<Int>()
    for (token in tokens) {
        val port = token.toIntOrNull() ?: return null
        if (port !in 1..65535) return null
        ports.add(port)
    }
    return ports.distinct()
}
