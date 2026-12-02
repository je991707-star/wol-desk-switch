package com.wol.app.wol

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class MacAddressTest {
    @Test
    fun acceptsColonSeparatedMac() {
        assertTrue(MacAddress.isValid("AA:BB:CC:DD:EE:FF"))
        assertTrue(MacAddress.isValid("  aa:bb:cc:11:22:33  "))
        assertEquals("AA:BB:CC:11:22:33", MacAddress.normalize("aa:bb:cc:11:22:33"))
        assertArrayEquals(
            byteArrayOf(0xAA.toByte(), 0xBB.toByte(), 0xCC.toByte(), 0x11, 0x22, 0x33),
            MacAddress.parseBytes("aa:bb:cc:11:22:33"),
        )
    }

    @Test
    fun acceptsHyphenSeparatedMac() {
        assertTrue(MacAddress.isValid("00-1A-2B-3C-4D-5E"))
        assertEquals("00:1A:2B:3C:4D:5E", MacAddress.normalize("00-1a-2b-3c-4d-5e"))
        assertArrayEquals(
            byteArrayOf(0x00, 0x1A, 0x2B, 0x3C, 0x4D, 0x5E),
            MacAddress.parseBytes("00-1a-2b-3c-4d-5e"),
        )
    }

    @Test
    fun rejectsMalformedMacAddresses() {
        val invalidInputs = listOf(
            "",
            "AA:BB:CC:DD:EE",
            "AA:BB:CC:DD:EE:FF:00",
            "AA:BB-CC:DD:EE:FF",
            "GG:BB:CC:DD:EE:FF",
            "A:BB:CC:DD:EE:FF",
            "AABBCCDDEEFF",
            "AA:BB:CC:DD:EE:FFF",
        )
        for (input in invalidInputs) {
            assertFalse("Expected invalid: '$input'", MacAddress.isValid(input))
            assertNull("Expected null parseOrNull: '$input'", MacAddress.parseOrNull(input))
            assertNull("Expected null normalizeOrNull: '$input'", MacAddress.normalizeOrNull(input))
        }
    }

    @Test(expected = IllegalArgumentException::class)
    fun parseBytesThrowsOnInvalidInput() {
        MacAddress.parseBytes("not-a-mac")
    }
}
