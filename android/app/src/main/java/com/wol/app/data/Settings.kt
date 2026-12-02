package com.wol.app.data

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json

val Context.settingsDataStore: DataStore<Preferences> by preferencesDataStore(name = "wol_settings")

@Serializable
data class Host(
    val id: String = DEFAULT_HOST_ID,
    val name: String = "Windows 主機",
    val mac: String = "",
    val broadcastOverride: String = "",
    val probePorts: List<Int> = DEFAULT_PROBE_PORTS,
    val bootTimeoutSec: Int = DEFAULT_BOOT_TIMEOUT_SEC,
    val cachedIp: String? = null,
    val token: String = "",
) {
    companion object {
        const val DEFAULT_HOST_ID = "primary"
        val DEFAULT_PROBE_PORTS = listOf(3389, 445)
        const val DEFAULT_BOOT_TIMEOUT_SEC = 120
    }
}

class SettingsRepository(
    private val dataStore: DataStore<Preferences>,
) {
    private val json = Json {
        ignoreUnknownKeys = true
        encodeDefaults = true
    }

    val hostsFlow: Flow<List<Host>> = dataStore.data.map { preferences ->
        val raw = preferences[HOSTS_JSON_KEY]
        if (raw.isNullOrBlank()) {
            listOf(Host())
        } else {
            runCatching {
                json.decodeFromString<List<Host>>(raw).ifEmpty { listOf(Host()) }
            }.getOrElse { listOf(Host()) }
        }
    }

    val primaryHostFlow: Flow<Host> = hostsFlow.map { hosts ->
        hosts.firstOrNull() ?: Host()
    }

    suspend fun savePrimaryHost(updatedHost: Host) {
        dataStore.edit { preferences ->
            val current = decodeOrDefault(preferences[HOSTS_JSON_KEY]).toMutableList()
            if (current.isEmpty()) {
                current.add(updatedHost)
            } else {
                current[0] = updatedHost
            }
            preferences[HOSTS_JSON_KEY] = json.encodeToString(current)
        }
    }

    suspend fun updateCachedIp(hostId: String, ip: String?) {
        dataStore.edit { preferences ->
            val current = decodeOrDefault(preferences[HOSTS_JSON_KEY]).toMutableList()
            val index = current.indexOfFirst { it.id == hostId }
            if (index >= 0 && current[index].cachedIp != ip) {
                current[index] = current[index].copy(cachedIp = ip)
                preferences[HOSTS_JSON_KEY] = json.encodeToString(current)
            }
        }
    }

    private fun decodeOrDefault(raw: String?): List<Host> {
        if (raw.isNullOrBlank()) return listOf(Host())
        return runCatching {
            json.decodeFromString<List<Host>>(raw).ifEmpty { listOf(Host()) }
        }.getOrElse { listOf(Host()) }
    }

    companion object {
        private val HOSTS_JSON_KEY = stringPreferencesKey("hosts_json")
    }
}
