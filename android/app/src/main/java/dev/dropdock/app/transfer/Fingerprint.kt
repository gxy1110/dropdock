package dev.dropdock.app.transfer

import java.io.FileInputStream
import java.io.IOException
import java.nio.ByteBuffer
import java.nio.channels.FileChannel
import java.security.MessageDigest

/**
 * DropDock Protocol v1 fast sampled fingerprint (<50ms even for 50GB videos).
 * Byte-for-byte compatible with Go server, Web client, and Tauri Rust client.
 */
object Fingerprint {
    const val SAMPLE_SIZE: Long = 65536L

    fun sha256Hex(bytes: ByteArray): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(bytes)
        return digest.joinToString("") { "%02x".format(it) }
    }

    fun computeFromChannel(channel: FileChannel, fileSize: Long, mtimeMs: Long): String {
        val md = MessageDigest.getInstance("SHA-256")
        md.update("$fileSize:$mtimeMs:".toByteArray(Charsets.UTF_8))

        if (fileSize <= SAMPLE_SIZE * 3) {
            if (fileSize > 0) {
                val buf = readExactAt(channel, 0L, fileSize.toInt())
                md.update(buf)
            }
        } else {
            val sampleLen = SAMPLE_SIZE.toInt()
            val midOffset = (fileSize - SAMPLE_SIZE) / 2L
            val tailOffset = fileSize - SAMPLE_SIZE
            md.update(readExactAt(channel, 0L, sampleLen))
            md.update(readExactAt(channel, midOffset, sampleLen))
            md.update(readExactAt(channel, tailOffset, sampleLen))
        }
        return md.digest().joinToString("") { "%02x".format(it) }
    }

    fun readExactAt(channel: FileChannel, offset: Long, length: Int): ByteArray {
        val out = ByteArray(length)
        val bb = ByteBuffer.wrap(out)
        var pos = offset
        while (bb.hasRemaining()) {
            val read = channel.read(bb, pos)
            if (read < 0) throw IOException("Unexpected EOF at offset=$pos expected=$length")
            pos += read
        }
        return out
    }

    fun computeFromFileStream(stream: FileInputStream, fileSize: Long, mtimeMs: Long): String =
        computeFromChannel(stream.channel, fileSize, mtimeMs)
}
