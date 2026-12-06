package com.wol.rouse.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SettingsMigrationTest {
    @Test
    fun freshInstallReturnsEmptyListWithoutChanges() {
        val res = SettingsMigration.decodeAndMigrate(null)
        assertTrue(res.hosts.isEmpty())
        assertFalse(res.changed)

        val blank = SettingsMigration.decodeAndMigrate("   ")
        assertTrue(blank.hosts.isEmpty())
        assertFalse(blank.changed)
    }

    @Test
    fun legacyHostWithoutIdOrPrimaryIdGetsStableUuidAndKeepsFields() {
        val legacyJson = """
            [
              {
                "name": "主力機",
                "mac": "AA:BB:CC:00:00:01",
                "fixedIp": "192.168.1.105",
                "broadcastOverride": "192.168.1.255",
                "bootTimeoutSec": 90,
                "token": "legacy-secret-123"
              },
              {
                "id": "primary",
                "name": "工作站",
                "mac": "AA:BB:CC:00:00:02",
                "apiKey": "key-002"
              }
            ]
        """.trimIndent()

        var seq = 0
        val uuids = listOf(
            "11111111-1111-4111-8111-111111111111",
            "22222222-2222-4222-8222-222222222222",
        )
        val res = SettingsMigration.decodeAndMigrate(legacyJson) { uuids[seq++] }

        assertTrue(res.changed)
        assertEquals(2, res.hosts.size)

        assertEquals(uuids[0], res.hosts[0].id)
        assertEquals("主力機", res.hosts[0].name)
        assertEquals("AA:BB:CC:00:00:01", res.hosts[0].mac)
        assertEquals("192.168.1.105", res.hosts[0].fixedIp)
        assertEquals("legacy-secret-123", res.hosts[0].apiKey)
        assertEquals("", res.hosts[0].token)

        assertEquals(uuids[1], res.hosts[1].id)
        assertEquals("工作站", res.hosts[1].name)
        assertEquals("key-002", res.hosts[1].apiKey)

        // Second decode of encoded output should be a no-op
        val reEncoded = SettingsMigration.encode(res.hosts)
        val second = SettingsMigration.decodeAndMigrate(reEncoded)
        assertFalse(second.changed)
        assertEquals(res.hosts, second.hosts)
    }

    @Test
    fun duplicateUuidsAreDeduplicatedAndValidUuidsPreserved() {
        val dupId = "33333333-3333-4333-8333-333333333333"
        val raw = """
            [
              {"id": "$dupId", "name": "A", "mac": "AA:BB:CC:00:00:01", "apiKey": "k1"},
              {"id": "$dupId", "name": "B", "mac": "AA:BB:CC:00:00:02", "apiKey": "k2"}
            ]
        """.trimIndent()

        val generated = "44444444-4444-4444-8444-444444444444"
        val res = SettingsMigration.decodeAndMigrate(raw) { generated }

        assertTrue(res.changed)
        assertEquals(dupId, res.hosts[0].id)
        assertEquals(generated, res.hosts[1].id)
    }

    @Test
    fun dropsEmptyLegacyPlaceholderRecord() {
        val raw = """[{"id":"primary","name":"Windows 主機","mac":"","apiKey":""}]"""
        val res = SettingsMigration.decodeAndMigrate(raw)
        assertTrue(res.changed)
        assertTrue(res.hosts.isEmpty())
    }

    @Test
    fun upsertByMacUpdatesExistingHostKeyAndNameWithoutCreatingDuplicate() {
        val existingId = "11111111-1111-4111-8111-111111111111"
        val existing = listOf(
            Host(
                id = existingId,
                name = "主力機",
                mac = "02:00:00:00:00:01",
                fixedIp = "192.168.1.105",
                broadcastOverride = "192.168.1.255",
                bootTimeoutSec = 90,
                cachedIp = "192.168.1.105",
                apiKey = "old-key-1111",
            ),
        )

        // Scan QR with same MAC in lowercase/dash format and new API Key + hostname
        val scanned = Host(
            name = "DESKTOP-RENAMED",
            mac = "02-00-00-00-00-01",
            fixedIp = "192.168.1.105",
            broadcastOverride = "192.168.1.255",
            bootTimeoutSec = 90,
            apiKey = "new-key-2222",
        )

        val result = SettingsMigration.upsertByMac(existing, scanned)
        assertTrue(result is AddOrUpdateHostResult.UpdatedExisting)
        val updated = result as AddOrUpdateHostResult.UpdatedExisting
        assertEquals(1, updated.allHosts.size)
        assertEquals(existingId, updated.host.id)
        assertEquals("DESKTOP-RENAMED", updated.host.name)
        assertEquals("02:00:00:00:00:01", updated.host.mac)
        assertEquals("new-key-2222", updated.host.apiKey)
        assertEquals("192.168.1.105", updated.host.cachedIp)
    }

    @Test
    fun upsertByMacUpdatesCertSha256AndNeverSilentlyClearsExistingPin() {
        val oldFp = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
        val newFp = "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210"
        val existing = listOf(
            Host(
                id = "11111111-1111-4111-8111-111111111111",
                name = "主力機",
                mac = "02:00:00:00:00:01",
                apiKey = "old-key",
                certSha256 = oldFp,
            ),
        )

        // Rescan with v2 QR updates certSha256
        val v2Update = SettingsMigration.upsertByMac(
            existing,
            Host(
                name = "主力機",
                mac = "02:00:00:00:00:01",
                apiKey = "new-key",
                certSha256 = newFp.uppercase(),
            ),
        ) as AddOrUpdateHostResult.UpdatedExisting
        assertEquals(newFp, v2Update.host.certSha256)
        assertTrue(v2Update.host.hasPinnedCert)

        // Rescan with legacy v1 QR (blank certSha256) MUST NOT silently clear existing pin
        val legacyRescan = SettingsMigration.upsertByMac(
            v2Update.allHosts,
            Host(
                name = "主力機",
                mac = "02:00:00:00:00:01",
                apiKey = "newer-key",
                certSha256 = "",
            ),
        ) as AddOrUpdateHostResult.UpdatedExisting
        assertEquals(newFp, legacyRescan.host.certSha256)
        assertEquals("newer-key", legacyRescan.host.apiKey)
    }
}
