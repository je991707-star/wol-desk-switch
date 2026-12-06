package com.wol.rouse.data

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import com.wol.rouse.network.CertFingerprint
import com.wol.rouse.wol.MacAddress
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import java.util.UUID

val Context.settingsDataStore: DataStore<Preferences> by preferencesDataStore(name = "wol_settings")

@Serializable
data class Host(
    val id: String = "",
    val name: String = "Windows 主機",
    val mac: String = "",
    val fixedIp: String = "",
    val broadcastOverride: String = "",
    val bootTimeoutSec: Int = DEFAULT_BOOT_TIMEOUT_SEC,
    val cachedIp: String? = null,
    val apiKey: String = "",
    val certSha256: String = "",
    // Kept only to migrate legacy stored JSON seamlessly on first read
    val token: String = "",
) {
    val effectiveApiKey: String
        get() = apiKey.ifBlank { token }

    val normalizedCertSha256: String
        get() = CertFingerprint.normalize(certSha256).orEmpty()

    val hasPinnedCert: Boolean
        get() = normalizedCertSha256.isNotEmpty()

    companion object {
        const val DEFAULT_BOOT_TIMEOUT_SEC = 90
        const val LEGACY_DEFAULT_HOST_ID = "primary"
    }
}

data class HostMigrationResult(
    val hosts: List<Host>,
    val changed: Boolean,
)

sealed interface AddOrUpdateHostResult {
    data class Added(val host: Host, val allHosts: List<Host>) : AddOrUpdateHostResult
    data class UpdatedExisting(val host: Host, val allHosts: List<Host>) : AddOrUpdateHostResult
}

object SettingsMigration {
    private val json = Json {
        ignoreUnknownKeys = true
        encodeDefaults = true
    }

    private val uuidRegex = Regex(
        "^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$",
    )

    fun isValidUuid(value: String): Boolean = uuidRegex.matches(value.trim())

    /**
     * Parses persisted JSON and ensures every host has a unique stable UUID and migrated apiKey.
     * Returns empty list for fresh installs (null/blank raw JSON).
     */
    fun decodeAndMigrate(
        raw: String?,
        uuidFactory: () -> String = { UUID.randomUUID().toString() },
    ): HostMigrationResult {
        if (raw.isNullOrBlank()) {
            return HostMigrationResult(emptyList(), changed = false)
        }
        val decoded = runCatching { json.decodeFromString<List<Host>>(raw) }.getOrElse {
            return HostMigrationResult(emptyList(), changed = false)
        }

        val seenIds = mutableSetOf<String>()
        var changed = false
        val migrated = decoded.mapNotNull { host ->
            // Drop completely empty legacy placeholder record with no MAC and no API Key
            if (host.mac.isBlank() && host.effectiveApiKey.isBlank() && host.id == Host.LEGACY_DEFAULT_HOST_ID) {
                changed = true
                return@mapNotNull null
            }

            var next = host
            val trimmedId = host.id.trim()
            val needsNewId = trimmedId.isEmpty() || !isValidUuid(trimmedId) || !seenIds.add(trimmedId)
            if (needsNewId) {
                var candidate = uuidFactory()
                while (!seenIds.add(candidate)) {
                    candidate = uuidFactory()
                }
                next = next.copy(id = candidate)
                changed = true
            }

            if (next.apiKey.isBlank() && next.token.isNotBlank()) {
                next = next.copy(apiKey = next.token.trim(), token = "")
                changed = true
            } else if (next.token.isNotEmpty()) {
                next = next.copy(token = "")
                changed = true
            }

            next
        }

        return HostMigrationResult(hosts = migrated, changed = changed)
    }

    fun encode(hosts: List<Host>): String = json.encodeToString(hosts)

    /**
     * Pure helper: adds newHost or updates an existing host whose normalized MAC matches,
     * preserving existing host UUID and cachedIp while updating name and apiKey.
     */
    fun upsertByMac(
        current: List<Host>,
        newHost: Host,
        uuidFactory: () -> String = { UUID.randomUUID().toString() },
    ): AddOrUpdateHostResult {
        val normalizedMac = MacAddress.normalize(newHost.mac)
        val mutable = current.toMutableList()
        val existingIdx = mutable.indexOfFirst {
            MacAddress.normalizeOrNull(it.mac) == normalizedMac
        }
        return if (existingIdx >= 0) {
            val existing = mutable[existingIdx]
            val incomingCert = CertFingerprint.normalize(newHost.certSha256).orEmpty()
            val updated = existing.copy(
                name = newHost.name.trim().ifEmpty { existing.name },
                mac = normalizedMac,
                fixedIp = newHost.fixedIp.trim(),
                broadcastOverride = newHost.broadcastOverride.trim(),
                bootTimeoutSec = newHost.bootTimeoutSec.coerceIn(10, 600),
                apiKey = newHost.effectiveApiKey.trim().ifEmpty { existing.effectiveApiKey },
                // Once a host has a pinned cert, never silently clear it via a legacy QR;
                // only replace when a valid new cert_sha256 is provided.
                certSha256 = incomingCert.ifEmpty { existing.normalizedCertSha256 },
                token = "",
            )
            mutable[existingIdx] = updated
            AddOrUpdateHostResult.UpdatedExisting(updated, mutable.toList())
        } else {
            val existingIds = mutable.map { it.id }.toSet()
            var nextId = newHost.id.trim().takeIf { isValidUuid(it) && it !in existingIds }
                ?: uuidFactory()
            while (nextId in existingIds) {
                nextId = uuidFactory()
            }
            val added = newHost.copy(
                id = nextId,
                name = newHost.name.trim().ifEmpty { "Windows 主機" },
                mac = normalizedMac,
                fixedIp = newHost.fixedIp.trim(),
                broadcastOverride = newHost.broadcastOverride.trim(),
                bootTimeoutSec = newHost.bootTimeoutSec.coerceIn(10, 600),
                apiKey = newHost.effectiveApiKey.trim(),
                certSha256 = CertFingerprint.normalize(newHost.certSha256).orEmpty(),
                token = "",
                cachedIp = null,
            )
            mutable.add(added)
            AddOrUpdateHostResult.Added(added, mutable.toList())
        }
    }
}

