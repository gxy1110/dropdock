package dev.dropdock.app.net

import dev.dropdock.app.data.AppPreferences
import dev.dropdock.app.model.ConflictPolicy
import dev.dropdock.app.model.DownloadProbeResult
import dev.dropdock.app.model.DownloadTaskItem
import dev.dropdock.app.model.FileEntry
import dev.dropdock.app.model.OpenListJobItem
import dev.dropdock.app.model.OpenListPathMappingItem
import dev.dropdock.app.model.OpenListProfileItem
import dev.dropdock.app.model.OpenListRemoteEntryItem
import dev.dropdock.app.model.PingInfo
import dev.dropdock.app.model.PreviewMetaItem
import dev.dropdock.app.model.PreviewTextResponse
import dev.dropdock.app.model.ProbeResult
import dev.dropdock.app.model.ServerNode
import dev.dropdock.app.model.ShareLinkItem
import dev.dropdock.app.model.SiteCookieItem
import dev.dropdock.app.model.StorageRoot
import dev.dropdock.app.model.StreamVariantItem
import dev.dropdock.app.model.TGJobItem
import dev.dropdock.app.model.TGPathMappingItem
import dev.dropdock.app.model.TGProfileItem
import dev.dropdock.app.model.TrashItem
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import java.io.OutputStream
import java.net.URLEncoder
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withContext
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONArray
import org.json.JSONObject

class ApiHttpException(val statusCode: Int, val errorCode: String, message: String) : IOException(message)

data class LoginResponse(
    val token: String,
    val expiresAt: Long,
    val ttlHours: Int,
    val serverId: String,
    val serverName: String,
)

data class AuthMeInfo(
    val expiresAt: Long,
    val serverId: String,
    val serverName: String,
    val sessionTtlHours: Int,
    val invalidateOnRestart: Boolean,
)

data class InitUploadResponse(
    val uploadId: String,
    val chunkSize: Long,
    val totalChunks: Int,
    val uploadedChunks: List<Int>,
    val uploadedBytes: Long,
    val resumed: Boolean,
)

data class CompleteUploadResponse(
    val finalPath: String,
    val filename: String,
    val size: Long,
    val skipped: Boolean,
)

class DropDockApi {
    private val jsonMediaType = "application/json; charset=utf-8".toMediaType()
    private val binMediaType = "application/octet-stream".toMediaType()

    private val probeClient = OkHttpClient.Builder()
        .connectTimeout(1500, TimeUnit.MILLISECONDS)
        .readTimeout(2000, TimeUnit.MILLISECONDS)
        .writeTimeout(2000, TimeUnit.MILLISECONDS)
        .build()

    val transferClient = OkHttpClient.Builder()
        .connectTimeout(12, TimeUnit.SECONDS)
        .readTimeout(180, TimeUnit.SECONDS)
        .writeTimeout(180, TimeUnit.SECONDS)
        .build()

    private fun enc(v: String): String = URLEncoder.encode(v, "UTF-8")

    private fun executeJson(req: Request, client: OkHttpClient = transferClient): JSONObject {
        client.newCall(req).execute().use { resp ->
            val raw = resp.body?.string().orEmpty()
            if (!resp.isSuccessful) {
                var code = "HTTP_${resp.code}"
                var msg = "请求失败 (${resp.code})"
                runCatching {
                    val err = JSONObject(raw).optJSONObject("error")
                    if (err != null) {
                        code = err.optString("code", code)
                        msg = err.optString("message", msg)
                    }
                }
                throw ApiHttpException(resp.code, code, msg)
            }
            return if (raw.isBlank()) JSONObject() else JSONObject(raw)
        }
    }

    private fun authBuilder(baseUrl: String, path: String, token: String): Request.Builder {
        val cleanBase = AppPreferences.normalizeUrl(baseUrl)
        return Request.Builder()
            .url("$cleanBase$path")
            .apply {
                if (token.isNotEmpty()) header("Authorization", "Bearer $token")
            }
    }

    suspend fun ping(rawUrl: String): PingInfo = withContext(Dispatchers.IO) {
        val base = AppPreferences.normalizeUrl(rawUrl)
        if (base.isEmpty()) throw IOException("地址为空")
        val req = Request.Builder().url("$base/api/ping").get().build()
        val obj = executeJson(req, probeClient)
        PingInfo(
            serverId = obj.optString("server_id"),
            serverName = obj.optString("server_name", "DropDock"),
            version = obj.optString("version"),
            protocol = obj.optInt("protocol", 1),
            defaultWanChunkMb = obj.optInt("default_wan_chunk_mb", 8),
            defaultLanChunkMb = obj.optInt("default_lan_chunk_mb", 16),
            sessionTtlHours = obj.optInt("session_ttl_hours", 24),
            invalidateOnRestart = obj.optBoolean("invalidate_on_restart", true),
        )
    }

    suspend fun probeNode(node: ServerNode): ProbeResult = coroutineScope {
        val lanUrl = AppPreferences.normalizeUrl(node.lanUrl)
        val wanUrl = AppPreferences.normalizeUrl(node.wanUrl)
        val lanDeferred = async { if (lanUrl.isNotEmpty()) runCatching { ping(lanUrl) }.getOrNull() else null }
        val wanDeferred = async { if (wanUrl.isNotEmpty()) runCatching { ping(wanUrl) }.getOrNull() else null }

        val lanPing = lanDeferred.await()?.takeIf { node.serverId.isEmpty() || it.serverId == node.serverId }
        val wanPing = wanDeferred.await()?.takeIf { node.serverId.isEmpty() || it.serverId == node.serverId }

        val chosen = if (node.preferLan) {
            when {
                lanPing != null -> Triple("lan", lanUrl, lanPing)
                wanPing != null -> Triple("wan", wanUrl, wanPing)
                else -> Triple("offline", "", null)
            }
        } else {
            when {
                wanPing != null -> Triple("wan", wanUrl, wanPing)
                lanPing != null -> Triple("lan", lanUrl, lanPing)
                else -> Triple("offline", "", null)
            }
        }

        ProbeResult(
            nodeId = node.id,
            channel = chosen.first,
            activeUrl = chosen.second,
            lanOk = lanPing != null,
            wanOk = wanPing != null,
            ping = chosen.third,
            error = if (chosen.third == null) "无法连接局域网或公网地址（或 server_id 不匹配）" else null,
        )
    }

