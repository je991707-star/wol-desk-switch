package com.wol.rouse.network

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class NetworkMathTest {
    @Test
    fun validatesIpv4Addresses() {
        assertTrue(NetworkMath.isValidIpv4("192.168.1.1"))
        assertTrue(NetworkMath.isValidIpv4("0.0.0.0"))
        assertTrue(NetworkMath.isValidIpv4("255.255.255.255"))

        assertFalse(NetworkMath.isValidIpv4(""))
        assertFalse(NetworkMath.isValidIpv4("192.168.1"))
        assertFalse(NetworkMath.isValidIpv4("192.168.1.256"))
        assertFalse(NetworkMath.isValidIpv4("192.168.01.1"))
        assertFalse(NetworkMath.isValidIpv4("192.168.1.-1"))
        assertFalse(NetworkMath.isValidIpv4("abc.def.ghi.jkl"))
    }

    @Test
    fun calculatesBroadcastFromPrefixAndNetmask() {
        assertEquals("192.168.1.255", NetworkMath.calculateBroadcast("192.168.1.42", 24))
        assertEquals("192.168.1.255", NetworkMath.calculateBroadcast("192.168.1.42", "255.255.255.0"))
        assertEquals("10.0.3.255", NetworkMath.calculateBroadcast("10.0.1.100", 22))
        assertEquals("192.168.1.127", NetworkMath.calculateBroadcast("192.168.1.5", 25))
        assertEquals("192.168.1.255", NetworkMath.calculateBroadcast("192.168.1.130", 25))
        assertNull(NetworkMath.calculateBroadcast("192.168.1.5", "255.0.255.0"))
        assertNull(NetworkMath.calculateBroadcast("999.1.1.1", 24))
    }

    @Test
    fun calculatesBroadcastFromLittleEndianAndroidDhcpInfo() {
        // 192.168.1.50 in little-endian: 50<<24 | 1<<16 | 168<<8 | 192
        val ipLe = (50 shl 24) or (1 shl 16) or (168 shl 8) or 192
        // 255.255.255.0 in little-endian: 0<<24 | 255<<16 | 255<<8 | 255
        val mask24Le = (0 shl 24) or (255 shl 16) or (255 shl 8) or 255
        // 255.255.252.0 (/22) in little-endian: 0<<24 | 252<<16 | 255<<8 | 255
        val mask22Le = (0 shl 24) or (252 shl 16) or (255 shl 8) or 255

        assertEquals("192.168.1.50", NetworkMath.littleEndianIntToIpv4(ipLe))
        assertEquals("192.168.1.255", NetworkMath.calculateBroadcastFromDhcp(ipLe, mask24Le))
        assertEquals("192.168.3.255", NetworkMath.calculateBroadcastFromDhcp(ipLe, mask22Le))
        // Android 7.x quirk: netmask == 0 falls back to /24
        assertEquals("192.168.1.255", NetworkMath.calculateBroadcastFromDhcp(ipLe, 0))
        // No Wi-Fi IP
        assertNull(NetworkMath.calculateBroadcastFromDhcp(0, mask24Le))
    }

    @Test
    fun enumeratesSubnetScanTargetsExcludingSelfNetworkAndBroadcast() {
        val targets24 = NetworkMath.subnetScanTargets("192.168.1.50", 24)
        assertEquals(253, targets24.size)
        assertTrue(targets24.contains("192.168.1.1"))
        assertTrue(targets24.contains("192.168.1.254"))
        assertFalse(targets24.contains("192.168.1.0"))
        assertFalse(targets24.contains("192.168.1.50"))
        assertFalse(targets24.contains("192.168.1.255"))

        val targets30 = NetworkMath.subnetScanTargets("192.168.1.1", 30)
        assertEquals(listOf("192.168.1.2"), targets30)

        // Larger than /24 is clamped to the device's /24 slice
        val targets16 = NetworkMath.subnetScanTargets("10.0.5.20", 16)
        assertEquals(253, targets16.size)
        assertTrue(targets16.contains("10.0.5.1"))
        assertTrue(targets16.contains("10.0.5.254"))
        assertFalse(targets16.contains("10.0.5.20"))
    }
}
