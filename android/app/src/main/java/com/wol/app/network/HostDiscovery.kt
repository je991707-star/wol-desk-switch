package com.wol.app.network

import android.content.Context
import android.net.wifi.WifiManager
import com.wol.app.wol.MagicPacket
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.cancelChildren
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.selects.select
import kotlinx.coroutines.withContext
import java.io.File
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.Inet4Address
import java.net.InetAddress
import java.net.InetSocketAddress
import java.net.NetworkInterface
import java.net.Socket

data class WifiSubnetInfo(
    val deviceIp: String,
    val prefixLength: Int,
    val broadcastAddress: String,
)

interface HostNetworkClient {
    fun detectWifiSubnet(): WifiSubnetInfo?
    suspend fun sendMagicPacket(mac: String, broadcastAddress: String)
    suspend fun probeTcpAny(ip: String, ports: List<Int>, timeoutMs: Int = DEFAULT_TCP_TIMEOUT_MS): Boolean
    suspend fun resolveIpByMac(mac: String): String?

    companion object {
        const val DEFAULT_TCP_TIMEOUT_MS = 1_000
    }
}

class AndroidHostNetworkClient(
    context: Context,
) : HostNetworkClient {
    private val appContext = context.applicationContext
    private val wifiManager: WifiManager? =
        appContext.getSystemService(Context.WIFI_SERVICE) as? WifiManager

    @Suppress("DEPRECATION")
    override fun detectWifiSubnet(): WifiSubnetInfo? {
        val dhcp = runCatching { wifiManager?.dhcpInfo }.getOrNull()
        if (dhcp != null && dhcp.ipAddress != 0) {
            val deviceIp = NetworkMath.littleEndianIntToIpv4(dhcp.ipAddress)
            val maskBigEndian = if (dhcp.netmask != 0) {
                NetworkMath.littleEndianIntToBigEndian(dhcp.netmask)
            } else {
                null
            }
            val prefixFromDhcp = maskBigEndian?.let { NetworkMath.maskBigEndianToPrefixLength(it) }
            val prefix = prefixFromDhcp
                ?: findPrefixLengthForIp(deviceIp)
                ?: NetworkMath.DEFAULT_PREFIX_LENGTH
            val broadcast = NetworkMath.calculateBroadcast(deviceIp, prefix)
                ?: NetworkMath.calculateBroadcastFromDhcp(dhcp.ipAddress, dhcp.netmask)
                ?: NetworkMath.DEFAULT_BROADCAST_FALLBACK
            return WifiSubnetInfo(
                deviceIp = deviceIp,
                prefixLength = prefix,
                broadcastAddress = broadcast,
            )
        }
        return detectSubnetFromNetworkInterfaces()
    }

    override suspend fun sendMagicPacket(mac: String, broadcastAddress: String) {
        MagicPacket.send(
            mac = mac,
            broadcastAddress = broadcastAddress,
            wifiManager = wifiManager,
        )
    }

    override suspend fun probeTcpAny(
        ip: String,
        ports: List<Int>,
        timeoutMs: Int,
    ): Boolean = withContext(Dispatchers.IO) {
        val validPorts = ports.filter { it in 1..65535 }.distinct()
        if (validPorts.isEmpty()) return@withContext false

        if (validPorts.size == 1) {
            return@withContext probeSinglePort(ip, validPorts.first(), timeoutMs)
        }

        coroutineScope {
            val jobs = validPorts.map { port ->
                async(Dispatchers.IO) {
                    probeSinglePort(ip, port, timeoutMs)
                }
            }
            var remaining = jobs.toMutableList()
            while (remaining.isNotEmpty()) {
                val (winner, succeeded) = select {
                    for (job in remaining) {
                        job.onAwait { result -> job to result }
                    }
                }
                if (succeeded) {
                    coroutineContext.cancelChildren()
                    return@coroutineScope true
                }
                remaining.remove(winner)
            }
            false
        }
    }

    override suspend fun resolveIpByMac(mac: String): String? = withContext(Dispatchers.IO) {
        val subnet = detectWifiSubnet()
        if (subnet != null) {
            val targets = NetworkMath.subnetScanTargets(subnet.deviceIp, subnet.prefixLength)
            scanSubnetWithUdp(targets)
            delay(ARP_SETTLE_DELAY_MS)
        }
        val arpContent = runCatching { File(ARP_TABLE_PATH).readText() }.getOrNull() ?: return@withContext null
        ArpParser.findIpForMac(arpContent, mac)
    }

    private fun scanSubnetWithUdp(targets: List<String>) {
        if (targets.isEmpty()) return
        val probeByte = byteArrayOf(0)
        runCatching {
            DatagramSocket().use { socket ->
                for (ip in targets) {
                    runCatching {
                        val address = InetAddress.getByName(ip)
                        val packet = DatagramPacket(probeByte, probeByte.size, address, SUBNET_SCAN_UDP_PORT)
                        socket.send(packet)
                    }
                }
            }
        }
    }

    private fun probeSinglePort(ip: String, port: Int, timeoutMs: Int): Boolean {
        return try {
            Socket().use { socket ->
                socket.connect(InetSocketAddress(ip, port), timeoutMs)
                true
            }
        } catch (_: Exception) {
            false
        }
    }

    private fun findPrefixLengthForIp(targetIp: String): Int? {
        return runCatching {
            val interfaces = NetworkInterface.getNetworkInterfaces() ?: return null
            while (interfaces.hasMoreElements()) {
                val iface = interfaces.nextElement()
                for (addr in iface.interfaceAddresses) {
                    val inet = addr.address
                    if (inet is Inet4Address && inet.hostAddress == targetIp) {
                        val prefix = addr.networkPrefixLength.toInt()
                        if (prefix in 1..30) return prefix
                    }
                }
            }
            null
        }.getOrNull()
    }

    private fun detectSubnetFromNetworkInterfaces(): WifiSubnetInfo? {
        return runCatching {
            val interfaces = NetworkInterface.getNetworkInterfaces()?.toList().orEmpty()
            val ordered = interfaces.sortedByDescending { it.name.startsWith("wlan", ignoreCase = true) }
            for (iface in ordered) {
                if (!iface.isUp || iface.isLoopback) continue
                for (addr in iface.interfaceAddresses) {
                    val inet = addr.address
                    if (inet is Inet4Address && !inet.isLoopbackAddress) {
                        val ip = inet.hostAddress ?: continue
                        val prefix = addr.networkPrefixLength.toInt().takeIf { it in 1..30 }
                            ?: NetworkMath.DEFAULT_PREFIX_LENGTH
                        val broadcast = addr.broadcast?.hostAddress
                            ?: NetworkMath.calculateBroadcast(ip, prefix)
                            ?: NetworkMath.DEFAULT_BROADCAST_FALLBACK
                        return WifiSubnetInfo(
                            deviceIp = ip,
                            prefixLength = prefix,
                            broadcastAddress = broadcast,
                        )
                    }
                }
            }
            null
        }.getOrNull()
    }

    companion object {
        private const val ARP_TABLE_PATH = "/proc/net/arp"
        private const val SUBNET_SCAN_UDP_PORT = 47899
        private const val ARP_SETTLE_DELAY_MS = 350L
    }
}