    suspend fun login(baseUrl: String, password: String, ttlHours: Int? = null): LoginResponse =
        withContext(Dispatchers.IO) {
            val body = JSONObject().apply {
                put("password", password)
                if (ttlHours != null && ttlHours > 0) put("ttl_hours", ttlHours)
            }
            val req = authBuilder(baseUrl, "/api/auth/login", "")
                .post(body.toString().toRequestBody(jsonMediaType))
                .build()
            val obj = executeJson(req)
            LoginResponse(
                token = obj.getString("token"),
                expiresAt = obj.optLong("expires_at"),
                ttlHours = obj.optInt("ttl_hours", 24),
                serverId = obj.optString("server_id"),
                serverName = obj.optString("server_name"),
            )
        }

    suspend fun authMe(baseUrl: String, token: String): AuthMeInfo = withContext(Dispatchers.IO) {
        val req = authBuilder(baseUrl, "/api/auth/me", token).get().build()
        val obj = executeJson(req)
        AuthMeInfo(
            expiresAt = obj.optLong("expires_at"),
            serverId = obj.optString("server_id"),
            serverName = obj.optString("server_name"),
            sessionTtlHours = obj.optInt("session_ttl_hours", 24),
            invalidateOnRestart = obj.optBoolean("invalidate_on_restart", true),
        )
    }

    suspend fun listRoots(baseUrl: String, token: String): List<StorageRoot> = withContext(Dispatchers.IO) {
        val obj = executeJson(authBuilder(baseUrl, "/api/roots", token).get().build())
        val arr = obj.optJSONArray("roots") ?: JSONArray()
        (0 until arr.length()).map { i ->
            val r = arr.getJSONObject(i)
            StorageRoot(
                id = r.getString("id"),
                name = r.optString("name", r.getString("id")),
                totalBytes = r.optLong("total_bytes"),
                freeBytes = r.optLong("free_bytes"),
            )
        }
    }

    suspend fun listFiles(
        baseUrl: String,
        token: String,
        rootId: String,
        path: String,
        query: String = "",
    ): List<FileEntry> = withContext(Dispatchers.IO) {
        val qs = buildString {
            append("/api/files?root=").append(enc(rootId))
            append("&path=").append(enc(path))
            if (query.isNotBlank()) append("&q=").append(enc(query))
        }
        val obj = executeJson(authBuilder(baseUrl, qs, token).get().build())
        val arr = obj.optJSONArray("entries") ?: JSONArray()
        (0 until arr.length()).map { i ->
            val e = arr.getJSONObject(i)
            FileEntry(
                name = e.getString("name"),
                path = e.getString("path"),
                isDir = e.optBoolean("is_dir"),
                size = e.optLong("size"),
                mtime = e.optLong("mtime"),
            )
        }
    }

    suspend fun mkdir(baseUrl: String, token: String, rootId: String, path: String) = withContext(Dispatchers.IO) {
        val body = JSONObject().apply {
            put("root_id", rootId)
            put("path", path)
        }
        executeJson(authBuilder(baseUrl, "/api/files/mkdir", token).post(body.toString().toRequestBody(jsonMediaType)).build())
    }

    suspend fun rename(baseUrl: String, token: String, rootId: String, path: String, newName: String) =
        withContext(Dispatchers.IO) {
            val body = JSONObject().apply {
                put("root_id", rootId)
                put("path", path)
                put("new_name", newName)
            }
            executeJson(authBuilder(baseUrl, "/api/files/rename", token).post(body.toString().toRequestBody(jsonMediaType)).build())
        }

    suspend fun deleteFiles(baseUrl: String, token: String, rootId: String, paths: List<String>, permanent: Boolean = false) =
        withContext(Dispatchers.IO) {
            val body = JSONObject().apply {
                put("root_id", rootId)
                put("paths", JSONArray(paths))
                put("permanent", permanent)
            }
            executeJson(authBuilder(baseUrl, "/api/files", token).delete(body.toString().toRequestBody(jsonMediaType)).build())
        }

    suspend fun downloadFile(
        baseUrl: String,
        token: String,
        rootId: String,
        path: String,
        output: OutputStream,
        onProgress: (Long, Long) -> Unit = { _, _ -> },
    ) = withContext(Dispatchers.IO) {
        val req = authBuilder(baseUrl, "/api/files/download?root=${enc(rootId)}&path=${enc(path)}", token)
            .get()
            .build()
        transferClient.newCall(req).execute().use { resp ->
            if (!resp.isSuccessful) throw ApiHttpException(resp.code, "DOWNLOAD_FAILED", "下载失败 (${resp.code})")
            val body = resp.body ?: throw IOException("空响应体")
            val total = body.contentLength()
            val buf = ByteArray(64 * 1024)
            var copied = 0L
            body.byteStream().use { ins ->
                while (true) {
                    val n = ins.read(buf)
                    if (n < 0) break
                    output.write(buf, 0, n)
                    copied += n
                    onProgress(copied, total)
                }
            }
            output.flush()
        }
    }

    suspend fun listTrash(baseUrl: String, token: String): List<TrashItem> = withContext(Dispatchers.IO) {
        val obj = executeJson(authBuilder(baseUrl, "/api/trash", token).get().build())
        val arr = obj.optJSONArray("items") ?: JSONArray()
        (0 until arr.length()).map { i ->
            val it = arr.getJSONObject(i)
            TrashItem(
                id = it.getString("id"),
                rootId = it.getString("root_id"),
                originalPath = it.getString("original_path"),
                name = it.getString("name"),
                isDir = it.optBoolean("is_dir"),
                size = it.optLong("size"),
                deletedAt = it.optLong("deleted_at"),
                expiresAt = it.optLong("expires_at"),
            )
        }
    }

    suspend fun restoreTrash(baseUrl: String, token: String, ids: List<String>) = withContext(Dispatchers.IO) {
        val body = JSONObject().put("ids", JSONArray(ids))
        executeJson(authBuilder(baseUrl, "/api/trash/restore", token).post(body.toString().toRequestBody(jsonMediaType)).build())
    }

