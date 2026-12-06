package com.wol.rouse.network

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ArpParserTest {
    private val sampleArpTable = """
        IP address       HW type     Flags       HW address            Mask     Device
        192.168.1.1      0x1         0x2         aa:bb:cc:0:0:1        *        wlan0
        192.168.1.42     0x1         0x2         d4:5d:64:12:34:56     *        wlan0
        192.168.1.99     0x1         0x0         00:00:00:00:00:00     *        wlan0
        192.168.1.100    0x1         0x0         d4:5d:64:12:34:56     *        wlan0
        10.0.0.5         0x1         0x6         11:22:33:44:55:66     *        eth0
        malformed line here
    """.trimIndent()

    @Test
    fun parsesOnlyCompleteValidEntriesAndZeroPadsMac() {
        val entries = ArpParser.parse(sampleArpTable)
        assertEquals(3, entries.size)
        assertEquals("192.168.1.1", entries[0].ipAddress)
        assertEquals("AA:BB:CC:00:00:01", entries[0].macAddress)
        assertEquals("192.168.1.42", entries[1].ipAddress)
        assertEquals("D4:5D:64:12:34:56", entries[1].macAddress)
        assertEquals("10.0.0.5", entries[2].ipAddress)
        assertEquals("11:22:33:44:55:66", entries[2].macAddress)
    }

    @Test
    fun findsIpForMacIgnoringCaseSeparatorAndLeadingZeros() {
        assertEquals("192.168.1.1", ArpParser.findIpForMac(sampleArpTable, "AA-BB-CC-00-00-01"))
        assertEquals("192.168.1.42", ArpParser.findIpForMac(sampleArpTable, "D4-5D-64-12-34-56"))
        assertEquals("192.168.1.42", ArpParser.findIpForMac(sampleArpTable, "d4:5d:64:12:34:56"))
        assertEquals("10.0.0.5", ArpParser.findIpForMac(sampleArpTable, "11:22:33:44:55:66"))
    }

    @Test
    fun prefersWlanInterfaceWhenDuplicateMacExists() {
        val table = """
            IP address       HW type     Flags       HW address            Mask     Device
            10.0.0.99        0x1         0x2         d4:5d:64:12:34:56     *        rmnet0
            192.168.1.88     0x1         0x2         d4:5d:64:12:34:56     *        wlan0
        """.trimIndent()

        assertEquals("192.168.1.88", ArpParser.findIpForMac(table, "D4:5D:64:12:34:56"))
    }

    @Test
    fun returnsNullForMissingIncompleteOrInvalidMac() {
        assertNull(ArpParser.findIpForMac(sampleArpTable, "FF:FF:FF:FF:FF:FF"))
        assertNull(ArpParser.findIpForMac(sampleArpTable, "00:00:00:00:00:00"))
        assertNull(ArpParser.findIpForMac(sampleArpTable, "invalid"))
    }
}
