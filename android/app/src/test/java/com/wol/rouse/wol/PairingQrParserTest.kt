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
}