    suspend fun purgeTrash(baseUrl: String, token: String, ids: List<String> = emptyList(), all: Boolean = false) =
        withContext(Dispatchers.IO) {
            val body = JSONObject().apply {
                put("ids", JSONArray(ids))
                put("all", all)
            }
            executeJson(authBuilder(baseUrl, "/api/trash", token).delete(body.toString().toRequestBody(jsonMediaType)).build())
        }

    suspend fun listLinks(baseUrl: String, token: String): List<ShareLinkItem> = withContext(Dispatchers.IO) {
        val obj = executeJson(authBuilder(baseUrl, "/api/links", token).get().build())
        val arr = obj.optJSONArray("links") ?: JSONArray()
        (0 until arr.length()).map { i -> parseLink(arr.getJSONObject(i)) }
    }

    suspend fun createLink(
        baseUrl: String,
        token: String,
        type: String,
        rootId: String,
        relPath: String,
        password: String = "",
        allowList: Boolean = false,
        expiresInHours: Int = 168,
    ): ShareLinkItem = withContext(Dispatchers.IO) {
        val body = JSONObject().apply {
            put("type", type)
            put("root_id", rootId)
            put("rel_path", relPath)
            if (password.isNotBlank()) put("password", password)
            put("allow_list", allowList)
            put("expires_in_hours", expiresInHours)
        }
        val obj = executeJson(authBuilder(baseUrl, "/api/links", token).post(body.toString().toRequestBody(jsonMediaType)).build())
        parseLink(obj)
    }

    suspend fun deleteLink(baseUrl: String, token: String, id: String) = withContext(Dispatchers.IO) {
        executeJson(authBuilder(baseUrl, "/api/links/${enc(id)}", token).delete().build())
    }

    private fun parseLink(o: JSONObject): ShareLinkItem = ShareLinkItem(
        id = o.getString("id"),
        code = o.getString("code"),
        type = o.getString("type"),
        rootId = o.getString("root_id"),
        relPath = o.optString("rel_path"),
        hasPassword = o.optBoolean("has_password"),
        allowList = o.optBoolean("allow_list"),
        maxFileSize = o.optLong("max_file_size"),
        maxTotalSize = o.optLong("max_total_size"),
        usedTotalSize = o.optLong("used_total_size"),
        maxDownloads = o.optInt("max_downloads"),
        downloadCount = o.optInt("download_count"),
        expiresAt = o.optLong("expires_at"),
        createdAt = o.optLong("created_at"),
        isDir = o.optBoolean("is_dir"),
    )

    suspend fun initUpload(
        baseUrl: String,
        token: String,
        rootId: String,
        targetDir: String,
        filename: String,
        fileSize: Long,
        fingerprint: String,
        conflictPolicy: ConflictPolicy,
        preferredChunkSize: Long,
    ): InitUploadResponse = withContext(Dispatchers.IO) {
        val body = JSONObject().apply {
            put("root_id", rootId)
            put("target_dir", targetDir)
            put("filename", filename)
            put("file_size", fileSize)
            put("fingerprint", fingerprint)
            put("conflict_policy", conflictPolicy.apiValue)
            put("preferred_chunk_size", preferredChunkSize)
        }
        val obj = executeJson(authBuilder(baseUrl, "/api/uploads/init", token).post(body.toString().toRequestBody(jsonMediaType)).build())
        val chunksArr = obj.optJSONArray("uploaded_chunks") ?: JSONArray()
        val uploaded = (0 until chunksArr.length()).map { chunksArr.getInt(it) }
        InitUploadResponse(
            uploadId = obj.getString("upload_id"),
            chunkSize = obj.getLong("chunk_size"),
            totalChunks = obj.getInt("total_chunks"),
            uploadedChunks = uploaded,
            uploadedBytes = obj.optLong("uploaded_bytes"),
            resumed = obj.optBoolean("resumed"),
        )
    }

    suspend fun uploadChunk(
        baseUrl: String,
        token: String,
        uploadId: String,
        chunkIndex: Int,
        chunkBytes: ByteArray,
        chunkSha256: String,
    ) = withContext(Dispatchers.IO) {
        val req = authBuilder(baseUrl, "/api/uploads/${enc(uploadId)}/chunks/$chunkIndex", token)
            .header("X-Chunk-SHA256", chunkSha256)
            .put(chunkBytes.toRequestBody(binMediaType))
            .build()
        executeJson(req)
    }

    suspend fun completeUpload(baseUrl: String, token: String, uploadId: String): CompleteUploadResponse =
        withContext(Dispatchers.IO) {
            val req = authBuilder(baseUrl, "/api/uploads/${enc(uploadId)}/complete", token)
                .post("{}".toRequestBody(jsonMediaType))
                .build()
            val obj = executeJson(req)
            CompleteUploadResponse(
                finalPath = obj.optString("final_path"),
                filename = obj.optString("filename"),
                size = obj.optLong("size"),
                skipped = obj.optBoolean("skipped"),
            )
        }

    suspend fun cancelUpload(baseUrl: String, token: String, uploadId: String) = withContext(Dispatchers.IO) {
        runCatching {
            executeJson(authBuilder(baseUrl, "/api/uploads/${enc(uploadId)}", token).delete().build())
        }
    }

    // ---------- Offline Downloads API ----------

