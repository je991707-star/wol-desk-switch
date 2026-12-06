package com.wol.rouse.wol

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class PairingQrParserTest {
    @Test
    fun parsesJsonPayloadWithApiKeyMacAndHostname() {
        val qr = """{"apiKey":"abc123def456","mac":"02-00-00-00-00-01","hostname":"DESKTOP-PC"}"""
        val parsed = PairingQrParser.parse(qr)
        assertEquals(
            PairingQrData(
                apiKey = "abc123def456",
                mac = "02:00:00:00:00:01",
                hostname = "DESKTOP-PC",
            ),
            parsed,
        )
    }

    @Test
    fun acceptsLegacyTokenFieldInJson() {
        val qr = """{"token":"legacykey999","mac":"a:b:c:d:e:f"}"""
        val parsed = PairingQrParser.parse(qr)
        assertEquals(
            PairingQrData(
                apiKey = "legacykey999",
                mac = "0A:0B:0C:0D:0E:0F",
                hostname = null,
            ),
            parsed,
        )
    }

    @Test
    fun parsesPlainTextApiKey() {
        val parsed = PairingQrParser.parse("  my-plain-api-key-123  ")
        assertEquals(PairingQrData(apiKey = "my-plain-api-key-123"), parsed)
    }

    @Test
    fun rejectsBlankOrInvalidJson() {
        assertNull(PairingQrParser.parse("   "))
        assertNull(PairingQrParser.parse("""{"mac":"02:00:00:00:00:01"}"""))
        assertNull(PairingQrParser.parse("{not valid json"))
    }

    @Test
    fun parsesV2JsonWithValidCertSha256() {
        val fp = "A1B2C3D4E5F60718293A4B5C6D7E8F90112233445566778899AABBCCDDEEFF00"
        val qr = """{"v":2,"apiKey":"abc123def456","mac":"02:00:00:00:00:01","hostname":"WORKSTATION","cert_sha256":"$fp"}"""
        val parsed = PairingQrParser.parse(qr)
        assertEquals(
            PairingQrData(
                version = 2,
                apiKey = "abc123def456",
                mac = "02:00:00:00:00:01",
                hostname = "WORKSTATION",
                certSha256 = fp.lowercase(),
            ),
            parsed,
        )
    }

    @Test
    fun rejectsV2JsonWithoutOrWithInvalidCertSha256() {
        // v2 missing cert_sha256 must NOT silently downgrade to HTTP
        val missingCert = """{"v":2,"apiKey":"abc123","mac":"02:00:00:00:00:01","hostname":"PC"}"""
        assertNull(PairingQrParser.parse(missingCert))

        // Invalid length / non-hex cert_sha256 rejected
        val invalidCert = """{"v":2,"apiKey":"abc123","mac":"02:00:00:00:00:01","cert_sha256":"not-a-valid-sha256"}"""
        assertNull(PairingQrParser.parse(invalidCert))
    }
}
