package dev.dropdock.app.model

import dev.daji.designkit.core.theme.DkColorMode
import dev.daji.designkit.core.theme.DkThemeConfig
import dev.daji.designkit.core.theme.DkUiMode
import org.json.JSONArray
import org.json.JSONObject

data class ServerNode(
    val id: String,
    val name: String,
    val lanUrl: String = "",
    val wanUrl: String = "",
    val serverId: String = "",
    val token: String = "",
    val preferLan: Boolean = true,
    val activeChannel: String = "", // "lan" | "wan" | "offline" | ""
    val activeUrl: String = "",
) {
    fun toJson(): JSONObject = JSONObject().apply {
        put("id", id)
        put("name", name)
        put("lan_url", lanUrl)
        put("wan_url", wanUrl)
        put("server_id", serverId)
        put("token", token)
        put("prefer_lan", preferLan)
        put("active_channel", activeChannel)
        put("active_url", activeUrl)
    }

    companion object {
        fun fromJson(o: JSONObject): ServerNode = ServerNode(
            id = o.optString("id"),
            name = o.optString("name"),
            lanUrl = o.optString("lan_url"),
            wanUrl = o.optString("wan_url"),
            serverId = o.optString("server_id"),
            token = o.optString("token"),
            preferLan = o.optBoolean("prefer_lan", true),
            activeChannel = o.optString("active_channel"),
            activeUrl = o.optString("active_url"),
        )
    }
}

data class PingInfo(
    val serverId: String,
    val serverName: String,
    val version: String,
    val protocol: Int,
    val defaultWanChunkMb: Int,
    val defaultLanChunkMb: Int,
    val sessionTtlHours: Int,
    val invalidateOnRestart: Boolean,
)

data class ProbeResult(
    val nodeId: String,
    val channel: String, // "lan" | "wan" | "offline"
    val activeUrl: String,
    val lanOk: Boolean,
    val wanOk: Boolean,
    val ping: PingInfo? = null,
    val error: String? = null,
)

data class StorageRoot(
    val id: String,
    val name: String,
    val totalBytes: Long,
    val freeBytes: Long,
)

data class FileEntry(
    val name: String,
    val path: String,
    val isDir: Boolean,
    val size: Long,
    val mtime: Long,
)

data class TrashItem(
    val id: String,
    val rootId: String,
    val originalPath: String,
    val name: String,
    val isDir: Boolean,
    val size: Long,
    val deletedAt: Long,
    val expiresAt: Long,
)

data class ShareLinkItem(
    val id: String,
    val code: String,
    val type: String, // "collect" | "share"
    val rootId: String,
    val relPath: String,
    val hasPassword: Boolean,
    val allowList: Boolean,
    val maxFileSize: Long,
    val maxTotalSize: Long,
    val usedTotalSize: Long,
    val maxDownloads: Int,
    val downloadCount: Int,
    val expiresAt: Long,
    val createdAt: Long,
    val isDir: Boolean,
)

enum class ConflictPolicy(val apiValue: String, val label: String) {
    RENAME("rename", "自动重命名"),
    OVERWRITE("overwrite", "覆盖目标"),
    SKIP("skip", "跳过同名");

    companion object {
        fun fromApi(v: String): ConflictPolicy =
            entries.firstOrNull { it.apiValue.equals(v, ignoreCase = true) } ?: RENAME
    }
}

enum class TransferStatus {
    QUEUED,
    HASHING,
    UPLOADING,
    PAUSED,
    WAITING_WIFI,
    WAITING_NETWORK,
    FINALIZING,
    COMPLETED,
    ERROR,
}

