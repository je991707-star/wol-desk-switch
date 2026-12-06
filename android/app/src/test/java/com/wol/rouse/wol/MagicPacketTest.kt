package com.wol.rouse.wol

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Test

class MagicPacketTest {
    @Test
    fun buildPayloadProduces102BytesWithHeaderAnd16MacRepetitions() {
        val mac = "D4-5D-64-12-34-56"
        val expectedMacBytes = byteArrayOf(0xD4.toByte(), 0x5D, 0x64, 0x12, 0x34, 0x56)

        val payload = MagicPacket.buildPayload(mac)

        assertEquals(102, payload.size)
        for (i in 0 until 6) {
            assertEquals("Header byte $i should be 0xFF", 0xFF.toByte(), payload[i])
        }
        for (rep in 0 until 16) {
            val slice = payload.copyOfRange(6 + rep * 6, 6 + (rep + 1) * 6)
            assertArrayEquals("Repetition $rep mismatch", expectedMacBytes, slice)
        }
    }

    @Test
    fun colonAndHyphenMacProduceIdenticalPayloads() {
        val fromColon = MagicPacket.buildPayload("aa:bb:cc:dd:ee:ff")
        val fromHyphen = MagicPacket.buildPayload("AA-BB-CC-DD-EE-FF")
        assertArrayEquals(fromColon, fromHyphen)
    }

    @Test(expected = IllegalArgumentException::class)
    fun rejectsWrongByteArrayLength() {
        MagicPacket.buildPayload(byteArrayOf(1, 2, 3, 4, 5))
    }

    @Test(expected = IllegalArgumentException::class)
    fun rejectsInvalidMacString() {
        MagicPacket.buildPayload("ZZ:BB:CC:DD:EE:FF")
    }
}
