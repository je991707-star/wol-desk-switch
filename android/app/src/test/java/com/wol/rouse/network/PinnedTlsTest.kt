package com.wol.rouse.network

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import java.math.BigInteger
import java.security.Principal
import java.security.PublicKey
import java.security.cert.X509Certificate
import java.util.Date
import javax.net.ssl.SSLHandshakeException

class PinnedTlsTest {
    private fun fakeCert(derBytes: ByteArray): X509Certificate = object : X509Certificate() {
        override fun getEncoded(): ByteArray = derBytes.copyOf()
        override fun checkValidity() = Unit
        override fun checkValidity(date: Date?) = Unit
        override fun getVersion(): Int = 3
        override fun getSerialNumber(): BigInteger = BigInteger.ONE
        override fun getIssuerDN(): Principal = Principal { "CN=Rouse Host" }
        override fun getSubjectDN(): Principal = Principal { "CN=Rouse Host" }
        override fun getNotBefore(): Date = Date(0)
        override fun getNotAfter(): Date = Date(Long.MAX_VALUE)
        override fun getTBSCertificate(): ByteArray = derBytes
        override fun getSignature(): ByteArray = ByteArray(0)
        override fun getSigAlgName(): String = "SHA256withECDSA"
        override fun getSigAlgOID(): String = "1.2.840.10045.4.3.2"
        override fun getSigAlgParams(): ByteArray? = null
        override fun getIssuerUniqueID(): BooleanArray? = null
        override fun getSubjectUniqueID(): BooleanArray? = null
        override fun getKeyUsage(): BooleanArray? = null
        override fun getBasicConstraints(): Int = -1
        override fun verify(key: PublicKey?) = Unit
        override fun verify(key: PublicKey?, sigProvider: String?) = Unit
        override fun toString(): String = "FakeX509Certificate"
        override fun getPublicKey(): PublicKey = throw UnsupportedOperationException()
        override fun hasUnsupportedCriticalExtension(): Boolean = false
        override fun getCriticalExtensionOIDs(): MutableSet<String> = mutableSetOf()
        override fun getNonCriticalExtensionOIDs(): MutableSet<String> = mutableSetOf()
        override fun getExtensionValue(oid: String?): ByteArray? = null
    }

    @Test
    fun certFingerprintNormalizeAndMatchesCaseInsensitively() {
        val der = "rouse-host-test-der-certificate-A".toByteArray(Charsets.UTF_8)
        val fp = CertFingerprint.sha256Hex(der)
        assertEquals(64, fp.length)
        assertTrue(CertFingerprint.matches(fp, der))
        assertTrue(CertFingerprint.matches(fp.uppercase(), der))

        val colonFormatted = fp.chunked(2).joinToString(":")
        assertEquals(fp, CertFingerprint.normalize(colonFormatted))
        assertTrue(CertFingerprint.matches(colonFormatted, der))

        assertFalse(CertFingerprint.matches(fp, "different-cert-der".toByteArray(Charsets.UTF_8)))
        assertNull(CertFingerprint.normalize("too-short"))
        assertNull(CertFingerprint.normalize("z".repeat(64)))
    }

    @Test
    fun pinnedTrustManagerAcceptsMatchingCertAndRejectsMismatch() {
        val derA = "rouse-host-cert-A".toByteArray(Charsets.UTF_8)
        val derB = "rouse-host-cert-B".toByteArray(Charsets.UTF_8)
        val fpA = CertFingerprint.sha256Hex(derA)

        val tm = PinnedCertTrustManager(fpA)
        assertTrue(tm.acceptedIssuers.isEmpty())

        // Matching certificate passes
        tm.checkServerTrusted(arrayOf(fakeCert(derA)), "ECDHE_ECDSA")

        // Mismatched certificate throws CertPinMismatchException
        val err = assertThrows(CertPinMismatchException::class.java) {
            tm.checkServerTrusted(arrayOf(fakeCert(derB)), "ECDHE_ECDSA")
        }
        assertEquals(fpA, err.expectedFingerprint)
        assertEquals(CertFingerprint.sha256Hex(derB), err.actualFingerprint)

        // Wrapped inside SSLHandshakeException is still detected
        val wrapped = SSLHandshakeException("Handshake failed").apply { initCause(err) }
        assertTrue(CertFingerprint.isCertPinMismatch(wrapped))
        assertFalse(CertFingerprint.isCertPinMismatch(SSLHandshakeException("Other TLS error")))
    }

    @Test
    fun endpointResolverNeverDowngradesPinnedHostToHttp() {
        val fp = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

        assertEquals(
            "https://192.168.1.105:47801/metrics",
            HostEndpointResolver.buildUrl("192.168.1.105", "/metrics", fp),
        )
        assertEquals(
            "https://192.168.1.105:47801/health",
            HostEndpointResolver.buildUrl("192.168.1.105", "health", fp.uppercase()),
        )

        // Legacy host without certSha256 uses HTTP 47800
        assertEquals(
            "http://192.168.1.105:47800/metrics",
            HostEndpointResolver.buildUrl("192.168.1.105", "/metrics", ""),
        )
        assertEquals(
            "http://192.168.1.105:47800/health",
            HostEndpointResolver.buildUrl("192.168.1.105", "/health", null),
        )

        // Corrupt non-blank certSha256 MUST throw rather than falling back to HTTP
        assertThrows(IllegalArgumentException::class.java) {
            HostEndpointResolver.buildUrl("192.168.1.105", "/metrics", "corrupted-pin")
        }
    }

    @Test
    fun pinnedTlsConfigCreatesIsolatedSocketFactory() {
        val fp = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
        val config = PinnedTlsConfig.create(fp)
        assertEquals(fp, config.fingerprint)
        assertNotNull(config.socketFactory)
        assertTrue(config.socketFactory is Tls12SocketFactory)
    }
}