data class TransferTask(
    val localId: String,
    val nodeId: String,
    val rootId: String,
    val targetDir: String,
    val uriString: String,
    val filename: String,
    val fileSize: Long,
    val mtimeMs: Long,
    val conflictPolicy: ConflictPolicy,
    val uploadId: String? = null,
    val chunkSize: Long = 8L * 1024 * 1024,
    val totalChunks: Int = 0,
    val uploadedChunksCount: Int = 0,
    val uploadedBytes: Long = 0,
    val speedBps: Double = 0.0,
    val etaSec: Double = 0.0,
    val status: TransferStatus = TransferStatus.QUEUED,
    val channel: String = "",
    val resumed: Boolean = false,
    val finalPath: String? = null,
    val skipped: Boolean = false,
    val error: String? = null,
    val createdAt: Long = System.currentTimeMillis(),
) {
    val isActive: Boolean
        get() = status == TransferStatus.QUEUED ||
            status == TransferStatus.HASHING ||
            status == TransferStatus.UPLOADING ||
            status == TransferStatus.WAITING_WIFI ||
            status == TransferStatus.WAITING_NETWORK ||
            status == TransferStatus.FINALIZING

    fun toJson(): JSONObject = JSONObject().apply {
        put("local_id", localId)
        put("node_id", nodeId)
        put("root_id", rootId)
        put("target_dir", targetDir)
        put("uri", uriString)
        put("filename", filename)
        put("file_size", fileSize)
        put("mtime_ms", mtimeMs)
        put("conflict_policy", conflictPolicy.apiValue)
        put("upload_id", uploadId ?: "")
        put("chunk_size", chunkSize)
        put("total_chunks", totalChunks)
        put("uploaded_chunks_count", uploadedChunksCount)
        put("uploaded_bytes", uploadedBytes)
        put("status", status.name)
        put("channel", channel)
        put("resumed", resumed)
        put("final_path", finalPath ?: "")
        put("skipped", skipped)
        put("error", error ?: "")
        put("created_at", createdAt)
    }

    companion object {
        fun fromJson(o: JSONObject): TransferTask = TransferTask(
            localId = o.optString("local_id"),
            nodeId = o.optString("node_id"),
            rootId = o.optString("root_id"),
            targetDir = o.optString("target_dir"),
            uriString = o.optString("uri"),
            filename = o.optString("filename"),
            fileSize = o.optLong("file_size"),
            mtimeMs = o.optLong("mtime_ms"),
            conflictPolicy = ConflictPolicy.fromApi(o.optString("conflict_policy")),
            uploadId = o.optString("upload_id").ifEmpty { null },
            chunkSize = o.optLong("chunk_size", 8L * 1024 * 1024),
            totalChunks = o.optInt("total_chunks"),
            uploadedChunksCount = o.optInt("uploaded_chunks_count"),
            uploadedBytes = o.optLong("uploaded_bytes"),
            status = runCatching { TransferStatus.valueOf(o.optString("status")) }
                .getOrDefault(TransferStatus.PAUSED),
            channel = o.optString("channel"),
            resumed = o.optBoolean("resumed"),
            finalPath = o.optString("final_path").ifEmpty { null },
            skipped = o.optBoolean("skipped"),
            error = o.optString("error").ifEmpty { null },
            createdAt = o.optLong("created_at"),
        )
    }
}

data class TransferPrefs(
    val wifiOnly: Boolean = false,
    val concurrency: Int = 3,
    val wanChunkMb: Int = 8,
    val lanChunkMb: Int = 16,
    val speedLimitMbps: Int = 0, // 0 = unlimited
    val conflictPolicy: ConflictPolicy = ConflictPolicy.RENAME,
)

data class AppearancePrefs(
    val uiMode: DkUiMode = DkUiMode.Miuix,
    val colorMode: DkColorMode = DkColorMode.SYSTEM,
    val keyColor: Int = 0xFF4F46E5.toInt(),
    val glass: Boolean = true,
    val pureBlack: Boolean = false,
    val reducedMotion: Boolean = false,
) {
    fun toThemeConfig(): DkThemeConfig = DkThemeConfig(
        colorMode = colorMode,
        keyColor = keyColor,
        pureBlack = pureBlack,
        reducedMotion = reducedMotion,
    )
}

fun encodeNodesJson(nodes: List<ServerNode>): String =
    JSONArray().apply { nodes.forEach { put(it.toJson()) } }.toString()

fun decodeNodesJson(raw: String): List<ServerNode> {
    if (raw.isBlank()) return emptyList()
    return runCatching {
        val arr = JSONArray(raw)
        (0 until arr.length()).map { ServerNode.fromJson(arr.getJSONObject(it)) }
    }.getOrDefault(emptyList())
}

// ---------- Offline Downloads & OpenList Cloud Transfer Models ----------

data class StreamVariantItem(
    val id: String,
    val label: String,
    val url: String = "",
    val fileSize: Long = 0,
)

data class DownloadProbeResult(
    val url: String,
    val finalUrl: String,
    val engine: String,
    val kind: String,
    val filename: String,
    val mimeType: String,
    val detectionSource: String,
    val totalSize: Long,
    val extensionFixed: Boolean = false,
    val encrypted: Boolean = false,
    val variants: List<StreamVariantItem> = emptyList(),
)

data class SiteCookieItem(
    val id: String,
    val name: String,
    val domain: String,
    val lineCount: Int = 0,
)

