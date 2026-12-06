package com.wol.rouse.network

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test

class AgentMetricsPayloadTest {
    @Test
    fun parsesFullMetricsPayload() {
        val raw = """
            {
              "ts": "2026-12-03T08:00:00Z",
              "cpu": { "usage": 23.5, "name": "AMD Ryzen 5 3600" },
              "mem": { "usedMB": 14200, "totalMB": 32768 },
              "gpu": {
                "name": "NVIDIA GeForce RTX 3060 Ti",
                "usage": 8.0,
                "vramUsedMB": 1800,
                "vramTotalMB": 8192,
                "tempC": 41.0
              },
              "disks": [
                { "name": "C:", "usedGB": 410.2, "totalGB": 931.5 },
                { "name": "D:", "usedGB": 100.0, "totalGB": 1000.0 }
              ],
              "net": { "rxKBps": 120.5, "txKBps": 8.1 },
              "uptimeSec": 3600
            }
        """.trimIndent()

        val payload = AgentMetricsParser.parse(raw)
        val cpu = requireNotNull(payload.cpu)
        val mem = requireNotNull(payload.mem)
        val gpu = requireNotNull(payload.gpu)
        val disks = requireNotNull(payload.disks)
        val net = requireNotNull(payload.net)

        assertEquals("2026-12-03T08:00:00Z", payload.ts)
        assertEquals(23.5, requireNotNull(cpu.usage), 0.01)
        assertEquals("AMD Ryzen 5 3600", cpu.name)
        assertEquals(14200L, mem.usedMB)
        assertEquals(32768L, mem.totalMB)
        assertEquals("NVIDIA GeForce RTX 3060 Ti", gpu.name)
        assertEquals(8.0, requireNotNull(gpu.usage), 0.01)
        assertEquals(1800L, gpu.vramUsedMB)
        assertEquals(8192L, gpu.vramTotalMB)
        assertEquals(41.0, requireNotNull(gpu.tempC), 0.01)
        assertEquals(2, disks.size)
        assertEquals("C:", disks[0].name)
        assertEquals(120.5, requireNotNull(net.rxKBps), 0.01)
        assertEquals(8.1, requireNotNull(net.txKBps), 0.01)
        assertEquals(3600L, payload.uptimeSec)
    }

    @Test
    fun parsesPartialNullFieldsGracefully() {
        val raw = """
            {
              "ts": "2026-12-03T08:00:00Z",
              "cpu": { "usage": 15.0, "name": null },
              "mem": null,
              "gpu": {
                "name": "Intel UHD Graphics",
                "usage": null,
                "vramUsedMB": null,
                "vramTotalMB": null,
                "tempC": null
              },
              "disks": null,
              "net": null,
              "uptimeSec": null
            }
        """.trimIndent()

        val payload = AgentMetricsParser.parse(raw)
        val cpu = requireNotNull(payload.cpu)
        val gpu = requireNotNull(payload.gpu)

        assertEquals(15.0, requireNotNull(cpu.usage), 0.01)
        assertNull(cpu.name)
        assertNull(payload.mem)
        assertNotNull(payload.gpu)
        assertEquals("Intel UHD Graphics", gpu.name)
        assertNull(gpu.usage)
        assertNull(gpu.vramUsedMB)
        assertNull(gpu.vramTotalMB)
        assertNull(gpu.tempC)
        assertNull(payload.disks)
        assertNull(payload.net)
        assertNull(payload.uptimeSec)
    }

    @Test
    fun ignoresUnknownExtraFields() {
        val raw = """
            {
              "ts": "2026-12-03T08:00:00Z",
              "futureField": { "nested": true },
              "cpu": { "usage": 50.0, "name": "Test CPU", "tempC": 65.0 },
              "gpu": { "name": "Test GPU", "fanRpm": 1800, "tempC": null },
              "uptimeSec": 7200
            }
        """.trimIndent()

        val payload = AgentMetricsParser.parse(raw)
        val cpu = requireNotNull(payload.cpu)
        val gpu = requireNotNull(payload.gpu)

        assertEquals(50.0, requireNotNull(cpu.usage), 0.01)
        assertEquals("Test CPU", cpu.name)
        assertEquals("Test GPU", gpu.name)
        assertNull(gpu.tempC)
        assertEquals(7200L, payload.uptimeSec)
    }
}
