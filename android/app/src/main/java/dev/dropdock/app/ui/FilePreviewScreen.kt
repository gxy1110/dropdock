package dev.dropdock.app.ui

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color as AndroidColor
import android.graphics.pdf.PdfRenderer
import android.os.ParcelFileDescriptor
import android.widget.Toast
import androidx.annotation.OptIn
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ChevronLeft
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.CloudUpload
import androidx.compose.material.icons.rounded.Code
import androidx.compose.material.icons.rounded.ContentCopy
import androidx.compose.material.icons.rounded.Download
import androidx.compose.material.icons.rounded.InsertDriveFile
import androidx.compose.material.icons.rounded.MusicNote
import androidx.compose.material.icons.rounded.OpenInNew
import androidx.compose.material.icons.rounded.RotateRight
import androidx.compose.material.icons.rounded.Send
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import androidx.core.content.FileProvider
import androidx.media3.common.MediaItem
import androidx.media3.common.PlaybackException
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.datasource.okhttp.OkHttpDataSource
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.exoplayer.source.DefaultMediaSourceFactory
import androidx.media3.ui.PlayerView
import dev.daji.designkit.ui.DkButton
import dev.daji.designkit.ui.DkButtonVariant
import dev.daji.designkit.ui.DkCard
import dev.daji.designkit.ui.DkEmptyState
import dev.daji.designkit.ui.DkErrorState
import dev.daji.designkit.ui.DkIcon
import dev.daji.designkit.ui.DkIconButton
import dev.daji.designkit.ui.DkLoadingIndicator
import dev.daji.designkit.ui.DkRadius
import dev.daji.designkit.ui.DkScreen
import dev.daji.designkit.ui.DkSpacing
import dev.daji.designkit.ui.DkStatusTag
import dev.daji.designkit.ui.DkText
import dev.daji.designkit.ui.DkTextStyle
import dev.daji.designkit.ui.dkColors
import dev.dropdock.app.R
import dev.dropdock.app.model.FileEntry
import dev.dropdock.app.model.PreviewMetaItem
import dev.dropdock.app.model.ServerNode
import dev.dropdock.app.net.DropDockApi
import dev.dropdock.app.util.Formatters
import java.io.File
import kotlin.math.max
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

private val ANDROID_IMAGE_EXTS = setOf("jpg", "jpeg", "png", "gif", "webp", "bmp", "heic", "heif")

