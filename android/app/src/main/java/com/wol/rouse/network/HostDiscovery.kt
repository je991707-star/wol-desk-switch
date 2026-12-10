package com.wol.rouse.network

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.wifi.WifiManager
import com.wol.rouse.wol.MacAddress
import com.wol.rouse.wol.MagicPacket
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import java.io.File
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.HttpURLConnection
import java.net.Inet4Address
import java.net.InetAddress
import java.net.NetworkInterface
import java.net.URL
import java.util.concurrent.ConcurrentHashMap
import javax.net.ssl.HttpsURLConnection

data class WifiSubnetInfo(
    val deviceIp: String,
    val prefixLength: Int,
    val broadcastAddress: String,
)

interface HostNetworkClient {
    fun isWifiConnected(): Boolean
    fun detectWifiSubnet(): WifiSubnetInfo?
    suspend fun sendMagicPacket(mac: String, broadcastAddress: String)
    suspend fun resolveIpByMac(
        mac: String,
        nowMs: Long = System.currentTimeMillis(),
        forceSubnetScan: Boolean = false,
    ): String?
    suspend fun checkAgentHealth(ip: String, expectedMac: String, certSha256: String? = null): HealthCheckResult
    suspend fun pingHost(ip: String, timeoutSec: Int = 1): PingResult
    suspend fun fetchMetrics(ip: String, apiKey: String, certSha256: String? = null): MetricsFetchResult
    suspend fun requestShutdown(ip: String, apiKey: String, certSha256: String? = null): ShutdownResult

    companion object {
        const val AGENT_PORT = HostEndpointResolver.HTTP_PORT
        const val AGENT_HTTPS_PORT = HostEndpointResolver.HTTPS_PORT
        const val HEALTH_TIMEOUT_MS = 2_000
        const val METRICS_TIMEOUT_MS = 2_000
        const val SHUTDOWN_TIMEOUT_MS = 3_000
        const val SUBNET_SCAN_MIN_INTERVAL_MS = 60_000L
    }
}

