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
    val fixedIp: String = "",
    val broadcastOverride: String = "",
    val bootTimeoutSec: Int = DEFAULT_BOOT_TIMEOUT_SEC,
    val cachedIp: String? = null,
    val apiKey: String = "",
    // Kept only to migrate legacy stored JSON seamlessly on first read
    val token: String = "",
) {
    val effectiveApiKey: String
        get() = apiKey.ifBlank { token }

    companion object {
        const val DEFAULT_HOST_ID = "primary"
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
        decodeOrDefault(preferences[HOSTS_JSON_KEY])
    }

    val primaryHostFlow: Flow<Host> = hostsFlow.map { hosts ->
        hosts.firstOrNull() ?: Host()
    }

    suspend fun savePrimaryHost(updatedHost: Host) {
        val cleaned = updatedHost.copy(
            apiKey = updatedHost.effectiveApiKey,
            token = "",
        )
        dataStore.edit { preferences ->
            val current = decodeOrDefault(preferences[HOSTS_JSON_KEY]).toMutableList()
            if (current.isEmpty()) {
                current.add(cleaned)
            } else {
                current[0] = cleaned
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
            json.decodeFromString<List<Host>>(raw)
                .map { host ->
                    if (host.apiKey.isBlank() && host.token.isNotBlank()) {
                        host.copy(apiKey = host.token, token = "")
                    } else {
                        host
                    }
                }
                .ifEmpty { listOf(Host()) }
        }.getOrElse { listOf(Host()) }
    }

    companion object {
        private val HOSTS_JSON_KEY = stringPreferencesKey("hosts_json")
    }
}