    suspend fun probeDownload(
        baseUrl: String,
        token: String,
        rawUrl: String,
        headers: Map<String, String> = emptyMap(),
        proxyUrl: String = "",
        insecureTls: Boolean = false,
        forceEngine: String = "auto",
        cookieId: String = "",
        ytdlpExtraArgs: String = "",
    ): DownloadProbeResult =
        withContext(Dispatchers.IO) {
            val trimmed = rawUrl.trim()
            val reqObj = if (trimmed.startsWith("curl ", ignoreCase = true)) {
                val parsed = executeJson(
                    authBuilder(baseUrl, "/api/downloads/parse-curl", token)
                        .post(JSONObject().put("command", trimmed).toString().toRequestBody(jsonMediaType))
                        .build(),
                )
                val mergedHeaders = JSONObject()
                parsed.optJSONObject("headers")?.let { h ->
                    val keys = h.keys()
                    while (keys.hasNext()) {
                        val k = keys.next()
                        mergedHeaders.put(k, h.optString(k))
                    }
                }
                headers.forEach { (k, v) -> if (k.isNotBlank() && v.isNotBlank()) mergedHeaders.put(k.trim(), v.trim()) }
                val effectiveProxy = proxyUrl.trim().ifEmpty { parsed.optString("proxy_url") }
                JSONObject().apply {
                    put("url", parsed.optString("url"))
                    if (mergedHeaders.length() > 0) put("headers", mergedHeaders)
                    if (effectiveProxy.isNotEmpty()) put("proxy_url", effectiveProxy)
                    put("insecure_tls", parsed.optBoolean("insecure_tls") || insecureTls)
                    if (forceEngine.isNotBlank() && forceEngine != "auto") put("force_engine", forceEngine)
                    if (cookieId.isNotBlank()) put("cookie_id", cookieId.trim())
                    if (ytdlpExtraArgs.isNotBlank()) put("ytdlp_extra_args", ytdlpExtraArgs.trim())
                }
            } else {
                JSONObject().apply {
                    put("url", trimmed)
                    if (headers.isNotEmpty()) {
                        val hObj = JSONObject()
                        headers.forEach { (k, v) -> if (k.isNotBlank() && v.isNotBlank()) hObj.put(k.trim(), v.trim()) }
                        if (hObj.length() > 0) put("headers", hObj)
                    }
                    if (proxyUrl.isNotBlank()) put("proxy_url", proxyUrl.trim())
                    if (insecureTls) put("insecure_tls", true)
                    if (forceEngine.isNotBlank() && forceEngine != "auto") put("force_engine", forceEngine)
                    if (cookieId.isNotBlank()) put("cookie_id", cookieId.trim())
                    if (ytdlpExtraArgs.isNotBlank()) put("ytdlp_extra_args", ytdlpExtraArgs.trim())
                }
            }
            val obj = executeJson(
                authBuilder(baseUrl, "/api/downloads/probe", token)
                    .post(reqObj.toString().toRequestBody(jsonMediaType))
                    .build(),
            )
            val varArr = obj.optJSONArray("variants") ?: JSONArray()
            val variants = (0 until varArr.length()).map { i ->
                val v = varArr.getJSONObject(i)
                StreamVariantItem(
                    id = v.optString("id"),
                    label = v.optString("label"),
                    url = v.optString("url"),
                    fileSize = v.optLong("file_size"),
                )
            }
            DownloadProbeResult(
                url = obj.optString("url"),
                finalUrl = obj.optString("final_url"),
                engine = obj.optString("engine", "auto"),
                kind = obj.optString("kind"),
                filename = obj.optString("filename"),
                mimeType = obj.optString("mime_type"),
                detectionSource = obj.optString("detection_source"),
                totalSize = obj.optLong("total_size"),
                extensionFixed = obj.optBoolean("extension_fixed"),
                encrypted = obj.optBoolean("encrypted"),
                variants = variants,
            )
        }

    suspend fun listDownloads(baseUrl: String, token: String): List<DownloadTaskItem> =
        withContext(Dispatchers.IO) {
            val obj = executeJson(authBuilder(baseUrl, "/api/downloads", token).get().build())
            val arr = obj.optJSONArray("tasks") ?: JSONArray()
            (0 until arr.length()).map { i -> parseDownloadTask(arr.getJSONObject(i)) }
        }

    suspend fun listCookies(baseUrl: String, token: String): List<SiteCookieItem> =
        withContext(Dispatchers.IO) {
            val obj = executeJson(authBuilder(baseUrl, "/api/cookies", token).get().build())
            val arr = obj.optJSONArray("cookies") ?: JSONArray()
            (0 until arr.length()).map { i ->
                val o = arr.getJSONObject(i)
                SiteCookieItem(
                    id = o.optString("id"),
                    name = o.optString("name"),
                    domain = o.optString("domain"),
                    lineCount = o.optInt("line_count"),
                )
            }
        }

