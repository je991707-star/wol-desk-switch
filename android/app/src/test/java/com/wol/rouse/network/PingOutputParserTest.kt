package com.wol.rouse.network

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class PingOutputParserTest {
    @Test
    fun parsesStandardAndroidPingRtt() {
        val sample = """
            PING 192.168.1.105 (192.168.1.105) 56(84) bytes of data.
            64 bytes from 192.168.1.105: icmp_seq=1 ttl=128 time=2.41 ms
            --- 192.168.1.105 ping statistics ---
            1 packets transmitted, 1 received, 0% packet loss, time 0ms
        """.trimIndent()
        assertEquals(2, PingOutputParser.parseRttMs(sample))
    }

    @Test
    fun parsesSubMillisecondAndUnreachableOutput() {
        assertEquals(0, PingOutputParser.parseRttMs("64 bytes from 192.168.1.1: icmp_seq=1 ttl=64 time=0.35 ms"))
        assertEquals(1, PingOutputParser.parseRttMs("Reply from 192.168.1.1: bytes=32 time<1ms TTL=128"))
        assertNull(PingOutputParser.parseRttMs("1 packets transmitted, 0 received, 100% packet loss"))
    }
}
