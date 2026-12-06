package com.wol.rouse.network

/**
 * Pure Kotlin IPv4 / subnet / broadcast address math utilities.
 */
object NetworkMath {
    const val DEFAULT_PREFIX_LENGTH = 24
    const val DEFAULT_BROADCAST_FALLBACK = "255.255.255.255"

    fun isValidIpv4(ip: String): Boolean = ipv4ToIntBigEndian(ip) != null

    fun ipv4ToIntBigEndian(ip: String): Int? {
        val trimmed = ip.trim()
        val parts = trimmed.split('.')
        if (parts.size != 4) return null
        var result = 0
        for (part in parts) {
            if (part.isEmpty() || part.length > 3 || !part.all { it.isDigit() }) return null
            if (part.length > 1 && part.startsWith('0')) return null
            val octet = part.toIntOrNull() ?: return null
            if (octet !in 0..255) return null
            result = (result shl 8) or octet
        }
        return result
    }

    fun intBigEndianToIpv4(value: Int): String {
        val b0 = (value ushr 24) and 0xFF
        val b1 = (value ushr 16) and 0xFF
        val b2 = (value ushr 8) and 0xFF
        val b3 = value and 0xFF
        return "$b0.$b1.$b2.$b3"
    }

    /**
     * Android's WifiManager.dhcpInfo stores IPv4 addresses in little-endian byte order.
     */
    fun littleEndianIntToBigEndian(littleEndianIp: Int): Int {
        return Integer.reverseBytes(littleEndianIp)
    }

    fun littleEndianIntToIpv4(littleEndianIp: Int): String {
        return intBigEndianToIpv4(littleEndianIntToBigEndian(littleEndianIp))
    }

    fun prefixLengthToMaskBigEndian(prefixLength: Int): Int? {
        if (prefixLength !in 0..32) return null
        return if (prefixLength == 0) 0 else (-1 shl (32 - prefixLength))
    }

    /**
     * Validates that a 32-bit big-endian netmask is a valid contiguous CIDR mask
     * and returns its prefix length (0..32), or null if non-contiguous.
     */
    fun maskBigEndianToPrefixLength(maskBigEndian: Int): Int? {
        val leadingOnes = Integer.numberOfLeadingZeros(maskBigEndian.inv())
        val expected = prefixLengthToMaskBigEndian(leadingOnes) ?: return null
        return if (expected == maskBigEndian) leadingOnes else null
    }

    fun calculateBroadcast(ipAddress: String, prefixLength: Int): String? {
        val ip = ipv4ToIntBigEndian(ipAddress) ?: return null
        val mask = prefixLengthToMaskBigEndian(prefixLength) ?: return null
        val broadcast = (ip and mask) or mask.inv()
        return intBigEndianToIpv4(broadcast)
    }

    fun calculateBroadcast(ipAddress: String, netmask: String): String? {
        val ip = ipv4ToIntBigEndian(ipAddress) ?: return null
        val mask = ipv4ToIntBigEndian(netmask) ?: return null
        if (maskBigEndianToPrefixLength(mask) == null) return null
        val broadcast = (ip and mask) or mask.inv()
        return intBigEndianToIpv4(broadcast)
    }

    /**
     * Computes broadcast address from Android DhcpInfo's little-endian ipAddress and netmask.
     * Some Android 7.x devices report netmask == 0; falls back to /24 in that case.
     */
    fun calculateBroadcastFromDhcp(
        dhcpIpLittleEndian: Int,
        dhcpNetmaskLittleEndian: Int,
    ): String? {
        if (dhcpIpLittleEndian == 0) return null
        val ipBigEndian = littleEndianIntToBigEndian(dhcpIpLittleEndian)
        val maskBigEndian = if (dhcpNetmaskLittleEndian == 0) {
            prefixLengthToMaskBigEndian(DEFAULT_PREFIX_LENGTH)!!
        } else {
            val candidate = littleEndianIntToBigEndian(dhcpNetmaskLittleEndian)
            if (maskBigEndianToPrefixLength(candidate) != null) {
                candidate
            } else {
                prefixLengthToMaskBigEndian(DEFAULT_PREFIX_LENGTH)!!
            }
        }
        val broadcast = (ipBigEndian and maskBigEndian) or maskBigEndian.inv()
        return intBigEndianToIpv4(broadcast)
    }

    /**
     * Returns all scannable host IPv4 addresses in the subnet, excluding network, broadcast,
     * and self IP. For subnets larger than /24, scans the device's /24 slice (1..254)
     * so discovery completes rapidly on low-spec Android 7.x hardware.
     */
    fun subnetScanTargets(ipAddress: String, prefixLength: Int): List<String> {
        val ip = ipv4ToIntBigEndian(ipAddress) ?: return emptyList()
        if (prefixLength !in 1..30) return emptyList()
        val effectivePrefix = maxOf(prefixLength, DEFAULT_PREFIX_LENGTH)
        val mask = prefixLengthToMaskBigEndian(effectivePrefix) ?: return emptyList()
        val network = ip and mask
        val broadcast = network or mask.inv()
        val firstHost = (network.toLong() and 0xFFFFFFFFL) + 1L
        val lastHost = (broadcast.toLong() and 0xFFFFFFFFL) - 1L
        val selfLong = ip.toLong() and 0xFFFFFFFFL

        val targets = ArrayList<String>((lastHost - firstHost + 1L).toInt().coerceAtLeast(0))
        var current = firstHost
        while (current <= lastHost) {
            if (current != selfLong) {
                targets.add(intBigEndianToIpv4(current.toInt()))
            }
            current++
        }
        return targets
    }
}