@Composable
fun FilePreviewScreen(
    node: ServerNode,
    rootId: String,
    initialEntry: FileEntry,
    siblingEntries: List<FileEntry>,
    api: DropDockApi,
    onBack: () -> Unit,
    onDownloadEntry: (FileEntry) -> Unit,
    onPushTG: (rootId: String, relPath: String) -> Unit,
    onTransferCloud: (rootId: String, relPath: String) -> Unit,
) {
    val context = LocalContext.current
    val colors = dkColors()
    val scope = rememberCoroutineScope()

    var currentEntry by remember(initialEntry.path) { mutableStateOf(initialEntry) }
    var meta by remember { mutableStateOf<PreviewMetaItem?>(null) }
    var loading by remember { mutableStateOf(true) }
    var error by remember { mutableStateOf<String?>(null) }

    // Image state
    var imageBitmap by remember { mutableStateOf<ImageBitmap?>(null) }
    var scale by remember { mutableFloatStateOf(1f) }
    var offset by remember { mutableStateOf(Offset.Zero) }
    var rotation by remember { mutableFloatStateOf(0f) }

    // Video/Audio state
    var useServerTranscode by remember { mutableStateOf(false) }

    // Text/Markdown state
    var textBody by remember { mutableStateOf("") }
    var textTruncated by remember { mutableStateOf(false) }
    var renderMarkdown by remember { mutableStateOf(true) }
    var wrapLines by remember { mutableStateOf(true) }

    // PDF state
    var pdfPages by remember { mutableStateOf<List<ImageBitmap>>(emptyList()) }
    var pdfTotalPages by remember { mutableIntStateOf(0) }
    var openingExternal by remember { mutableStateOf(false) }

    val imageSiblings = remember(siblingEntries) {
        siblingEntries.filter { !it.isDir && it.name.substringAfterLast('.', "").lowercase() in ANDROID_IMAGE_EXTS }
    }
    val curImageIndex = imageSiblings.indexOfFirst { it.path == currentEntry.path }

    fun loadEntry() {
        scope.launch {
            loading = true
            error = null
            meta = null
            imageBitmap = null
            pdfPages = emptyList()
            pdfTotalPages = 0
            textBody = ""
            scale = 1f
            offset = Offset.Zero
            rotation = 0f
            useServerTranscode = false
            renderMarkdown = true

            runCatching {
                val m = api.getPreviewMeta(node.activeUrl, node.token, rootId, currentEntry.path)
                meta = m
                when (m.kind) {
                    "image" -> {
                        val cacheFile = previewCacheFile(context, currentEntry.name)
                        api.downloadPreviewToFile(node.activeUrl, node.token, rootId, currentEntry.path, cacheFile)
                        imageBitmap = decodeSampledBitmap(cacheFile, 2048)?.asImageBitmap()
                    }
                    "text", "markdown" -> {
                        val res = api.fetchPreviewText(node.activeUrl, node.token, rootId, currentEntry.path, 1024L * 1024)
                        textBody = res.text
                        textTruncated = res.truncated
                    }
                    "pdf" -> {
                        val cacheFile = previewCacheFile(context, currentEntry.name)
                        api.downloadPreviewToFile(node.activeUrl, node.token, rootId, currentEntry.path, cacheFile)
                        val (pages, total) = renderPdfBitmaps(cacheFile, maxPages = 25, targetWidth = 1080)
                        pdfPages = pages
                        pdfTotalPages = total
                    }
                }
            }.onFailure { err ->
                error = err.message ?: "加载预览失败"
            }
            loading = false
        }
    }

    LaunchedEffect(currentEntry.path, node.activeUrl) { loadEntry() }

    fun openInSystemApp() {
        scope.launch {
            openingExternal = true
            runCatching {
                val cacheFile = previewCacheFile(context, currentEntry.name)
                if (!cacheFile.exists() || cacheFile.length() == 0L) {
                    Toast.makeText(context, "正在缓存文件以便系统应用打开…", Toast.LENGTH_SHORT).show()
                    api.downloadPreviewToFile(node.activeUrl, node.token, rootId, currentEntry.path, cacheFile)
                }
                val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", cacheFile)
                val mime = meta?.mime?.takeIf { it.isNotBlank() && it != "application/octet-stream" } ?: "*/*"
                val intent = Intent(Intent.ACTION_VIEW).apply {
                    setDataAndType(uri, mime)
                    addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                }
                context.startActivity(Intent.createChooser(intent, "选择应用打开"))
            }.onFailure {
                Toast.makeText(context, "打开失败：${it.message}", Toast.LENGTH_LONG).show()
            }
            openingExternal = false
        }
    }

    val subtitleInfo = buildList {
        add(Formatters.bytes(meta?.size ?: currentEntry.size))
        val m = meta
        if (m != null) {
            if (m.width > 0 && m.height > 0) add("${m.width}×${m.height}")
            if (m.durationSec > 0) add(Formatters.eta(m.durationSec))
            if (m.videoCodec.isNotEmpty()) add(m.videoCodec.uppercase())
        }
    }.joinToString(" · ")

    DkScreen(
        title = currentEntry.name,
        subtitle = subtitleInfo,
        onBack = onBack,
        backContentDescription = stringResource(R.string.back),
        actions = {
            DkIconButton(
                imageVector = Icons.Rounded.Send,
                contentDescription = "推送到 Telegram",
                onClick = { onPushTG(rootId, currentEntry.path) },
                tint = colors.primary,
            )
            DkIconButton(
                imageVector = Icons.Rounded.OpenInNew,
                contentDescription = "用系统应用打开",
                onClick = { if (!openingExternal) openInSystemApp() },
                tint = colors.onBackground,
            )
            DkIconButton(
                imageVector = Icons.Rounded.Download,
                contentDescription = "下载到手机",
                onClick = { onDownloadEntry(currentEntry) },
                tint = colors.onBackground,
            )
        },
    ) {
        if (loading) {
            DkLoadingIndicator(modifier = Modifier.fillMaxWidth().padding(vertical = DkSpacing.xxxl))
        } else if (error != null) {
            DkErrorState(
                title = "加载预览失败",
                description = error.orEmpty(),
                retryLabel = "重试",
                onRetry = { loadEntry() },
            )
        } else {
            val m = meta
            when (m?.kind) {
                "image" -> {
                    val bmp = imageBitmap
                    if (bmp != null) {
                        DkCard(containerColor = Color.Black) {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .heightIn(min = 280.dp, max = 520.dp)
                                    .clip(RoundedCornerShape(DkRadius.md))
                                    .pointerInput(currentEntry.path) {
                                        detectTransformGestures { _, pan, zoomChange, _ ->
                                            val next = (scale * zoomChange).coerceIn(1f, 5f)
                                            scale = next
                                            offset = if (next > 1f) offset + pan else Offset.Zero
                                        }
                                    }
                                    .pointerInput(currentEntry.path) {
                                        detectTapGestures(
                                            onDoubleTap = {
                                                if (scale > 1.1f) {
                                                    scale = 1f
                                                    offset = Offset.Zero
                                                } else {
                                                    scale = 2.5f
                                                }
                                            },
                                        )
                                    },
                                contentAlignment = Alignment.Center,
                            ) {
                                Image(
                                    bitmap = bmp,
                                    contentDescription = currentEntry.name,
                                    contentScale = ContentScale.Fit,
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .graphicsLayer {
                                            scaleX = scale
                                            scaleY = scale
                                            translationX = offset.x
                                            translationY = offset.y
                                            rotationZ = rotation
                                        },
                                )
                            }
                        }
                        Spacer(Modifier.height(DkSpacing.sm))
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Row(horizontalArrangement = Arrangement.spacedBy(DkSpacing.xs)) {
                                if (imageSiblings.size > 1 && curImageIndex >= 0) {
                                    DkIconButton(
                                        imageVector = Icons.Rounded.ChevronLeft,
                                        contentDescription = "上一张",
                                        onClick = {
                                            val prev = (curImageIndex - 1 + imageSiblings.size) % imageSiblings.size
                                            currentEntry = imageSiblings[prev]
                                        },
                                        tint = colors.onBackground,
                                    )
                                    DkText(
                                        text = "${curImageIndex + 1}/${imageSiblings.size}",
                                        style = DkTextStyle.Caption,
                                        modifier = Modifier.align(Alignment.CenterVertically),
                                    )
                                    DkIconButton(
                                        imageVector = Icons.Rounded.ChevronRight,
                                        contentDescription = "下一张",
                                        onClick = {
                                            val next = (curImageIndex + 1) % imageSiblings.size
                                            currentEntry = imageSiblings[next]
                                        },
                                        tint = colors.onBackground,
                                    )
                                }
                            }
                            Row(horizontalArrangement = Arrangement.spacedBy(DkSpacing.xs)) {
                                DkButton(
                                    text = "重置",
                                    variant = DkButtonVariant.Text,
                                    onClick = { scale = 1f; offset = Offset.Zero; rotation = 0f },
                                )
                                DkIconButton(
                                    imageVector = Icons.Rounded.RotateRight,
                                    contentDescription = "旋转 90°",
                                    onClick = { rotation = (rotation + 90f) % 360f },
                                    tint = colors.onBackground,
                                )
                            }
                        }
                    } else {
                        DkCard {
                            DkEmptyState(
                                title = "无法解码此图片",
                                description = "可点击右上角使用系统相册打开，或直接下载。",
                                icon = Icons.Rounded.InsertDriveFile,
                            )
                        }
                    }
                }

                "video", "audio" -> {
                    val streamUrl = api.buildPreviewUrl(
                        baseUrl = node.activeUrl,
                        rootId = rootId,
                        path = currentEntry.path,
                        transcode = useServerTranscode,
                    )
                    if (m.kind == "audio") {
                        DkCard {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(DkSpacing.md),
                            ) {
                                DkIcon(Icons.Rounded.MusicNote, tint = colors.primary)
                                Column(modifier = Modifier.weight(1f)) {
                                    DkText(currentEntry.name, style = DkTextStyle.Subtitle)
                                    DkText(subtitleInfo, style = DkTextStyle.Caption, color = colors.onSurfaceVariant)
                                }
                            }
                        }
                        Spacer(Modifier.height(DkSpacing.sm))
                    }
                    Media3PlayerBox(
                        streamUrl = streamUrl,
                        token = node.token,
                        isAudio = m.kind == "audio",
                        api = api,
                        onFallbackTranscode = {
                            if (!useServerTranscode && m.kind == "video" && m.canTranscode) {
                                Toast.makeText(context, "硬解不兼容，已自动切换服务端实时转流", Toast.LENGTH_SHORT).show()
                                useServerTranscode = true
                            }
                        },
                    )
                    if (m.kind == "video" && m.canTranscode) {
                        Spacer(Modifier.height(DkSpacing.sm))
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            DkStatusTag(
                                text = if (useServerTranscode) "服务端实时转流" else "原流硬件直解",
                                color = if (useServerTranscode) colors.primary else colors.positive,
                            )
                            DkButton(
                                text = if (useServerTranscode) "切回原流" else "切换服务端转流",
                                variant = DkButtonVariant.Tonal,
                                onClick = { useServerTranscode = !useServerTranscode },
                            )
                        }
                    }
                }

                "pdf" -> {
                    if (pdfPages.isEmpty()) {
                        DkCard {
                            DkEmptyState(
                                title = "PDF 渲染失败",
                                description = "可能已加密或文件损坏，请使用系统应用打开。",
                                icon = Icons.Rounded.InsertDriveFile,
                            )
                            Spacer(Modifier.height(DkSpacing.md))
                            DkButton(
                                text = "使用系统 PDF 应用打开",
                                onClick = { openInSystemApp() },
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    } else {
                        if (pdfTotalPages > pdfPages.size) {
                            DkText(
                                text = "共 $pdfTotalPages 页，当前展示前 ${pdfPages.size} 页；点击右上角可用系统应用完整阅读。",
                                style = DkTextStyle.Caption,
                                color = colors.onSurfaceVariant,
                                modifier = Modifier.padding(bottom = DkSpacing.sm),
                            )
                        }
                        pdfPages.forEachIndexed { idx, bmp ->
                            DkCard(
                                containerColor = Color.White,
                                modifier = Modifier.padding(bottom = DkSpacing.md),
                            ) {
                                Image(
                                    bitmap = bmp,
                                    contentDescription = "第 ${idx + 1} 页",
                                    contentScale = ContentScale.FillWidth,
                                    modifier = Modifier.fillMaxWidth(),
                                )
                                DkText(
                                    text = "第 ${idx + 1} / $pdfTotalPages 页",
                                    style = DkTextStyle.Caption,
                                    color = Color.DarkGray,
                                    modifier = Modifier.padding(top = DkSpacing.xs),
                                )
                            }
                        }
                    }
                }

                "markdown", "text" -> {
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(bottom = DkSpacing.sm),
                        horizontalArrangement = Arrangement.spacedBy(DkSpacing.xs),
                    ) {
                        if (m.kind == "markdown") {
                            DkButton(
                                text = if (renderMarkdown) "看源码" else "渲染视图",
                                variant = DkButtonVariant.Tonal,
                                leadingIcon = Icons.Rounded.Code,
                                onClick = { renderMarkdown = !renderMarkdown },
                            )
                        }
                        DkButton(
                            text = if (wrapLines) "不换行" else "自动换行",
                            variant = DkButtonVariant.Tonal,
                            onClick = { wrapLines = !wrapLines },
                        )
                        DkButton(
                            text = "复制",
                            variant = DkButtonVariant.Tonal,
                            leadingIcon = Icons.Rounded.ContentCopy,
                            onClick = {
                                val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
                                cm.setPrimaryClip(ClipData.newPlainText(currentEntry.name, textBody))
                                Toast.makeText(context, "已复制到剪贴板", Toast.LENGTH_SHORT).show()
                            },
                        )
                    }
                    if (textTruncated) {
                        DkText(
                            text = "文件较大，仅加载前 1 MB 预览；如需完整内容请点击右上角下载。",
                            style = DkTextStyle.Caption,
                            color = colors.primary,
                            modifier = Modifier.padding(bottom = DkSpacing.sm),
                        )
                    }
                    DkCard {
                        val contentMod = if (wrapLines) {
                            Modifier.fillMaxWidth()
                        } else {
                            Modifier.fillMaxWidth().horizontalScroll(rememberScrollState())
                        }
                        Column(modifier = contentMod) {
                            if (m.kind == "markdown" && renderMarkdown) {
                                SimpleAndroidMarkdown(textBody)
                            } else {
                                DkText(
                                    text = textBody,
                                    style = DkTextStyle.Caption,
                                    fontFamily = FontFamily.Monospace,
                                    color = colors.onSurface,
                                )
                            }
                        }
                    }
                }

                else -> {
                    DkCard {
                        DkEmptyState(
                            title = "暂不支持应用内预览此格式",
                            description = "${currentEntry.name} (${m?.mime.orEmpty()})",
                            icon = Icons.Rounded.InsertDriveFile,
                        )
                        Spacer(Modifier.height(DkSpacing.md))
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(DkSpacing.sm),
                        ) {
                            DkButton(
                                text = "系统应用打开",
                                variant = DkButtonVariant.Tonal,
                                onClick = { openInSystemApp() },
                                modifier = Modifier.weight(1f),
                            )
                            DkButton(
                                text = "下载到手机",
                                onClick = { onDownloadEntry(currentEntry) },
                                modifier = Modifier.weight(1f),
                            )
                        }
                    }
                }
            }

            // Bottom quick action bar for OpenList & TG
            Spacer(Modifier.height(DkSpacing.md))
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(DkSpacing.sm),
            ) {
                DkButton(
                    text = "推送到 TG",
                    variant = DkButtonVariant.Tonal,
                    leadingIcon = Icons.Rounded.Send,
                    onClick = { onPushTG(rootId, currentEntry.path) },
                    modifier = Modifier.weight(1f),
                )
                DkButton(
                    text = "转存 OpenList",
                    variant = DkButtonVariant.Tonal,
                    leadingIcon = Icons.Rounded.CloudUpload,
                    onClick = { onTransferCloud(rootId, currentEntry.path) },
                    modifier = Modifier.weight(1f),
                )
            }
        }
    }
}