    suspend fun createDownload(
        baseUrl: String,
        token: String,
        url: String,
        rootId: String,
        filename: String = "",
        saveSubdir: String = "",
        useSmartCategory: Boolean? = null,
        engine: String = "auto",
        selectedVariant: String = "",
        threads: Int = 0,
        speedLimit: Long = 0,
        headers: Map<String, String> = emptyMap(),
        proxyUrl: String = "",
        insecureTls: Boolean = false,
        outputFormat: String = "",
        ytdlpFormat: String = "",
        ytdlpExtraArgs: String = "",
        cookieId: String = "",
        duplicatePolicy: String = "",
        maxRetries: Int = 0,
        allowSkipBadSegs: Boolean? = null,
        autoStart: Boolean = true,
        autoCloudMode: String = "default",
        cloudProfileId: String = "",
        cloudTargetDir: String = "",
        autoTgMode: String = "default",
        tgProfileId: String = "",
    ): DownloadTaskItem = withContext(Dispatchers.IO) {
        val trimmedUrl = url.trim()
        var targetUrl = trimmedUrl
        val mergedHeaders = linkedMapOf<String, String>()
        var effectiveProxy = proxyUrl.trim()
        var effectiveInsecure = insecureTls
        if (trimmedUrl.startsWith("curl ", ignoreCase = true)) {
            val parsed = executeJson(
                authBuilder(baseUrl, "/api/downloads/parse-curl", token)
                    .post(JSONObject().put("command", trimmedUrl).toString().toRequestBody(jsonMediaType))
                    .build(),
            )
            targetUrl = parsed.optString("url").ifEmpty { trimmedUrl }
            parsed.optJSONObject("headers")?.let { h ->
                val keys = h.keys()
                while (keys.hasNext()) {
                    val k = keys.next()
                    mergedHeaders[k] = h.optString(k)
                }
            }
            if (effectiveProxy.isEmpty()) effectiveProxy = parsed.optString("proxy_url")
            if (parsed.optBoolean("insecure_tls")) effectiveInsecure = true
        }
        headers.forEach { (k, v) ->
            if (k.isNotBlank() && v.isNotBlank()) mergedHeaders[k.trim()] = v.trim()
        }

        val body = JSONObject().apply {
            put("url", targetUrl)
            if (rootId.isNotEmpty()) put("root_id", rootId)
            if (filename.isNotBlank()) put("filename", filename.trim())
            if (saveSubdir.isNotBlank()) put("save_subdir", saveSubdir.trim())
            if (useSmartCategory != null) put("use_smart_category", useSmartCategory)
            if (engine.isNotEmpty()) put("engine", engine)
            if (threads > 0) put("threads", threads)
            if (speedLimit > 0) put("speed_limit", speedLimit)
            if (mergedHeaders.isNotEmpty()) {
                val hObj = JSONObject()
                mergedHeaders.forEach { (k, v) -> hObj.put(k, v) }
                put("headers", hObj)
            }
            if (effectiveProxy.isNotEmpty()) put("proxy_url", effectiveProxy)
            if (effectiveInsecure) put("insecure_tls", true)
            if (outputFormat.isNotBlank()) put("output_format", outputFormat.trim())
            val effectiveYtdlpFmt = ytdlpFormat.trim().ifEmpty {
                if (engine == "ytdlp") selectedVariant.trim() else ""
            }
            if (effectiveYtdlpFmt.isNotEmpty()) {
                put("ytdlp_format", effectiveYtdlpFmt)
            } else if (selectedVariant.isNotBlank() && engine != "ytdlp") {
                put("selected_variant", selectedVariant.trim())
            }
            if (ytdlpExtraArgs.isNotBlank()) put("ytdlp_extra_args", ytdlpExtraArgs.trim())
            if (cookieId.isNotBlank()) put("cookie_id", cookieId.trim())
            if (duplicatePolicy.isNotBlank()) put("duplicate_policy", duplicatePolicy.trim())
            if (maxRetries > 0) put("max_retries", maxRetries)
            if (allowSkipBadSegs != null) put("allow_skip_bad_segs", allowSkipBadSegs)
            put("auto_start", autoStart)
            put("auto_cloud_mode", autoCloudMode)
            if (autoCloudMode == "enabled") {
                if (cloudProfileId.isNotEmpty()) put("cloud_profile_id", cloudProfileId)
                if (cloudTargetDir.isNotBlank()) put("cloud_target_dir", cloudTargetDir.trim())
            }
            put("auto_tg_mode", autoTgMode)
            if (autoTgMode == "enabled" && tgProfileId.isNotEmpty()) {
                put("tg_profile_id", tgProfileId)
            }
        }
        val obj = executeJson(
            authBuilder(baseUrl, "/api/downloads", token)
                .post(body.toString().toRequestBody(jsonMediaType))
                .build(),
        )
        parseDownloadTask(obj)
    }

    suspend fun pauseDownload(baseUrl: String, token: String, id: String) = withContext(Dispatchers.IO) {
        executeJson(authBuilder(baseUrl, "/api/downloads/${enc(id)}/pause", token).post("{}".toRequestBody(jsonMediaType)).build())
    }

    suspend fun resumeDownload(baseUrl: String, token: String, id: String) = withContext(Dispatchers.IO) {
        executeJson(authBuilder(baseUrl, "/api/downloads/${enc(id)}/resume", token).post("{}".toRequestBody(jsonMediaType)).build())
    }

    suspend fun retryDownload(baseUrl: String, token: String, id: String) = withContext(Dispatchers.IO) {
        executeJson(authBuilder(baseUrl, "/api/downloads/${enc(id)}/retry", token).post("{}".toRequestBody(jsonMediaType)).build())
    }

    suspend fun deleteDownload(baseUrl: String, token: String, id: String, deleteFile: Boolean = false) =
        withContext(Dispatchers.IO) {
            executeJson(
                authBuilder(baseUrl, "/api/downloads/${enc(id)}?delete_file=${if (deleteFile) 1 else 0}", token)
                    .delete()
                    .build(),
            )
        }

    private fun parseDownloadTask(o: JSONObject): DownloadTaskItem = DownloadTaskItem(
        id = o.getString("id"),
        url = o.optString("url"),
        engine = o.optString("engine", "http"),
        status = o.optString("status", "queued"),
        rootId = o.optString("root_id"),
        filename = o.optString("filename"),
        relativePath = o.optString("relative_path"),
        totalSize = o.optLong("total_size"),
        downloadedSize = o.optLong("downloaded_size"),
        speed = o.optLong("speed"),
        eta = o.optLong("eta"),
        progress = o.optDouble("progress", 0.0),
        totalSegments = o.optInt("total_segments"),
        completedSegments = o.optInt("completed_segments"),
        cleanedSegments = o.optInt("cleaned_segments"),
        speedLimit = o.optLong("speed_limit"),
        proxyUrl = o.optString("proxy_url"),
        ytdlpExtraArgs = o.optString("ytdlp_extra_args"),
        customHeadersCount = o.optJSONObject("headers")?.length() ?: 0,
        errorMessage = o.optString("error_message"),
    )

    // ---------- OpenList Multi-Instance & Cloud Transfer API ----------

    suspend fun listOpenListProfiles(baseUrl: String, token: String): List<OpenListProfileItem> =
        withContext(Dispatchers.IO) {
            val obj = executeJson(authBuilder(baseUrl, "/api/openlist/profiles", token).get().build())
            val arr = obj.optJSONArray("profiles") ?: JSONArray()
            (0 until arr.length()).map { i -> parseOpenListProfile(arr.getJSONObject(i)) }
        }

