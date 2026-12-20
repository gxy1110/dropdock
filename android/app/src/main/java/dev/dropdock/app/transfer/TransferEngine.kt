package dev.dropdock.app.transfer

import android.content.Context
import android.content.Intent
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.Uri
import android.os.Build
import android.provider.OpenableColumns
import androidx.documentfile.provider.DocumentFile
import dev.dropdock.app.data.AppPreferences
import dev.dropdock.app.model.ServerNode
import dev.dropdock.app.model.TransferStatus
import dev.dropdock.app.model.TransferTask
import dev.dropdock.app.net.ApiHttpException
import dev.dropdock.app.net.DropDockApi
import java.io.File
import java.io.FileInputStream
import java.io.IOException
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import org.json.JSONArray

class TransferEngine(
    private val context: Context,
    private val prefs: AppPreferences,
    private val api: DropDockApi,
) {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val tasksFile = File(context.filesDir, "dropdock_tasks.json")
    private val tasksMutex = Mutex()
    private val activeJobs = ConcurrentHashMap<String, Job>()
    private val cancelFlags = ConcurrentHashMap<String, AtomicBoolean>()

    private val _tasks = MutableStateFlow<List<TransferTask>>(emptyList())
    val tasks: StateFlow<List<TransferTask>> = _tasks.asStateFlow()

    private val _lastCompletedAt = MutableStateFlow(0L)
    val lastCompletedAt: StateFlow<Long> = _lastCompletedAt.asStateFlow()

    // Live active endpoint override per node (updated on mid-upload LAN<->WAN handover)
    private val _channelEvents = MutableStateFlow<Pair<String, String>?>(null)
    val channelEvents: StateFlow<Pair<String, String>?> = _channelEvents.asStateFlow()

    private val connectivityManager =
        context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager

    init {
        loadPersistedTasks()
        registerNetworkCallback()
    }

    private fun loadPersistedTasks() {
        if (!tasksFile.exists()) return
        val restored = runCatching {
            val arr = JSONArray(tasksFile.readText(Charsets.UTF_8))
            (0 until arr.length()).map { i ->
                val t = TransferTask.fromJson(arr.getJSONObject(i))
                if (t.isActive) t.copy(status = TransferStatus.PAUSED, speedBps = 0.0, etaSec = 0.0) else t
            }
        }.getOrDefault(emptyList())
        _tasks.value = restored
    }

    private fun persistTasks(list: List<TransferTask>) {
        runCatching {
            val arr = JSONArray().apply { list.forEach { put(it.toJson()) } }
            val tmp = File(context.filesDir, "dropdock_tasks.json.tmp")
            tmp.writeText(arr.toString(), Charsets.UTF_8)
            tmp.renameTo(tasksFile)
        }
    }

    private fun registerNetworkCallback() {
        runCatching {
            connectivityManager.registerDefaultNetworkCallback(object : ConnectivityManager.NetworkCallback() {
                override fun onAvailable(network: Network) {
                    scope.launch { onNetworkChanged() }
                }

                override fun onCapabilitiesChanged(network: Network, caps: NetworkCapabilities) {
                    scope.launch { onNetworkChanged() }
                }

                override fun onLost(network: Network) {
                    scope.launch { onNetworkChanged() }
                }
            })
        }
    }

    private suspend fun onNetworkChanged() {
        val transferPrefs = prefs.getTransferPrefs()
        val wifiNow = isWifiConnected()
        val hasNet = isNetworkAvailable()

        // Resume WAITING_WIFI or WAITING_NETWORK tasks automatically once conditions recover
        var shouldKick = false
        tasksMutex.withLock {
            val next = _tasks.value.map { t ->
                when {
                    t.status == TransferStatus.WAITING_WIFI && (!transferPrefs.wifiOnly || wifiNow) && hasNet -> {
                        shouldKick = true
                        t.copy(status = TransferStatus.QUEUED, error = null)
                    }
                    t.status == TransferStatus.WAITING_NETWORK && hasNet -> {
                        shouldKick = true
                        t.copy(status = TransferStatus.QUEUED, error = null)
                    }
                    else -> t
                }
            }
            if (shouldKick) {
                _tasks.value = next
                persistTasks(next)
            }
        }
        if (shouldKick) kickScheduler()
    }

    fun isNetworkAvailable(): Boolean {
        val net = connectivityManager.activeNetwork ?: return false
        val caps = connectivityManager.getNetworkCapabilities(net) ?: return false
        return caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
    }

    fun isWifiConnected(): Boolean {
        val net = connectivityManager.activeNetwork ?: return false
        val caps = connectivityManager.getNetworkCapabilities(net) ?: return false
        return caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) ||
            caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)
    }

    private fun ensureForegroundServiceState(list: List<TransferTask>) {
        val hasRunning = list.any { it.isActive }
        val intent = Intent(context, TransferForegroundService::class.java).apply {
            action = if (hasRunning) {
                TransferForegroundService.ACTION_START_OR_UPDATE
            } else {
                TransferForegroundService.ACTION_STOP
            }
        }
        runCatching {
            if (hasRunning) {
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
                    context.startForegroundService(intent)
                } else {
                    context.startService(intent)
                }
            } else {
                context.startService(intent)
            }
        }
    }

    suspend fun enqueueUris(
        uris: List<Uri>,
        nodeId: String,
        rootId: String,
        targetDir: String,
    ) {
        if (uris.isEmpty()) return
        val cfg = prefs.getTransferPrefs()
        val now = System.currentTimeMillis()
        val newTasks = mutableListOf<TransferTask>()

        withContext(Dispatchers.IO) {
            uris.forEachIndexed { idx, uri ->
                runCatching {
                    context.contentResolver.takePersistableUriPermission(
                        uri,
                        Intent.FLAG_GRANT_READ_URI_PERMISSION,
                    )
                }
                val meta = resolveUriMeta(uri)
                val chunkBytes = cfg.wanChunkMb.toLong() * 1024L * 1024L
                val totalChunks = if (meta.size <= 0L) 0 else ((meta.size + chunkBytes - 1L) / chunkBytes).toInt()
                newTasks += TransferTask(
                    localId = "at_${now}_${idx}_${UUID.randomUUID().toString().take(6)}",
                    nodeId = nodeId,
                    rootId = rootId,
                    targetDir = targetDir,
                    uriString = uri.toString(),
                    filename = meta.name,
                    fileSize = meta.size,
                    mtimeMs = meta.mtimeMs,
                    conflictPolicy = cfg.conflictPolicy,
                    chunkSize = chunkBytes,
                    totalChunks = totalChunks,
                    status = TransferStatus.QUEUED,
                    createdAt = now + idx,
                )
            }
        }

        tasksMutex.withLock {
            val next = newTasks + _tasks.value
            _tasks.value = next
            persistTasks(next)
            ensureForegroundServiceState(next)
        }
        kickScheduler()
    }

    suspend fun enqueueTreeUri(
        treeUri: Uri,
        nodeId: String,
        rootId: String,
        baseTargetDir: String,
    ) {
        val cfg = prefs.getTransferPrefs()
        val now = System.currentTimeMillis()
        val newTasks = mutableListOf<TransferTask>()

        withContext(Dispatchers.IO) {
            runCatching {
                context.contentResolver.takePersistableUriPermission(
                    treeUri,
                    Intent.FLAG_GRANT_READ_URI_PERMISSION,
                )
            }
            val rootDoc = DocumentFile.fromTreeUri(context, treeUri) ?: return@withContext
            val rootFolderName = rootDoc.name ?: "folder"
            var counter = 0

            fun walk(doc: DocumentFile, relDir: String) {
                for (child in doc.listFiles()) {
                    if (child.isDirectory) {
                        val nextRel = listOf(relDir, child.name.orEmpty()).filter { it.isNotEmpty() }.joinToString("/")
                        walk(child, nextRel)
                    } else if (child.isFile) {
                        val size = child.length().coerceAtLeast(0L)
                        val chunkBytes = cfg.wanChunkMb.toLong() * 1024L * 1024L
                        val totalChunks = if (size <= 0L) 0 else ((size + chunkBytes - 1L) / chunkBytes).toInt()
                        val targetDir = listOf(baseTargetDir, relDir).filter { it.isNotEmpty() }.joinToString("/")
                        newTasks += TransferTask(
                            localId = "at_${now}_${counter++}_${UUID.randomUUID().toString().take(6)}",
                            nodeId = nodeId,
                            rootId = rootId,
                            targetDir = targetDir,
                            uriString = child.uri.toString(),
                            filename = child.name ?: "file_$counter",
                            fileSize = size,
                            mtimeMs = child.lastModified(),
                            conflictPolicy = cfg.conflictPolicy,
                            chunkSize = chunkBytes,
                            totalChunks = totalChunks,
                            status = TransferStatus.QUEUED,
                            createdAt = now + counter,
                        )
                    }
                }
            }

            walk(rootDoc, rootFolderName)
        }

        if (newTasks.isEmpty()) return
        tasksMutex.withLock {
            val next = newTasks + _tasks.value
            _tasks.value = next
            persistTasks(next)
            ensureForegroundServiceState(next)
        }
        kickScheduler()
    }

    private data class UriMeta(val name: String, val size: Long, val mtimeMs: Long)

    private fun resolveUriMeta(uri: Uri): UriMeta {
        var name = uri.lastPathSegment?.substringAfterLast('/') ?: "upload.bin"
        var size = 0L
        context.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE), null, null, null)?.use { c ->
            if (c.moveToFirst()) {
                val nIdx = c.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                val sIdx = c.getColumnIndex(OpenableColumns.SIZE)
                if (nIdx >= 0 && !c.isNull(nIdx)) name = c.getString(nIdx)
                if (sIdx >= 0 && !c.isNull(sIdx)) size = c.getLong(sIdx)
            }
        }
        if (size <= 0L) {
            runCatching {
                context.contentResolver.openAssetFileDescriptor(uri, "r")?.use { afd ->
                    if (afd.length > 0) size = afd.length
                }
            }
        }
        val mtime = runCatching { DocumentFile.fromSingleUri(context, uri)?.lastModified() ?: 0L }.getOrDefault(0L)
        return UriMeta(name = name, size = size.coerceAtLeast(0L), mtimeMs = mtime)
    }

    fun pauseTask(localId: String) {
        cancelFlags[localId]?.set(true)
        activeJobs.remove(localId)?.cancel()
        scope.launch {
            patchTask(localId, persist = true) { t ->
                if (t.status != TransferStatus.COMPLETED) {
                    t.copy(status = TransferStatus.PAUSED, speedBps = 0.0, etaSec = 0.0)
                } else t
            }
        }
    }

    fun resumeTask(localId: String) {
        scope.launch {
            patchTask(localId, persist = true) { t ->
                if (t.status == TransferStatus.PAUSED || t.status == TransferStatus.ERROR) {
                    t.copy(status = TransferStatus.QUEUED, error = null)
                } else t
            }
            kickScheduler()
        }
    }

    fun pauseAll() {
        cancelFlags.values.forEach { it.set(true) }
        activeJobs.values.forEach { it.cancel() }
        activeJobs.clear()
        scope.launch {
            tasksMutex.withLock {
                val next = _tasks.value.map { t ->
                    if (t.isActive) t.copy(status = TransferStatus.PAUSED, speedBps = 0.0, etaSec = 0.0) else t
                }
                _tasks.value = next
                persistTasks(next)
                ensureForegroundServiceState(next)
            }
        }
    }

    fun resumeAll() {
        scope.launch {
            tasksMutex.withLock {
                val next = _tasks.value.map { t ->
                    if (t.status == TransferStatus.PAUSED || t.status == TransferStatus.ERROR) {
                        t.copy(status = TransferStatus.QUEUED, error = null)
                    } else t
                }
                _tasks.value = next
                persistTasks(next)
                ensureForegroundServiceState(next)
            }
            kickScheduler()
        }
    }

    fun cancelTask(localId: String, deleteServerSession: Boolean = true) {
        cancelFlags[localId]?.set(true)
        activeJobs.remove(localId)?.cancel()
        scope.launch {
            var removed: TransferTask? = null
            tasksMutex.withLock {
                val cur = _tasks.value
                removed = cur.firstOrNull { it.localId == localId }
                val next = cur.filterNot { it.localId == localId }
                _tasks.value = next
                persistTasks(next)
                ensureForegroundServiceState(next)
            }
            val target = removed
            if (deleteServerSession && target?.uploadId != null && target.status != TransferStatus.COMPLETED) {
                val node = prefs.getNodes().firstOrNull { it.id == target.nodeId }
                if (node != null && node.activeUrl.isNotEmpty()) {
                    api.cancelUpload(node.activeUrl, node.token, target.uploadId)
                }
            }
        }
    }

    fun clearCompleted() {
        scope.launch {
            tasksMutex.withLock {
                val next = _tasks.value.filterNot { it.status == TransferStatus.COMPLETED }
                _tasks.value = next
                persistTasks(next)
                ensureForegroundServiceState(next)
            }
        }
    }

    private suspend fun patchTask(localId: String, persist: Boolean, transform: (TransferTask) -> TransferTask) {
        tasksMutex.withLock {
            val next = _tasks.value.map { if (it.localId == localId) transform(it) else it }
            _tasks.value = next
            if (persist) persistTasks(next)
            ensureForegroundServiceState(next)
        }
    }

    private fun kickScheduler() {
        scope.launch {
            val maxParallelFiles = 2
            val toLaunch = mutableListOf<String>()
            tasksMutex.withLock {
                for (t in _tasks.value) {
                    if (activeJobs.size + toLaunch.size >= maxParallelFiles) break
                    if (t.status != TransferStatus.QUEUED || activeJobs.containsKey(t.localId)) continue
                    toLaunch += t.localId
                }
            }
            for (localId in toLaunch) {
                val cancelFlag = AtomicBoolean(false)
                cancelFlags[localId] = cancelFlag
                val job = scope.launch {
                    try {
                        runSingleTask(localId, cancelFlag)
                    } catch (_: CancellationException) {
                        // paused or canceled
                    } catch (e: Exception) {
                        if (!cancelFlag.get()) {
                            patchTask(localId, persist = true) { t ->
                                t.copy(
                                    status = TransferStatus.ERROR,
                                    speedBps = 0.0,
                                    etaSec = 0.0,
                                    error = e.message ?: "上传失败",
                                )
                            }
                        }
                    } finally {
                        activeJobs.remove(localId)
                        cancelFlags.remove(localId)
                        kickScheduler()
                    }
                }
                activeJobs[localId] = job
            }
        }
    }

    private suspend fun runSingleTask(localId: String, cancel: AtomicBoolean) {
        val task = _tasks.value.firstOrNull { it.localId == localId } ?: return
        val transferPrefs = prefs.getTransferPrefs()
        if (transferPrefs.wifiOnly && !isWifiConnected()) {
            patchTask(localId, persist = true) {
                it.copy(status = TransferStatus.WAITING_WIFI, speedBps = 0.0, etaSec = 0.0)
            }
            return
        }
        if (!isNetworkAvailable()) {
            patchTask(localId, persist = true) {
                it.copy(status = TransferStatus.WAITING_NETWORK, speedBps = 0.0, etaSec = 0.0)
            }
            return
        }

        val node: ServerNode = prefs.getNodes().firstOrNull { it.id == task.nodeId }
            ?: throw IOException("目标服务端节点不存在")
        if (node.token.isEmpty()) throw IOException("请先登录该服务端节点")

        // Probe best LAN/WAN endpoint before starting
        val probe = api.probeNode(node)
        if (probe.activeUrl.isEmpty()) {
            throw IOException(probe.error ?: "无法连接服务端")
        }
        prefs.updateNode(node.id) {
            it.copy(
                activeChannel = probe.channel,
                activeUrl = probe.activeUrl,
                serverId = it.serverId.ifEmpty { probe.ping?.serverId.orEmpty() },
            )
        }

        val activeUrl = AtomicReference(probe.activeUrl)
        val activeChannel = AtomicReference(probe.channel)

        patchTask(localId, persist = false) {
            it.copy(status = TransferStatus.HASHING, channel = activeChannel.get(), error = null)
        }

        val uri = Uri.parse(task.uriString)
        val fingerprint = computeUriFingerprint(uri, task.fileSize, task.mtimeMs)
        if (cancel.get()) return

        val preferredChunk = (if (activeChannel.get() == "lan") transferPrefs.lanChunkMb else transferPrefs.wanChunkMb)
            .toLong() * 1024L * 1024L

        val session = api.initUpload(
            baseUrl = activeUrl.get(),
            token = node.token,
            rootId = task.rootId,
            targetDir = task.targetDir,
            filename = task.filename,
            fileSize = task.fileSize,
            fingerprint = fingerprint,
            conflictPolicy = task.conflictPolicy,
            preferredChunkSize = preferredChunk,
        )

        val doneSet = session.uploadedChunks.toHashSet()
        val pending = (0 until session.totalChunks).filterNot { it in doneSet }

        val confirmedBytes = AtomicLong(session.uploadedBytes)
        val doneCount = AtomicInteger(doneSet.size)
        val cursor = AtomicInteger(0)
        val speedLimiterMutex = Mutex()
        var nextAllowedAtMs = System.currentTimeMillis()

        patchTask(localId, persist = true) {
            it.copy(
                status = TransferStatus.UPLOADING,
                uploadId = session.uploadId,
                chunkSize = session.chunkSize,
                totalChunks = session.totalChunks,
                uploadedChunksCount = doneSet.size,
                uploadedBytes = session.uploadedBytes,
                resumed = session.resumed && doneSet.isNotEmpty(),
                channel = activeChannel.get(),
            )
        }

        coroutineScope {
            // Speed & progress reporter + periodic LAN upgrade check when on WAN
            val reporterJob = launch {
                var lastBytes = confirmedBytes.get()
                var lastTime = System.currentTimeMillis()
                var lastLanProbe = System.currentTimeMillis()
                var ema = 0.0
                while (!cancel.get()) {
                    delay(500)
                    val now = System.currentTimeMillis()
                    val curBytes = confirmedBytes.get()
                    val dt = (now - lastTime) / 1000.0
                    if (dt > 0.1) {
                        val inst = (curBytes - lastBytes).coerceAtLeast(0L) / dt
                        ema = if (ema == 0.0) inst else ema * 0.65 + inst * 0.35
                        lastBytes = curBytes
                        lastTime = now
                    }
                    // Mid-upload seamless WAN -> LAN upgrade when phone gets back on Wi-Fi
                    if (activeChannel.get() == "wan" && node.preferLan && node.lanUrl.isNotEmpty() && isWifiConnected() && now - lastLanProbe > 15_000L) {
                        lastLanProbe = now
                        val reProbe = runCatching { api.probeNode(node) }.getOrNull()
                        if (reProbe != null && reProbe.channel == "lan" && reProbe.activeUrl.isNotEmpty()) {
                            activeUrl.set(reProbe.activeUrl)
                            activeChannel.set("lan")
                            prefs.updateNode(node.id) { it.copy(activeChannel = "lan", activeUrl = reProbe.activeUrl) }
                            _channelEvents.value = node.id to "lan"
                        }
                    }

                    val rem = (task.fileSize - curBytes).coerceAtLeast(0L)
                    val eta = if (ema > 0.0) rem / ema else 0.0
                    val curCh = activeChannel.get()
                    patchTask(localId, persist = false) { t ->
                        if (t.status == TransferStatus.UPLOADING) {
                            t.copy(
                                uploadedBytes = curBytes,
                                uploadedChunksCount = doneCount.get(),
                                speedBps = ema,
                                etaSec = eta,
                                channel = curCh,
                            )
                        } else t
                    }
                }
            }

            try {
                if (pending.isNotEmpty()) {
                    val workers = transferPrefs.concurrency.coerceIn(1, 6).coerceAtMost(pending.size)
                    (0 until workers).map {
                        async(Dispatchers.IO) {
                            while (!cancel.get()) {
                                val pos = cursor.getAndIncrement()
                                if (pos >= pending.size) break
                                val chunkIdx = pending[pos]
                                val offset = chunkIdx.toLong() * session.chunkSize
                                val chunkLen = minOf(session.chunkSize, task.fileSize - offset).toInt()

                                // Zero-cache direct offset read from content:// ParcelFileDescriptor!
                                val chunkBytes = readChunkFromUri(uri, offset, chunkLen)
                                val chunkHash = Fingerprint.sha256Hex(chunkBytes)

                                var attempt = 0
                                while (!cancel.get()) {
                                    val livePrefs = prefs.getTransferPrefs()
                                    if (livePrefs.wifiOnly && !isWifiConnected()) {
                                        patchTask(localId, persist = true) {
                                            it.copy(status = TransferStatus.WAITING_WIFI, speedBps = 0.0)
                                        }
                                        cancel.set(true)
                                        return@async
                                    }

                                    // Token-bucket speed limit
                                    if (livePrefs.speedLimitMbps > 0) {
                                        val limitBps = livePrefs.speedLimitMbps * 1024.0 * 1024.0
                                        val costMs = ((chunkLen / limitBps) * 1000.0).toLong()
                                        val waitMs = speedLimiterMutex.withLock {
                                            val now = System.currentTimeMillis()
                                            val wait = (nextAllowedAtMs - now).coerceAtLeast(0L)
                                            nextAllowedAtMs = maxOf(now, nextAllowedAtMs) + costMs
                                            wait
                                        }
                                        if (waitMs > 5L) delay(waitMs)
                                    }

                                    try {
                                        api.uploadChunk(
                                            baseUrl = activeUrl.get(),
                                            token = node.token,
                                            uploadId = session.uploadId,
                                            chunkIndex = chunkIdx,
                                            chunkBytes = chunkBytes,
                                            chunkSha256 = chunkHash,
                                        )
                                        confirmedBytes.addAndGet(chunkLen.toLong())
                                        doneCount.incrementAndGet()
                                        break
                                    } catch (e: ApiHttpException) {
                                        if (e.statusCode in setOf(401, 404, 410, 413)) throw e
                                        attempt++
                                        if (attempt > 10) throw e
                                        delay((1000L shl (attempt - 1).coerceAtMost(4)).coerceAtMost(15_000L))
                                    } catch (e: IOException) {
                                        attempt++
                                        // Re-probe LAN/WAN seamlessly mid-upload on network switch or drop
                                        val reProbe = runCatching { api.probeNode(node) }.getOrNull()
                                        if (reProbe != null && reProbe.activeUrl.isNotEmpty()) {
                                            activeUrl.set(reProbe.activeUrl)
                                            activeChannel.set(reProbe.channel)
                                            prefs.updateNode(node.id) {
                                                it.copy(activeChannel = reProbe.channel, activeUrl = reProbe.activeUrl)
                                            }
                                        } else {
                                            patchTask(localId, persist = false) {
                                                it.copy(status = TransferStatus.WAITING_NETWORK, speedBps = 0.0)
                                            }
                                        }
                                        if (attempt > 12) throw e
                                        delay((1000L shl (attempt - 1).coerceAtMost(4)).coerceAtMost(15_000L))
                                        patchTask(localId, persist = false) {
                                            if (it.status == TransferStatus.WAITING_NETWORK) it.copy(status = TransferStatus.UPLOADING) else it
                                        }
                                    }
                                }
                            }
                        }
                    }.awaitAll()
                }
            } finally {
                reporterJob.cancel()
            }
        }

        if (cancel.get()) return

        patchTask(localId, persist = false) {
            it.copy(status = TransferStatus.FINALIZING, speedBps = 0.0, etaSec = 0.0, uploadedBytes = it.fileSize)
        }
        val done = api.completeUpload(activeUrl.get(), node.token, session.uploadId)
        patchTask(localId, persist = true) {
            it.copy(
                status = TransferStatus.COMPLETED,
                uploadedBytes = it.fileSize,
                uploadedChunksCount = it.totalChunks,
                speedBps = 0.0,
                etaSec = 0.0,
                finalPath = done.finalPath,
                skipped = done.skipped,
            )
        }
        _lastCompletedAt.value = System.currentTimeMillis()
    }

    private fun computeUriFingerprint(uri: Uri, fileSize: Long, mtimeMs: Long): String {
        context.contentResolver.openFileDescriptor(uri, "r")?.use { pfd ->
            FileInputStream(pfd.fileDescriptor).use { fis ->
                return Fingerprint.computeFromFileStream(fis, fileSize, mtimeMs)
            }
        }
        throw IOException("无法打开本地文件 URI 进行读取")
    }

    private fun readChunkFromUri(uri: Uri, offset: Long, length: Int): ByteArray {
        context.contentResolver.openFileDescriptor(uri, "r")?.use { pfd ->
            FileInputStream(pfd.fileDescriptor).use { fis ->
                return Fingerprint.readExactAt(fis.channel, offset, length)
            }
        }
        throw IOException("无法读取本地文件分片 (offset=$offset)")
    }
}