@OptIn(UnstableApi::class)
@Composable
private fun Media3PlayerBox(
    streamUrl: String,
    token: String,
    isAudio: Boolean,
    api: DropDockApi,
    onFallbackTranscode: () -> Unit,
) {
    val context = LocalContext.current
    val player = remember(streamUrl, token) {
        val headers = if (token.isNotEmpty()) mapOf("Authorization" to "Bearer $token") else emptyMap()
        val dsFactory = OkHttpDataSource.Factory(api.transferClient)
            .setDefaultRequestProperties(headers)
        ExoPlayer.Builder(context)
            .setMediaSourceFactory(DefaultMediaSourceFactory(dsFactory))
            .build()
            .apply {
                addListener(object : Player.Listener {
                    override fun onPlayerError(error: PlaybackException) {
                        onFallbackTranscode()
                    }
                })
                setMediaItem(MediaItem.fromUri(streamUrl))
                prepare()
                playWhenReady = true
            }
    }

    DisposableEffect(player) {
        onDispose {
            player.release()
        }
    }

    val boxMod = if (isAudio) {
        Modifier.fillMaxWidth().height(120.dp).clip(RoundedCornerShape(DkRadius.lg)).background(Color.Black)
    } else {
        Modifier.fillMaxWidth().aspectRatio(16f / 9f).clip(RoundedCornerShape(DkRadius.lg)).background(Color.Black)
    }

    AndroidView(
        factory = { ctx ->
            PlayerView(ctx).apply {
                this.player = player
                useController = true
                controllerShowTimeoutMs = if (isAudio) 0 else 3000
                controllerAutoShow = true
            }
        },
        update = { view ->
            if (view.player !== player) view.player = player
        },
        modifier = boxMod,
    )
}