    suspend fun saveOpenListProfile(
        baseUrl: String,
        token: String,
        existingId: String?,
        name: String,
        olBaseUrl: String,
        authMode: String,
        username: String,
        password: String,
        staticToken: String,
        defaultTargetDir: String,
        defaultTransferMode: String,
        defaultConflictPolicy: String,
        defaultLocalAction: String,
        pathMappings: List<OpenListPathMappingItem>,
    ): OpenListProfileItem = withContext(Dispatchers.IO) {
        val mappingsArr = JSONArray().apply {
            pathMappings.forEach { m ->
                put(JSONObject().put("root_id", m.rootId).put("openlist_mount_path", m.openListMountPath))
            }
        }
        val body = JSONObject().apply {
            put("name", name.trim())
            put("base_url", olBaseUrl.trim())
            put("auth_mode", authMode)
            put("username", username.trim())
            if (password.isNotEmpty()) put("password", password)
            if (staticToken.isNotEmpty()) put("static_token", staticToken)
            put("default_target_dir", defaultTargetDir.ifBlank { "/" })
            put("default_transfer_mode", defaultTransferMode)
            put("default_conflict_policy", defaultConflictPolicy)
            put("default_local_action", defaultLocalAction)
            put("path_mappings", mappingsArr)
            put("enabled", true)
        }
        val req = if (existingId.isNullOrEmpty()) {
            authBuilder(baseUrl, "/api/openlist/profiles", token)
                .post(body.toString().toRequestBody(jsonMediaType))
                .build()
        } else {
            authBuilder(baseUrl, "/api/openlist/profiles/${enc(existingId)}", token)
                .patch(body.toString().toRequestBody(jsonMediaType))
                .build()
        }
        parseOpenListProfile(executeJson(req))
    }

    suspend fun deleteOpenListProfile(baseUrl: String, token: String, id: String) = withContext(Dispatchers.IO) {
        executeJson(authBuilder(baseUrl, "/api/openlist/profiles/${enc(id)}", token).delete().build())
    }

    suspend fun testOpenListProfile(baseUrl: String, token: String, id: String): String =
        withContext(Dispatchers.IO) {
            val obj = executeJson(
                authBuilder(baseUrl, "/api/openlist/profiles/${enc(id)}/test", token)
                    .post("{}".toRequestBody(jsonMediaType))
                    .build(),
            )
            obj.optString("message", "连接成功")
        }

    suspend fun browseOpenListRemote(
        baseUrl: String,
        token: String,
        profileId: String,
        remotePath: String,
        refresh: Boolean = false,
    ): List<OpenListRemoteEntryItem> = withContext(Dispatchers.IO) {
        val body = JSONObject().put("path", remotePath).put("refresh", refresh)
        val obj = executeJson(
            authBuilder(baseUrl, "/api/openlist/profiles/${enc(profileId)}/browse", token)
                .post(body.toString().toRequestBody(jsonMediaType))
                .build(),
        )
        val arr = obj.optJSONArray("entries") ?: JSONArray()
        (0 until arr.length()).map { i ->
            val e = arr.getJSONObject(i)
            OpenListRemoteEntryItem(
                name = e.optString("name"),
                size = e.optLong("size"),
                isDir = e.optBoolean("is_dir"),
            )
        }
    }

    suspend fun listOpenListJobs(baseUrl: String, token: String): List<OpenListJobItem> =
        withContext(Dispatchers.IO) {
            val obj = executeJson(authBuilder(baseUrl, "/api/openlist/jobs?limit=150", token).get().build())
            val arr = obj.optJSONArray("jobs") ?: JSONArray()
            (0 until arr.length()).map { i -> parseOpenListJob(arr.getJSONObject(i)) }
        }

    suspend fun createOpenListJobs(
        baseUrl: String,
        token: String,
        profileId: String,
        rootId: String,
        paths: List<String>,
        remoteDir: String,
        transferMode: String = "auto",
        conflictPolicy: String = "skip",
        localAction: String = "keep",
    ): Int = withContext(Dispatchers.IO) {
        val body = JSONObject().apply {
            put("profile_id", profileId)
            put("root_id", rootId)
            put("paths", JSONArray(paths))
            put("remote_dir", remoteDir.ifBlank { "/" })
            put("transfer_mode", transferMode)
            put("conflict_policy", conflictPolicy)
            put("local_action", localAction)
        }
        val obj = executeJson(
            authBuilder(baseUrl, "/api/openlist/jobs", token)
                .post(body.toString().toRequestBody(jsonMediaType))
                .build(),
        )
        obj.optInt("count", 1)
    }

    suspend fun retryOpenListJob(baseUrl: String, token: String, id: String) = withContext(Dispatchers.IO) {
        executeJson(authBuilder(baseUrl, "/api/openlist/jobs/${enc(id)}/retry", token).post("{}".toRequestBody(jsonMediaType)).build())
    }

    suspend fun cancelOpenListJob(baseUrl: String, token: String, id: String) = withContext(Dispatchers.IO) {
        executeJson(authBuilder(baseUrl, "/api/openlist/jobs/${enc(id)}/cancel", token).post("{}".toRequestBody(jsonMediaType)).build())
    }

    suspend fun deleteOpenListJob(baseUrl: String, token: String, id: String) = withContext(Dispatchers.IO) {
        executeJson(authBuilder(baseUrl, "/api/openlist/jobs/${enc(id)}", token).delete().build())
    }

    suspend fun clearOpenListJobs(baseUrl: String, token: String) = withContext(Dispatchers.IO) {
        executeJson(authBuilder(baseUrl, "/api/openlist/jobs/clear", token).post("{}".toRequestBody(jsonMediaType)).build())
    }

    private fun parseOpenListProfile(o: JSONObject): OpenListProfileItem {
        val mArr = o.optJSONArray("path_mappings") ?: JSONArray()
        val mappings = (0 until mArr.length()).map { i ->
            val m = mArr.getJSONObject(i)
            OpenListPathMappingItem(
                rootId = m.optString("root_id"),
                openListMountPath = m.optString("openlist_mount_path"),
            )
        }
        return OpenListProfileItem(
            id = o.getString("id"),
            name = o.optString("name"),
            baseUrl = o.optString("base_url"),
            authMode = o.optString("auth_mode", "password"),
            username = o.optString("username"),
            hasPassword = o.optBoolean("has_password"),
            hasStaticToken = o.optBoolean("has_static_token"),
            useHashLogin = o.optBoolean("use_hash_login"),
            defaultTargetDir = o.optString("default_target_dir", "/"),
            defaultTransferMode = o.optString("default_transfer_mode", "auto"),
            defaultConflictPolicy = o.optString("default_conflict_policy", "skip"),
            defaultLocalAction = o.optString("default_local_action", "keep"),
            pathMappings = mappings,
            enabled = o.optBoolean("enabled", true),
            lastStatus = o.optString("last_status", "untested"),
            lastError = o.optString("last_error"),
        )
    }

