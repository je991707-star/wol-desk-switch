package com.wol.rouse.wol

/**
 * Pure Kotlin MAC address parser, validator, and normalizer.
 * Accepts 6 hex octets (1 or 2 hex digits each) separated uniformly by ':' or '-'.
 * Normalization outputs uppercase colon-separated 2-digit octets (e.g. "0A:0B:CC:DD:EE:FF").
 */
object MacAddress {
    private val COLON_REGEX = Regex("^([0-9A-Fa-f]{1,2}:){5}[0-9A-Fa-f]{1,2}$")
    private val HYPHEN_REGEX = Regex("^([0-9A-Fa-f]{1,2}-){5}[0-9A-Fa-f]{1,2}$")

    fun isValid(input: String): Boolean {
        val trimmed = input.trim()
        return COLON_REGEX.matches(trimmed) || HYPHEN_REGEX.matches(trimmed)
    }

    fun parseOrNull(input: String): ByteArray? {
        val trimmed = input.trim()
        if (!isValid(trimmed)) return null
        val separator = if (trimmed.contains(':')) ':' else '-'
        val parts = trimmed.split(separator)
        return ByteArray(6) { index ->
            parts[index].toInt(16).toByte()
        }
    }

    fun parseBytes(input: String): ByteArray {
        return parseOrNull(input)
            ?: throw IllegalArgumentException("Invalid MAC address format: $input")
    }

    /**
     * Normalizes a valid MAC address to uppercase colon-separated form with leading zeros
     * (e.g. "a-b-cc-d-ee-ff" -> "0A:0B:CC:0D:EE:FF").
     */
    fun normalizeOrNull(input: String): String? {
        val bytes = parseOrNull(input) ?: return null
        return bytes.joinToString(":") { byte ->
            "%02X".format(byte.toInt() and 0xFF)
        }
    }

    fun normalize(input: String): String {
        return normalizeOrNull(input)
            ?: throw IllegalArgumentException("Invalid MAC address format: $input")
    }
}