@Composable
private fun SimpleAndroidMarkdown(raw: String) {
    val colors = dkColors()
    val lines = remember(raw) { raw.replace("\r\n", "\n").lines() }
    Column(verticalArrangement = Arrangement.spacedBy(DkSpacing.xs)) {
        var inCode = false
        val codeBuf = StringBuilder()
        lines.forEach { line ->
            if (line.trim().startsWith("```")) {
                if (!inCode) {
                    inCode = true
                    codeBuf.clear()
                } else {
                    inCode = false
                    DkText(
                        text = codeBuf.toString().trimEnd(),
                        style = DkTextStyle.Caption,
                        fontFamily = FontFamily.Monospace,
                        color = colors.primary,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(DkRadius.sm))
                            .background(colors.surfaceContainerHigh)
                            .padding(DkSpacing.sm),
                    )
                }
                return@forEach
            }
            if (inCode) {
                codeBuf.appendLine(line)
                return@forEach
            }
            when {
                line.startsWith("# ") -> DkText(line.removePrefix("# "), style = DkTextStyle.Title)
                line.startsWith("## ") -> DkText(line.removePrefix("## "), style = DkTextStyle.Subtitle)
                line.startsWith("### ") -> DkText(line.removePrefix("### "), style = DkTextStyle.Subtitle, color = colors.primary)
                line.startsWith("> ") -> DkText(
                    text = "│ ${line.removePrefix("> ")}",
                    style = DkTextStyle.Body,
                    color = colors.onSurfaceVariant,
                )
                line.startsWith("- ") || line.startsWith("* ") -> DkText("• ${line.drop(2)}", style = DkTextStyle.Body)
                line.isBlank() -> Spacer(Modifier.height(DkSpacing.xs))
                else -> DkText(line, style = DkTextStyle.Body)
            }
        }
    }
}