    private fun parseOpenListJob(o: JSONObject): OpenListJobItem = OpenListJobItem(
        id = o.getString("id"),
        profileId = o.optString("profile_id"),
        profileName = o.optString("profile_name"),
        sourceType = o.optString("source_type", "manual"),
        rootId = o.optString("root_id"),
        localRelPath = o.optString("local_rel_path"),
        fileSize = o.optLong("file_size"),
        remoteDir = o.optString("remote_dir"),
        remoteName = o.optString("remote_name"),
        transferMode = o.optString("transfer_mode", "auto"),
        status = o.optString("status", "queued"),
        skipReason = o.optString("skip_reason"),
        progress = o.optDouble("progress", 0.0),
        speed = o.optLong("speed"),
        statusMessage = o.optString("status_message"),
        errorMessage = o.optString("error_message"),
    )

    // ---------- File Preview API ----------

    suspend fun getPreviewMeta(baseUrl: String, token: String, rootId: String, path: String): PreviewMetaItem =
        withContext(Dispatchers.IO) {
            val qs = "/api/files/preview-meta?root=${enc(rootId)}&path=${enc(path)}"
            val o = executeJson(authBuilder(baseUrl, qs, token).get().build())
            PreviewMetaItem(
                kind = o.optString("kind", "unsupported"),
                name = o.optString("name"),
                ext = o.optString("ext"),
                mime = o.optString("mime"),
                size = o.optLong("size"),
                browserPlayable = o.optBoolean("browser_playable", true),
                needsTranscode = o.optBoolean("needs_transcode", false),
                canTranscode = o.optBoolean("can_transcode", false),
                durationSec = o.optDouble("duration_sec", 0.0),
                width = o.optInt("width"),
                height = o.optInt("height"),
                videoCodec = o.optString("video_codec"),
                audioCodec = o.optString("audio_codec"),
                textMaxBytes = o.optLong("text_max_bytes", 2L * 1024 * 1024),
            )
        }

    fun buildPreviewUrl(
        baseUrl: String,
        rootId: String,
        path: String,
        transcode: Boolean = false,
        startSec: Int = 0,
    ): String {
        val cleanBase = AppPreferences.normalizeUrl(baseUrl)
        return buildString {
            append(cleanBase)
            append("/api/files/preview?root=").append(enc(rootId))
            append("&path=").append(enc(path))
            if (transcode) append("&transcode=1")
            if (startSec > 0) append("&start=").append(startSec)
        }
    }

    suspend fun fetchPreviewText(
        baseUrl: String,
        token: String,
        rootId: String,
        path: String,
        maxBytes: Long = 1024L * 1024,
    ): PreviewTextResponse = withContext(Dispatchers.IO) {
        val qs = "/api/files/preview?root=${enc(rootId)}&path=${enc(path)}&max_bytes=$maxBytes"
        val req = authBuilder(baseUrl, qs, token).get().build()
        transferClient.newCall(req).execute().use { resp ->
            if (!resp.isSuccessful) throw ApiHttpException(resp.code, "PREVIEW_FAILED", "加载预览失败 (${resp.code})")
            val text = resp.body?.string().orEmpty()
            val truncated = resp.header("X-Preview-Truncated") == "true"
            val totalSize = resp.header("X-Total-Size")?.toLongOrNull() ?: text.length.toLong()
            PreviewTextResponse(text = text, truncated = truncated, totalSize = totalSize)
        }
    }

    suspend fun downloadPreviewToFile(
        baseUrl: String,
        token: String,
        rootId: String,
        path: String,
        destFile: File,
    ): File = withContext(Dispatchers.IO) {
        destFile.parentFile?.mkdirs()
        val qs = "/api/files/preview?root=${enc(rootId)}&path=${enc(path)}"
        val req = authBuilder(baseUrl, qs, token).get().build()
        transferClient.newCall(req).execute().use { resp ->
            if (!resp.isSuccessful) throw ApiHttpException(resp.code, "PREVIEW_FAILED", "加载文件失败 (${resp.code})")
            val body = resp.body ?: throw IOException("空响应体")
            FileOutputStream(destFile).use { out ->
                body.byteStream().copyTo(out, 64 * 1024)
            }
        }
        destFile
    }

    // ---------- Telegram Push Engine API ----------

    suspend fun listTGProfiles(baseUrl: String, token: String): List<TGProfileItem> = withContext(Dispatchers.IO) {
        val obj = executeJson(authBuilder(baseUrl, "/api/tg/profiles", token).get().build())
        val arr = obj.optJSONArray("profiles") ?: JSONArray()
        (0 until arr.length()).map { i -> parseTGProfile(arr.getJSONObject(i)) }
    }

    suspend fun saveTGProfile(
        baseUrl: String,
        token: String,
        existingId: String?,
        name: String,
        botToken: String,
        apiBase: String,
        chatId: String,
        messageThreadId: Long,
        localPathEnabled: Boolean,
        localPathMaps: List<TGPathMappingItem>,
        maxSegmentMb: Int,
        transcodeMode: String,
        imageDualSend: Boolean,
        dedupEnabled: Boolean,
        silentSend: Boolean,
        isDefault: Boolean,
        defaultLocalAction: String,
    ): TGProfileItem = withContext(Dispatchers.IO) {
        val mapsArr = JSONArray().apply {
            localPathMaps.forEach { m ->
                put(JSONObject().put("dropdock_prefix", m.dropDockPrefix).put("botapi_prefix", m.botApiPrefix))
            }
        }
        val body = JSONObject().apply {
            put("name", name.trim())
            put("enabled", true)
            put("is_default", isDefault)
            put("api_base", apiBase.trim())
            if (botToken.isNotBlank()) put("bot_token", botToken.trim())
            put("chat_id", chatId.trim())
            put("message_thread_id", messageThreadId)
            put("local_path_enabled", localPathEnabled)
            put("local_path_maps", mapsArr)
            put("max_segment_mb", maxSegmentMb)
            put("transcode_mode", transcodeMode)
            put("image_dual_send", imageDualSend)
            put("dedup_enabled", dedupEnabled)
            put("silent_send", silentSend)
            put("default_local_action", defaultLocalAction)
        }
        val req = if (existingId.isNullOrEmpty()) {
            authBuilder(baseUrl, "/api/tg/profiles", token)
                .post(body.toString().toRequestBody(jsonMediaType))
                .build()
        } else {
            authBuilder(baseUrl, "/api/tg/profiles/${enc(existingId)}", token)
                .patch(body.toString().toRequestBody(jsonMediaType))
                .build()
        }
        parseTGProfile(executeJson(req))
    }

