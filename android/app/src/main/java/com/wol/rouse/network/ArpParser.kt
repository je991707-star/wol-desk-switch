package com.wol.rouse.network

import com.wol.rouse.wol.MacAddress

data class ArpEntry(
    val ipAddress: String,
    val hwType: String,
    val flags: String,
    val macAddress: String,
    val device: String,
)

/**
 * Pure Kotlin parser for Linux / Android `/proc/net/arp`.
 * NOTE: ARP entries are ONLY used to resolve MAC -> IP, never to determine host online status.
 */
object ArpParser {
    private const val ZERO_MAC = "00:00:00:00:00:00"
    private const val ATF_COM = 0x2 // Complete entry flag in Linux ARP table
    private val WHITESPACE = Regex("\\s+")

    fun parse(content: String): List<ArpEntry> {
        val entries = mutableListOf<ArpEntry>()
        for (rawLine in content.lineSequence()) {
            val line = rawLine.trim()
            if (line.isEmpty() || line.startsWith("IP", ignoreCase = true)) continue
            val columns = line.split(WHITESPACE)
            if (columns.size < 6) continue

            val ip = columns[0]
            val hwType = columns[1]
            val flags = columns[2]
            val rawMac = columns[3]
            val device = columns[5]

            if (!NetworkMath.isValidIpv4(ip)) continue
            if (!isCompleteFlag(flags)) continue
            val normalizedMac = MacAddress.normalizeOrNull(rawMac) ?: continue
            if (normalizedMac == ZERO_MAC) continue

            entries.add(
                ArpEntry(
                    ipAddress = ip,
                    hwType = hwType,
                    flags = flags,
                    macAddress = normalizedMac,
                    device = device,
                )
            )
        }
        return entries
    }

    /**
     * Finds the IPv4 address matching [targetMac] in `/proc/net/arp` content.
     * Prefers Wi-Fi interfaces (wlan*) if multiple entries exist for the same MAC.
     */
    fun findIpForMac(content: String, targetMac: String): String? {
        val normalizedTarget = MacAddress.normalizeOrNull(targetMac) ?: return null
        val matches = parse(content).filter { it.macAddress == normalizedTarget }
        if (matches.isEmpty()) return null
        return matches.firstOrNull { it.device.startsWith("wlan", ignoreCase = true) }?.ipAddress
            ?: matches.first().ipAddress
    }

    private fun isCompleteFlag(flags: String): Boolean {
        val value = flags.removePrefix("0x").removePrefix("0X").toIntOrNull(16) ?: return false
        return (value and ATF_COM) != 0
    }
}