class AndroidHostNetworkClient(
    context: Context,
) : HostNetworkClient {
    private val appContext = context.applicationContext
    private val connectivityManager: ConnectivityManager? =
        appContext.getSystemService(Context.CONNECTIVITY_SERVICE) as? ConnectivityManager
    private val wifiManager: WifiManager? =
        appContext.getSystemService(Context.WIFI_SERVICE) as? WifiManager

    private val json = Json {
        ignoreUnknownKeys = true
    }

    // Per-fingerprint cached TLS config (SSLSocketFactory + HostnameVerifier) so Android's
    // internal HTTP/1.1 connection pool recognizes the same Address and reuses keep-alive TLS sockets.
    // Never installed as global HttpsURLConnection / SSLContext default.
    private val tlsConfigsByFingerprint = ConcurrentHashMap<String, PinnedTlsConfig>()

    // Serializes subnet UDP scans across concurrent multi-host polls so sibling hosts wait
    // for an in-flight scan to finish and immediately read the populated ARP table.
    private val subnetScanMutex = Mutex()

    @Volatile
    private var lastSubnetScanAtMs: Long = 0L

    @Suppress("DEPRECATION")
    override fun isWifiConnected(): Boolean {
        val cm = connectivityManager
        if (cm != null) {
            val active = runCatching { cm.activeNetwork }.getOrNull()
            if (active != null) {
                val caps = runCatching { cm.getNetworkCapabilities(active) }.getOrNull()
                if (caps != null && caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) {
                    return true
                }
            }
            val anyWifi = runCatching {
                cm.allNetworks.any { net ->
                    cm.getNetworkCapabilities(net)?.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) == true
                }
            }.getOrDefault(false)
            return anyWifi
        }
        val dhcp = runCatching { wifiManager?.dhcpInfo }.getOrNull()
        return dhcp != null && dhcp.ipAddress != 0
    }

    private fun openHostConnection(
        ip: String,
        path: String,
        certSha256: String?,
        connectTimeoutMs: Int,
        readTimeoutMs: Int,
    ): HttpURLConnection {
        val urlStr = HostEndpointResolver.buildUrl(ip, path, certSha256)
        val conn = URL(urlStr).openConnection() as HttpURLConnection
        conn.connectTimeout = connectTimeoutMs
        conn.readTimeout = readTimeoutMs
        conn.useCaches = false
        conn.setRequestProperty("Connection", "keep-alive")

        if (!certSha256.isNullOrBlank()) {
            val normFp = requireNotNull(CertFingerprint.normalize(certSha256)) {
                "Invalid pinned cert_sha256"
            }
            val tlsCfg = tlsConfigsByFingerprint.computeIfAbsent(normFp) { fp ->
                PinnedTlsConfig.create(fp)
            }
            val httpsConn = conn as HttpsURLConnection
            httpsConn.sslSocketFactory = tlsCfg.socketFactory
            httpsConn.hostnameVerifier = tlsCfg.hostnameVerifier
        }
        return conn
    }

    private fun drainErrorStream(conn: HttpURLConnection) {
        runCatching { conn.errorStream?.use { it.readBytes() } }
    }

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

    /**
     * Resolves host IP from `/proc/net/arp`:
     * 1. Reads `/proc/net/arp` directly first; returns immediately if found (no scan).
     * 2. Serializes subnet UDP scans via [subnetScanMutex] so concurrent multi-host polls
     *    await an in-flight scan instead of failing immediately under the 60s cooldown.
     * 3. Only triggers a subnet UDP scan if still not found AND (forceSubnetScan or >=60s elapsed).
     * 4. Reads `/proc/net/arp` again after the scan settles.
     */
    override suspend fun resolveIpByMac(
        mac: String,
        nowMs: Long,
        forceSubnetScan: Boolean,
    ): String? = withContext(Dispatchers.IO) {
        readArpTableAndFind(mac)?.let { return@withContext it }

        subnetScanMutex.withLock {
            readArpTableAndFind(mac)?.let { return@withLock it }

            val currentMs = maxOf(nowMs, System.currentTimeMillis())
            val elapsedSinceLastScan = currentMs - lastSubnetScanAtMs
            if (!forceSubnetScan &&
                lastSubnetScanAtMs > 0L &&
                elapsedSinceLastScan < HostNetworkClient.SUBNET_SCAN_MIN_INTERVAL_MS
            ) {
                return@withLock null
            }

            val subnet = detectWifiSubnet() ?: return@withLock null
            val targets = NetworkMath.subnetScanTargets(subnet.deviceIp, subnet.prefixLength)
            scanSubnetWithUdp(targets)
            delay(ARP_SETTLE_DELAY_MS)
            lastSubnetScanAtMs = System.currentTimeMillis()
            readArpTableAndFind(mac)
        }
    }

    override suspend fun checkAgentHealth(
        ip: String,
        expectedMac: String,
        certSha256: String?,
    ): HealthCheckResult =
        withContext(Dispatchers.IO) {
            var connection: HttpURLConnection? = null
            try {
                connection = openHostConnection(
                    ip = ip,
                    path = "/health",
                    certSha256 = certSha256,
                    connectTimeoutMs = HostNetworkClient.HEALTH_TIMEOUT_MS,
                    readTimeoutMs = HostNetworkClient.HEALTH_TIMEOUT_MS,
                ).apply {
                    requestMethod = "GET"
                }
                val code = connection.responseCode
                if (code != HttpURLConnection.HTTP_OK) {
                    drainErrorStream(connection)
                    return@withContext HealthCheckResult.Failure(ip = ip, reason = "HTTP $code")
                }

                val body = connection.inputStream.bufferedReader().use { it.readText() }
                val payload = json.decodeFromString<AgentHealthPayload>(body)
                val normalizedExpected = MacAddress.normalizeOrNull(expectedMac)
                val normalizedActual = MacAddress.normalizeOrNull(payload.mac)

                if (normalizedExpected != null && normalizedActual == normalizedExpected) {
                    HealthCheckResult.Online(
                        ip = ip,
                        hostname = payload.hostname,
                        mac = normalizedActual,
                        uptimeSec = payload.uptimeSec,
                    )
                } else {
                    HealthCheckResult.MacMismatch(
                        ip = ip,
                        reportedMac = normalizedActual ?: payload.mac.ifBlank { "(空白)" },
                    )
                }
            } catch (e: Exception) {
                connection?.disconnect()
                if (CertFingerprint.isCertPinMismatch(e)) {
                    HealthCheckResult.CertMismatch(ip = ip)
                } else {
                    HealthCheckResult.Failure(
                        ip = ip,
                        reason = e.message?.take(80) ?: e::class.java.simpleName,
                    )
                }
            }
        }

    override suspend fun pingHost(ip: String, timeoutSec: Int): PingResult =
        withContext(Dispatchers.IO) {
            if (!NetworkMath.isValidIpv4(ip)) {
                return@withContext PingResult.Unreachable(ip)
            }
            val sec = timeoutSec.coerceIn(1, 5)
            val pingBin = if (File(ANDROID_PING_BIN).exists()) ANDROID_PING_BIN else "ping"
            var process: Process? = null
            try {
                process = ProcessBuilder(pingBin, "-c", "1", "-W", sec.toString(), ip)
                    .redirectErrorStream(true)
                    .start()
                val output = process.inputStream.bufferedReader().use { it.readText() }
                val exitCode = process.waitFor()
                if (exitCode == 0) {
                    PingResult.Reachable(
                        ip = ip,
                        rttMs = PingOutputParser.parseRttMs(output),
                    )
                } else {
                    PingResult.Unreachable(ip)
                }
            } catch (_: Exception) {
                PingResult.Unreachable(ip)
            } finally {
                process?.destroy()
            }
        }

    override suspend fun fetchMetrics(
        ip: String,
        apiKey: String,
        certSha256: String?,
    ): MetricsFetchResult =
        withContext(Dispatchers.IO) {
            var connection: HttpURLConnection? = null
            try {
                connection = openHostConnection(
                    ip = ip,
                    path = "/metrics",
                    certSha256 = certSha256,
                    connectTimeoutMs = HostNetworkClient.METRICS_TIMEOUT_MS,
                    readTimeoutMs = HostNetworkClient.METRICS_TIMEOUT_MS,
                ).apply {
                    requestMethod = "GET"
                    setRequestProperty("X-API-Key", apiKey)
                }
                when (val code = connection.responseCode) {
                    HttpURLConnection.HTTP_OK -> {
                        val body = connection.inputStream.bufferedReader().use { it.readText() }
                        MetricsFetchResult.Success(AgentMetricsParser.parse(body))
                    }
                    HttpURLConnection.HTTP_UNAUTHORIZED -> {
                        drainErrorStream(connection)
                        MetricsFetchResult.Unauthorized
                    }
                    else -> {
                        drainErrorStream(connection)
                        MetricsFetchResult.Failure("HTTP $code")
                    }
                }
            } catch (e: Exception) {
                connection?.disconnect()
                if (CertFingerprint.isCertPinMismatch(e)) {
                    MetricsFetchResult.CertMismatch
                } else {
                    MetricsFetchResult.Failure(e.message?.take(80) ?: e::class.java.simpleName)
                }
            }
        }

    override suspend fun requestShutdown(
        ip: String,
        apiKey: String,
        certSha256: String?,
    ): ShutdownResult =
        withContext(Dispatchers.IO) {
            var connection: HttpURLConnection? = null
            try {
                connection = openHostConnection(
                    ip = ip,
                    path = "/power/shutdown",
                    certSha256 = certSha256,
                    connectTimeoutMs = HostNetworkClient.SHUTDOWN_TIMEOUT_MS,
                    readTimeoutMs = HostNetworkClient.SHUTDOWN_TIMEOUT_MS,
                ).apply {
                    requestMethod = "POST"
                    doOutput = true
                    setRequestProperty("X-API-Key", apiKey)
                    setFixedLengthStreamingMode(0)
                }
                connection.outputStream.use { /* empty POST body */ }

                when (val code = connection.responseCode) {
                    in 200..299 -> {
                        runCatching { connection.inputStream.use { it.readBytes() } }
                        ShutdownResult.Accepted
                    }
                    HttpURLConnection.HTTP_UNAUTHORIZED -> {
                        drainErrorStream(connection)
                        ShutdownResult.Unauthorized
                    }
                    else -> {
                        drainErrorStream(connection)
                        ShutdownResult.Failure("HTTP $code")
                    }
                }
            } catch (e: Exception) {
                connection?.disconnect()
                if (CertFingerprint.isCertPinMismatch(e)) {
                    ShutdownResult.CertMismatch
                } else {
                    ShutdownResult.Failure(e.message?.take(80) ?: e::class.java.simpleName)
                }
            }
        }

    private fun readArpTableAndFind(mac: String): String? {
        val arpContent = runCatching { File(ARP_TABLE_PATH).readText() }.getOrNull() ?: return null
        return ArpParser.findIpForMac(arpContent, mac)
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
            val ordered = interfaces.filter { iface ->
                val n = iface.name.lowercase()
                n.startsWith("wlan") || n.startsWith("wifi") || n.startsWith("eth")
            }.sortedByDescending { it.name.startsWith("wlan", ignoreCase = true) }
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
        private const val ANDROID_PING_BIN = "/system/bin/ping"
        private const val SUBNET_SCAN_UDP_PORT = 47899
        private const val ARP_SETTLE_DELAY_MS = 350L
    }
}