    suspend fun deleteTGProfile(baseUrl: String, token: String, id: String) = withContext(Dispatchers.IO) {
        executeJson(authBuilder(baseUrl, "/api/tg/profiles/${enc(id)}", token).delete().build())
    }

    suspend fun testTGProfile(baseUrl: String, token: String, id: String): String = withContext(Dispatchers.IO) {
        val obj = executeJson(
            authBuilder(baseUrl, "/api/tg/profiles/${enc(id)}/test", token)
                .post("{}".toRequestBody(jsonMediaType))
                .build(),
        )
        obj.optString("message", "连通正常")
    }

    suspend fun listTGJobs(baseUrl: String, token: String): List<TGJobItem> = withContext(Dispatchers.IO) {
        val obj = executeJson(authBuilder(baseUrl, "/api/tg/jobs?limit=150", token).get().build())
        val arr = obj.optJSONArray("jobs") ?: JSONArray()
        (0 until arr.length()).map { i -> parseTGJob(arr.getJSONObject(i)) }
    }

    suspend fun createTGJobs(
        baseUrl: String,
        token: String,
        profileId: String,
        rootId: String,
        paths: List<String>,
        messageThreadId: Long? = null,
        caption: String = "",
        localAction: String = "keep",
        forcePush: Boolean = false,
    ): Int = withContext(Dispatchers.IO) {
        val body = JSONObject().apply {
            if (profileId.isNotEmpty()) put("profile_id", profileId)
            put("root_id", rootId)
            put("paths", JSONArray(paths))
            if (messageThreadId != null) put("message_thread_id", messageThreadId)
            if (caption.isNotBlank()) put("caption", caption.trim())
            put("local_action", localAction)
            put("force_push", forcePush)
        }
        val obj = executeJson(
            authBuilder(baseUrl, "/api/tg/jobs", token)
                .post(body.toString().toRequestBody(jsonMediaType))
                .build(),
        )
        obj.optInt("count", 1)
    }

    suspend fun retryTGJob(baseUrl: String, token: String, id: String) = withContext(Dispatchers.IO) {
        executeJson(authBuilder(baseUrl, "/api/tg/jobs/${enc(id)}/retry", token).post("{}".toRequestBody(jsonMediaType)).build())
    }

    suspend fun cancelTGJob(baseUrl: String, token: String, id: String) = withContext(Dispatchers.IO) {
        executeJson(authBuilder(baseUrl, "/api/tg/jobs/${enc(id)}/cancel", token).post("{}".toRequestBody(jsonMediaType)).build())
    }

    suspend fun deleteTGJob(baseUrl: String, token: String, id: String) = withContext(Dispatchers.IO) {
        executeJson(authBuilder(baseUrl, "/api/tg/jobs/${enc(id)}", token).delete().build())
    }

    suspend fun clearTGJobs(baseUrl: String, token: String) = withContext(Dispatchers.IO) {
        executeJson(authBuilder(baseUrl, "/api/tg/jobs/clear", token).post("{}".toRequestBody(jsonMediaType)).build())
    }

    private fun parseTGProfile(o: JSONObject): TGProfileItem {
        val mArr = o.optJSONArray("local_path_maps") ?: JSONArray()
        val maps = (0 until mArr.length()).map { i ->
            val m = mArr.getJSONObject(i)
            TGPathMappingItem(
                dropDockPrefix = m.optString("dropdock_prefix"),
                botApiPrefix = m.optString("botapi_prefix"),
            )
        }
        return TGProfileItem(
            id = o.getString("id"),
            name = o.optString("name"),
            enabled = o.optBoolean("enabled", true),
            isDefault = o.optBoolean("is_default", false),
            apiBase = o.optString("api_base", "https://api.telegram.org"),
            hasBotToken = o.optBoolean("has_bot_token"),
            botTokenMask = o.optString("bot_token_mask"),
            chatId = o.optString("chat_id"),
            messageThreadId = o.optLong("message_thread_id"),
            localPathEnabled = o.optBoolean("local_path_enabled"),
            localPathMaps = maps,
            maxSegmentMb = o.optInt("max_segment_mb", 1800),
            transcodeMode = o.optString("transcode_mode", "smart"),
            imageDualSend = o.optBoolean("image_dual_send", true),
            captionTemplate = o.optString("caption_template", "{name}"),
            dedupEnabled = o.optBoolean("dedup_enabled", true),
            defaultLocalAction = o.optString("default_local_action", "keep"),
            silentSend = o.optBoolean("silent_send"),
            lastStatus = o.optString("last_status", "untested"),
            lastError = o.optString("last_error"),
        )
    }

    private fun parseTGJob(o: JSONObject): TGJobItem = TGJobItem(
        id = o.getString("id"),
        profileId = o.optString("profile_id"),
        profileName = o.optString("profile_name"),
        chatId = o.optString("chat_id"),
        messageThreadId = o.optLong("message_thread_id"),
        sourceType = o.optString("source_type", "manual"),
        rootId = o.optString("root_id"),
        localRelPath = o.optString("local_rel_path"),
        sourceName = o.optString("source_name"),
        fileSize = o.optLong("file_size"),
        status = o.optString("status", "queued"),
        stageMessage = o.optString("stage_message"),
        progress = o.optDouble("progress", 0.0),
        speedBps = o.optLong("speed_bps"),
        totalParts = o.optInt("total_parts"),
        sentParts = o.optInt("sent_parts"),
        skipReason = o.optString("skip_reason"),
        errorMessage = o.optString("error_message"),
    )
}
