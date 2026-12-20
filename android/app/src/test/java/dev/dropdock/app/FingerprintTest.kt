package dev.dropdock.app

import dev.dropdock.app.model.ServerNode
import dev.dropdock.app.model.decodeNodesJson
import dev.dropdock.app.model.encodeNodesJson
import dev.dropdock.app.transfer.Fingerprint
import java.io.File
import java.io.FileInputStream
import java.security.MessageDigest
import org.junit.Assert.assertEquals
import org.junit.Test

class FingerprintTest {

    private fun sha256(vararg parts: ByteArray): String {
        val md = MessageDigest.getInstance("SHA-256")
        parts.forEach { md.update(it) }
        return md.digest().joinToString("") { "%02x".format(it) }
    }

    @Test
    fun smallFileFingerprintMatchesProtocolV1() {
        val tmp = File.createTempFile("dd_small_", ".bin")
        try {
            val payload = "hello dropdock protocol v1".toByteArray(Charsets.UTF_8)
            tmp.writeBytes(payload)
            val mtime = 1700000000000L
            val actual = FileInputStream(tmp).use { Fingerprint.computeFromFileStream(it, payload.size.toLong(), mtime) }
            val expected = sha256("${payload.size}:$mtime:".toByteArray(Charsets.UTF_8), payload)
            assertEquals(expected, actual)
        } finally {
            tmp.delete()
        }
    }

    @Test
    fun largeFileFingerprintMatchesProtocolV1() {
        val tmp = File.createTempFile("dd_large_", ".bin")
        try {
            val payload = ByteArray(300_000) { i -> (i % 251).toByte() }
            tmp.writeBytes(payload)
            val mtime = 1700000000000L
            val actual = FileInputStream(tmp).use { Fingerprint.computeFromFileStream(it, payload.size.toLong(), mtime) }
            val s = Fingerprint.SAMPLE_SIZE.toInt()
            val mid = (payload.size - s) / 2
            val tail = payload.size - s
            val expected = sha256(
                "${payload.size}:$mtime:".toByteArray(Charsets.UTF_8),
                payload.copyOfRange(0, s),
                payload.copyOfRange(mid, mid + s),
                payload.copyOfRange(tail, payload.size),
            )
            assertEquals(expected, actual)
        } finally {
            tmp.delete()
        }
    }

    @Test
    fun serverNodeJsonRoundTrip() {
        val list = listOf(
            ServerNode(
                id = "node_1",
                name = "iStoreOS",
                lanUrl = "http://192.168.31.62:9080",
                wanUrl = "https://nas.example.com",
                serverId = "uuid-123",
                token = "jwt-tok",
                preferLan = true,
                activeChannel = "lan",
                activeUrl = "http://192.168.31.62:9080",
            ),
        )
        val decoded = decodeNodesJson(encodeNodesJson(list))
        assertEquals(list, decoded)
    }
}
