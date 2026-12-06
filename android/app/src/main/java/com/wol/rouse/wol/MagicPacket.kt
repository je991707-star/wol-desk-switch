package com.wol.rouse.wol

import android.net.wifi.WifiManager
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress

object MagicPacket {
    const val HEADER_LENGTH = 6
    const val MAC_REPETITIONS = 16
    const val PAYLOAD_LENGTH = HEADER_LENGTH + 6 * MAC_REPETITIONS // 102 bytes
    val DEFAULT_PORTS = listOf(9, 7)
    const val DEFAULT_REPEAT_PER_PORT = 3
    const val DEFAULT_INTERVAL_MS = 100L

    /**
     * Builds the 102-byte Wake-on-LAN Magic Packet payload:
     * 6 bytes of 0xFF followed by the 6-byte MAC address repeated 16 times.
     */
    fun buildPayload(mac: String): ByteArray = buildPayload(MacAddress.parseBytes(mac))

    fun buildPayload(macBytes: ByteArray): ByteArray {
        require(macBytes.size == 6) { "MAC address must be exactly 6 bytes, got ${macBytes.size}" }
        val payload = ByteArray(PAYLOAD_LENGTH)
        for (i in 0 until HEADER_LENGTH) {
            payload[i] = 0xFF.toByte()
        }
        for (rep in 0 until MAC_REPETITIONS) {
            val offset = HEADER_LENGTH + rep * 6
            macBytes.copyInto(payload, destinationOffset = offset)
        }
        return payload
    }

    /**
     * Sends Magic Packet via UDP broadcast to ports 9 and 7, 3 times each with 100ms intervals.
     * Acquires and safely releases WifiManager.MulticastLock around the broadcast.
     */
    suspend fun send(
        mac: String,
        broadcastAddress: String,
        wifiManager: WifiManager?,
        ports: List<Int> = DEFAULT_PORTS,
        repeatPerPort: Int = DEFAULT_REPEAT_PER_PORT,
        intervalMs: Long = DEFAULT_INTERVAL_MS,
    ) = withContext(Dispatchers.IO) {
        val payload = buildPayload(mac)
        val targetAddress = InetAddress.getByName(broadcastAddress)
        val multicastLock = wifiManager?.createMulticastLock("wol_magic_packet")?.apply {
            setReferenceCounted(false)
        }
        try {
            multicastLock?.acquire()
            DatagramSocket().use { socket ->
                socket.broadcast = true
                for (port in ports) {
                    val packet = DatagramPacket(payload, payload.size, targetAddress, port)
                    repeat(repeatPerPort) { attempt ->
                        socket.send(packet)
                        val isLastOverall = port == ports.last() && attempt == repeatPerPort - 1
                        if (!isLastOverall && intervalMs > 0L) {
                            delay(intervalMs)
                        }
                    }
                }
            }
        } finally {
            if (multicastLock != null && multicastLock.isHeld) {
                multicastLock.release()
            }
        }
    }
}