private fun previewCacheFile(context: Context, name: String): File {
    val dir = File(context.cacheDir, "preview").apply { mkdirs() }
    val safeName = name.replace(Regex("[^A-Za-z0-9._\\-\\u4e00-\\u9fa5]"), "_")
    return File(dir, safeName.ifBlank { "preview.bin" })
}

private suspend fun decodeSampledBitmap(file: File, maxDim: Int): Bitmap? = withContext(Dispatchers.IO) {
    val opts = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    BitmapFactory.decodeFile(file.absolutePath, opts)
    if (opts.outWidth <= 0 || opts.outHeight <= 0) return@withContext null
    var sample = 1
    while (opts.outWidth / sample > maxDim || opts.outHeight / sample > maxDim) {
        sample *= 2
    }
    val dec = BitmapFactory.Options().apply { inSampleSize = sample }
    BitmapFactory.decodeFile(file.absolutePath, dec)
}

private suspend fun renderPdfBitmaps(file: File, maxPages: Int, targetWidth: Int): Pair<List<ImageBitmap>, Int> =
    withContext(Dispatchers.IO) {
        val out = mutableListOf<ImageBitmap>()
        var total = 0
        ParcelFileDescriptor.open(file, ParcelFileDescriptor.MODE_READ_ONLY).use { pfd ->
            PdfRenderer(pfd).use { renderer ->
                total = renderer.pageCount
                val count = minOf(total, maxPages)
                for (i in 0 until count) {
                    renderer.openPage(i).use { page ->
                        val w = targetWidth
                        val h = max(1, (targetWidth.toFloat() * page.height / max(1, page.width)).toInt())
                        val bmp = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
                        Canvas(bmp).drawColor(AndroidColor.WHITE)
                        page.render(bmp, null, null, PdfRenderer.Page.RENDER_MODE_FOR_DISPLAY)
                        out.add(bmp.asImageBitmap())
                    }
                }
            }
        }
        out to total
    }