class SettingsRepository(
    private val dataStore: DataStore<Preferences>,
    private val uuidFactory: () -> String = { UUID.randomUUID().toString() },
) {
    val hostsFlow: Flow<List<Host>> = dataStore.data.map { preferences ->
        SettingsMigration.decodeAndMigrate(preferences[HOSTS_JSON_KEY], uuidFactory).hosts
    }

    /**
     * Migrates legacy stored hosts (missing/non-UUID ids or legacy token field) and persists back once.
     */
    suspend fun ensureMigrated(): List<Host> {
        var resultHosts: List<Host> = emptyList()
        dataStore.edit { preferences ->
            val raw = preferences[HOSTS_JSON_KEY]
            val migration = SettingsMigration.decodeAndMigrate(raw, uuidFactory)
            resultHosts = migration.hosts
            if (migration.changed) {
                preferences[HOSTS_JSON_KEY] = SettingsMigration.encode(migration.hosts)
            }
        }
        return resultHosts
    }

    /**
     * Adds a new host or updates an existing host if a host with the same normalized MAC already exists.
     */
    suspend fun addOrUpdateByMac(newHost: Host): AddOrUpdateHostResult {
        var result: AddOrUpdateHostResult? = null
        dataStore.edit { preferences ->
            val current = SettingsMigration.decodeAndMigrate(preferences[HOSTS_JSON_KEY], uuidFactory).hosts
            val upserted = SettingsMigration.upsertByMac(current, newHost, uuidFactory)
            val allHosts = when (upserted) {
                is AddOrUpdateHostResult.Added -> upserted.allHosts
                is AddOrUpdateHostResult.UpdatedExisting -> upserted.allHosts
            }
            preferences[HOSTS_JSON_KEY] = SettingsMigration.encode(allHosts)
            result = upserted
        }
        return requireNotNull(result)
    }

    suspend fun updateHost(updatedHost: Host): Host? {
        val normalizedMac = MacAddress.normalize(updatedHost.mac)
        var saved: Host? = null
        dataStore.edit { preferences ->
            val current = SettingsMigration.decodeAndMigrate(preferences[HOSTS_JSON_KEY], uuidFactory)
                .hosts.toMutableList()
            val idx = current.indexOfFirst { it.id == updatedHost.id }
            if (idx >= 0) {
                val existing = current[idx]
                val macChanged = MacAddress.normalizeOrNull(existing.mac) != normalizedMac
                val incomingCert = CertFingerprint.normalize(updatedHost.certSha256).orEmpty()
                val cleaned = existing.copy(
                    name = updatedHost.name.trim().ifEmpty { existing.name },
                    mac = normalizedMac,
                    fixedIp = updatedHost.fixedIp.trim(),
                    broadcastOverride = updatedHost.broadcastOverride.trim(),
                    bootTimeoutSec = updatedHost.bootTimeoutSec.coerceIn(10, 600),
                    apiKey = updatedHost.effectiveApiKey.trim(),
                    certSha256 = incomingCert.ifEmpty { existing.normalizedCertSha256 },
                    token = "",
                    cachedIp = if (macChanged) null else existing.cachedIp,
                )
                current[idx] = cleaned
                preferences[HOSTS_JSON_KEY] = SettingsMigration.encode(current)
                saved = cleaned
            }
        }
        return saved
    }

    suspend fun deleteHost(hostId: String): List<Host> {
        var remaining: List<Host> = emptyList()
        dataStore.edit { preferences ->
            val current = SettingsMigration.decodeAndMigrate(preferences[HOSTS_JSON_KEY], uuidFactory)
                .hosts.filterNot { it.id == hostId }
            preferences[HOSTS_JSON_KEY] = SettingsMigration.encode(current)
            remaining = current
        }
        return remaining
    }

    suspend fun updateCachedIp(hostId: String, ip: String?) {
        dataStore.edit { preferences ->
            val current = SettingsMigration.decodeAndMigrate(preferences[HOSTS_JSON_KEY], uuidFactory)
                .hosts.toMutableList()
            val index = current.indexOfFirst { it.id == hostId }
            if (index >= 0 && current[index].cachedIp != ip) {
                current[index] = current[index].copy(cachedIp = ip)
                preferences[HOSTS_JSON_KEY] = SettingsMigration.encode(current)
            }
        }
    }

    companion object {
        private val HOSTS_JSON_KEY = stringPreferencesKey("hosts_json")
    }
}
