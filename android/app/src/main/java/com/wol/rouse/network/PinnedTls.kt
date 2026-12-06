package com.wol.rouse.network

import java.net.InetAddress
import java.net.Socket
import java.security.MessageDigest
import java.security.SecureRandom
import java.security.cert.CertificateException
import java.security.cert.X509Certificate
import javax.net.ssl.HostnameVerifier
import javax.net.ssl.SSLContext
import javax.net.ssl.SSLSocket
import javax.net.ssl.SSLSocketFactory
import javax.net.ssl.TrustManager
import javax.net.ssl.X509TrustManager

/**
 * Thrown when a Rouse Host TLS leaf certificate SHA-256 fingerprint does not match
 * the pinned fingerprint stored for that host.
 */
class CertPinMismatchException(
    val expectedFingerprint: String,
    val actualFingerprint: String,
) : CertificateException(
    "Host certificate SHA-256 mismatch (expected=${expectedFingerprint.take(8)}…, actual=${actualFingerprint.take(8)}…)",
)

object CertFingerprint {
    private val hexChars = "0123456789abcdef".toCharArray()
    private val hex64Regex = Regex("^[0-9a-f]{64}$")

    /**
     * Normalizes a SHA-256 hex fingerprint (trims whitespace, strips optional colons, lowercases)
     * and validates it is exactly 64 hex characters. Returns null if invalid.
     */
    fun normalize(raw: String?): String? {
        if (raw.isNullOrBlank()) return null
        val cleaned = raw.trim().replace(":", "").lowercase()
        return if (hex64Regex.matches(cleaned)) cleaned else null
    }

    /**
     * Computes the 64-character lowercase hex SHA-256 digest of raw DER certificate bytes.
     */
    fun sha256Hex(derBytes: ByteArray): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(derBytes)
        val out = CharArray(digest.size * 2)
        for (i in digest.indices) {
            val v = digest[i].toInt() and 0xFF
            out[i * 2] = hexChars[v ushr 4]
            out[i * 2 + 1] = hexChars[v and 0x0F]
        }
        return String(out)
    }

    /**
     * Constant-time, case-insensitive comparison between expectedHex and SHA-256(certDerBytes).
     */
    fun matches(expectedHex: String?, certDerBytes: ByteArray): Boolean {
        val normalizedExpected = normalize(expectedHex) ?: return false
        val actualHex = sha256Hex(certDerBytes)
        return MessageDigest.isEqual(
            normalizedExpected.toByteArray(Charsets.US_ASCII),
            actualHex.toByteArray(Charsets.US_ASCII),
        )
    }

    /**
     * Walks the throwable cause chain to check whether a TLS failure was caused by a pinned
     * certificate fingerprint mismatch.
     */
    fun isCertPinMismatch(throwable: Throwable?): Boolean {
        var cur = throwable
        var depth = 0
        while (cur != null && depth < 16) {
            if (cur is CertPinMismatchException) return true
            cur = cur.cause
            depth++
        }
        return false
    }
}

/**
 * Strict per-host X509TrustManager that verifies ONLY the leaf certificate DER SHA-256 fingerprint.
 * Never delegates to system CA roots and never ignores mismatches.
 */
class PinnedCertTrustManager(
    expectedFingerprint: String,
) : X509TrustManager {
    val normalizedFingerprint: String = CertFingerprint.normalize(expectedFingerprint)
        ?: throw IllegalArgumentException("Invalid SHA-256 certificate fingerprint")

    override fun checkClientTrusted(chain: Array<out X509Certificate>?, authType: String?) {
        throw CertificateException("Client authentication is not supported")
    }

    override fun checkServerTrusted(chain: Array<out X509Certificate>?, authType: String?) {
        if (chain.isNullOrEmpty()) {
            throw CertPinMismatchException(normalizedFingerprint, "")
        }
        val leafDer = chain[0].encoded
        val actual = CertFingerprint.sha256Hex(leafDer)
        if (!CertFingerprint.matches(normalizedFingerprint, leafDer)) {
            throw CertPinMismatchException(normalizedFingerprint, actual)
        }
    }

    override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()
}

/**
 * SSLSocketFactory wrapper enforcing TLS 1.2+ on every socket (compatible with Android 7 / API 24).
 */
class Tls12SocketFactory(
    private val delegate: SSLSocketFactory,
) : SSLSocketFactory() {

    override fun getDefaultCipherSuites(): Array<String> = delegate.defaultCipherSuites

    override fun getSupportedCipherSuites(): Array<String> = delegate.supportedCipherSuites

    override fun createSocket(s: Socket?, host: String?, port: Int, autoClose: Boolean): Socket =
        patchProtocols(delegate.createSocket(s, host, port, autoClose))

    override fun createSocket(host: String?, port: Int): Socket =
        patchProtocols(delegate.createSocket(host, port))

    override fun createSocket(host: String?, port: Int, localHost: InetAddress?, localPort: Int): Socket =
        patchProtocols(delegate.createSocket(host, port, localHost, localPort))

    override fun createSocket(host: InetAddress?, port: Int): Socket =
        patchProtocols(delegate.createSocket(host, port))

    override fun createSocket(address: InetAddress?, port: Int, localAddress: InetAddress?, localPort: Int): Socket =
        patchProtocols(delegate.createSocket(address, port, localAddress, localPort))

    private fun patchProtocols(socket: Socket): Socket {
        if (socket is SSLSocket) {
            val supported = socket.supportedProtocols.toSet()
            val enabled = listOf("TLSv1.3", "TLSv1.2").filter { it in supported }
            if (enabled.isNotEmpty()) {
                socket.enabledProtocols = enabled.toTypedArray()
            }
        }
        return socket
    }
}

/**
 * Isolated per-fingerprint TLS configuration for Rouse Host connections.
 * Never installed as global HttpsURLConnection / SSLContext default.
 */
class PinnedTlsConfig private constructor(
    val fingerprint: String,
    val socketFactory: SSLSocketFactory,
    val hostnameVerifier: HostnameVerifier,
) {
    companion object {
        private val allowAnyHostname = HostnameVerifier { _, _ -> true }

        fun create(expectedFingerprint: String): PinnedTlsConfig {
            val tm = PinnedCertTrustManager(expectedFingerprint)
            val sslContext = SSLContext.getInstance("TLSv1.2")
            sslContext.init(null, arrayOf<TrustManager>(tm), SecureRandom())
            return PinnedTlsConfig(
                fingerprint = tm.normalizedFingerprint,
                socketFactory = Tls12SocketFactory(sslContext.socketFactory),
                hostnameVerifier = allowAnyHostname,
            )
        }
    }
}

/**
 * Pure Kotlin endpoint resolver guaranteeing that hosts with a pinned cert fingerprint
 * ALWAYS use HTTPS port 47801 and NEVER silently downgrade to HTTP port 47800.
 */
object HostEndpointResolver {
    const val HTTP_PORT = 47800
    const val HTTPS_PORT = 47801

    fun buildUrl(ip: String, path: String, certSha256: String?): String {
        val cleanPath = if (path.startsWith("/")) path else "/$path"
        if (!certSha256.isNullOrBlank()) {
            // Validate fingerprint is non-corrupt; never fall back to HTTP.
            requireNotNull(CertFingerprint.normalize(certSha256)) {
                "Invalid pinned cert_sha256 for host $ip"
            }
            return "https://$ip:$HTTPS_PORT$cleanPath"
        }
        return "http://$ip:$HTTP_PORT$cleanPath"
    }
}