data class DownloadTaskItem(
    val id: String,
    val url: String,
    val engine: String,
    val status: String,
    val rootId: String,
    val filename: String,
    val relativePath: String,
    val totalSize: Long,
    val downloadedSize: Long,
    val speed: Long,
    val eta: Long,
    val progress: Double,
    val totalSegments: Int = 0,
    val completedSegments: Int = 0,
    val cleanedSegments: Int = 0,
    val speedLimit: Long = 0,
    val proxyUrl: String = "",
    val ytdlpExtraArgs: String = "",
    val customHeadersCount: Int = 0,
    val errorMessage: String = "",
) {
    val isRunning: Boolean
        get() = status in setOf("queued", "probing", "downloading", "merging")
}

data class OpenListPathMappingItem(
    val rootId: String,
    val openListMountPath: String,
)

data class OpenListProfileItem(
    val id: String,
    val name: String,
    val baseUrl: String,
    val authMode: String = "password",
    val username: String = "",
    val hasPassword: Boolean = false,
    val hasStaticToken: Boolean = false,
    val useHashLogin: Boolean = false,
    val defaultTargetDir: String = "/",
    val defaultTransferMode: String = "auto",
    val defaultConflictPolicy: String = "skip",
    val defaultLocalAction: String = "keep",
    val pathMappings: List<OpenListPathMappingItem> = emptyList(),
    val enabled: Boolean = true,
    val lastStatus: String = "untested",
    val lastError: String = "",
)

data class OpenListJobItem(
    val id: String,
    val profileId: String,
    val profileName: String,
    val sourceType: String,
    val rootId: String,
    val localRelPath: String,
    val fileSize: Long,
    val remoteDir: String,
    val remoteName: String,
    val transferMode: String,
    val status: String,
    val skipReason: String = "",
    val progress: Double = 0.0,
    val speed: Long = 0,
    val statusMessage: String = "",
    val errorMessage: String = "",
) {
    val isActive: Boolean
        get() = status in setOf("queued", "checking", "uploading", "polling")
}

data class OpenListRemoteEntryItem(
    val name: String,
    val size: Long,
    val isDir: Boolean,
)

// ---------- Telegram Push Engine & File Preview Models ----------

data class TGPathMappingItem(
    val dropDockPrefix: String,
    val botApiPrefix: String,
)

data class TGProfileItem(
    val id: String,
    val name: String,
    val enabled: Boolean = true,
    val isDefault: Boolean = false,
    val apiBase: String = "https://api.telegram.org",
    val hasBotToken: Boolean = false,
    val botTokenMask: String = "",
    val chatId: String = "",
    val messageThreadId: Long = 0,
    val localPathEnabled: Boolean = false,
    val localPathMaps: List<TGPathMappingItem> = emptyList(),
    val maxSegmentMb: Int = 1800,
    val transcodeMode: String = "smart",
    val imageDualSend: Boolean = true,
    val captionTemplate: String = "{name}",
    val dedupEnabled: Boolean = true,
    val defaultLocalAction: String = "keep",
    val silentSend: Boolean = false,
    val lastStatus: String = "untested",
    val lastError: String = "",
)

data class TGJobItem(
    val id: String,
    val profileId: String,
    val profileName: String,
    val chatId: String,
    val messageThreadId: Long = 0,
    val sourceType: String = "manual",
    val rootId: String = "",
    val localRelPath: String = "",
    val sourceName: String = "",
    val fileSize: Long = 0,
    val status: String = "queued",
    val stageMessage: String = "",
    val progress: Double = 0.0,
    val speedBps: Long = 0,
    val totalParts: Int = 0,
    val sentParts: Int = 0,
    val skipReason: String = "",
    val errorMessage: String = "",
) {
    val isActive: Boolean
        get() = status in setOf("queued", "probing", "transcoding", "splitting", "uploading")
}

data class PreviewMetaItem(
    val kind: String, // image | video | audio | pdf | markdown | text | unsupported
    val name: String,
    val ext: String,
    val mime: String,
    val size: Long,
    val browserPlayable: Boolean = true,
    val needsTranscode: Boolean = false,
    val canTranscode: Boolean = false,
    val durationSec: Double = 0.0,
    val width: Int = 0,
    val height: Int = 0,
    val videoCodec: String = "",
    val audioCodec: String = "",
    val textMaxBytes: Long = 2L * 1024 * 1024,
)

data class PreviewTextResponse(
    val text: String,
    val truncated: Boolean,
    val totalSize: Long,
)
