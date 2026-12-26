package dev.dropdock.app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.CloudDownload
import androidx.compose.material.icons.rounded.CloudUpload
import androidx.compose.material.icons.rounded.Delete
import androidx.compose.material.icons.rounded.Pause
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Send
import androidx.compose.material.icons.rounded.Visibility
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.style.TextOverflow
import dev.daji.designkit.ui.DkBottomSheet
import dev.daji.designkit.ui.DkButton
import dev.daji.designkit.ui.DkButtonVariant
import dev.daji.designkit.ui.DkCard
import dev.daji.designkit.ui.DkChipGroup
import dev.daji.designkit.ui.DkChromeState
import dev.daji.designkit.ui.DkEmptyState
import dev.daji.designkit.ui.DkErrorState
import dev.daji.designkit.ui.DkFormField
import dev.daji.designkit.ui.DkGroupItem
import dev.daji.designkit.ui.DkIconButton
import dev.daji.designkit.ui.DkLoadingIndicator
import dev.daji.designkit.ui.DkProgressBar
import dev.daji.designkit.ui.DkScreen
import dev.daji.designkit.ui.DkSegmented
import dev.daji.designkit.ui.DkSpacing
import dev.daji.designkit.ui.DkStatusTag
import dev.daji.designkit.ui.DkTabRow
import dev.daji.designkit.ui.DkText
import dev.daji.designkit.ui.DkTextStyle
import dev.daji.designkit.ui.dkColors
import dev.dropdock.app.model.DownloadProbeResult
import dev.dropdock.app.model.DownloadTaskItem
import dev.dropdock.app.model.OpenListProfileItem
import dev.dropdock.app.model.ServerNode
import dev.dropdock.app.model.StorageRoot
import dev.dropdock.app.model.TGProfileItem
import dev.dropdock.app.net.DropDockApi
import dev.dropdock.app.util.Formatters
import kotlinx.coroutines.launch

@Composable
fun DownloadsScreen(
    activeNode: ServerNode?,
    roots: List<StorageRoot>,
    openListProfiles: List<OpenListProfileItem>,
    tgProfiles: List<TGProfileItem>,
    tasks: List<DownloadTaskItem>,
    loading: Boolean,
    error: String?,
    needsLogin: Boolean,
    prefilledUrl: String?,
    onConsumePrefilledUrl: () -> Unit,
    api: DropDockApi,
    listState: LazyListState,
    chromeState: DkChromeState?,
    onRefresh: () -> Unit,
    onOpenLogin: () -> Unit,
    onOpenAddNode: () -> Unit,
    onPause: (String) -> Unit,
    onResume: (String) -> Unit,
    onRetry: (String) -> Unit,
    onDelete: (String) -> Unit,
    onPreviewCompleted: (rootId: String, relPath: String, filename: String, size: Long) -> Unit,
    onPushToTG: (rootId: String, relPath: String) -> Unit,
    onTransferToCloud: (rootId: String, relPath: String) -> Unit,
) {
    val colors = dkColors()
    val scope = rememberCoroutineScope()
    var filterTab by rememberSaveable { mutableIntStateOf(0) }
    var showCreateSheet by remember { mutableStateOf(false) }

    // Create sheet state
    var urlText by remember { mutableStateOf("") }
    var customName by remember { mutableStateOf("") }
    var saveSubdir by remember { mutableStateOf("") }
    var selectedRootId by remember(roots) {
        mutableStateOf(roots.firstOrNull { it.id == "downloads" }?.id ?: roots.firstOrNull()?.id.orEmpty())
    }
    var probing by remember { mutableStateOf(false) }
    var probeRes by remember { mutableStateOf<DownloadProbeResult?>(null) }
    var selectedVariant by remember { mutableStateOf("") }
    var autoCloudMode by remember { mutableStateOf("default") } // default | enabled | disabled
    var selectedCloudProfileId by remember(openListProfiles) {
        mutableStateOf(openListProfiles.firstOrNull { it.enabled }?.id.orEmpty())
    }
    var cloudTargetDir by remember { mutableStateOf("") }
    var autoTgMode by remember { mutableStateOf("default") } // default | enabled | disabled
    var selectedTgProfileId by remember(tgProfiles) {
        mutableStateOf((tgProfiles.firstOrNull { it.enabled && it.isDefault } ?: tgProfiles.firstOrNull { it.enabled })?.id.orEmpty())
    }
    var sheetError by remember { mutableStateOf<String?>(null) }
    var submitting by remember { mutableStateOf(false) }

    LaunchedEffect(prefilledUrl) {
        if (!prefilledUrl.isNullOrBlank()) {
            urlText = prefilledUrl
            probeRes = null
            customName = ""
            sheetError = null
            showCreateSheet = true
            onConsumePrefilledUrl()
        }
    }

    val activeTasks = remember(tasks) { tasks.filter { it.isRunning || it.status == "paused" } }
    val completedTasks = remember(tasks) { tasks.filter { it.status == "completed" } }
    val visible = when (filterTab) {
        1 -> activeTasks
        2 -> completedTasks
        else -> tasks
    }

    DkScreen(
        title = "离线下载",
        subtitle = activeNode?.let { "${it.name} · HTTP / HLS / DASH / yt-dlp" } ?: "尚未连接服务端",
        listState = listState,
        chromeState = chromeState,
        actions = {
            if (activeNode != null && !needsLogin) {
                DkIconButton(
                    imageVector = Icons.Rounded.Refresh,
                    contentDescription = "刷新下载列表",
                    onClick = onRefresh,
                    tint = colors.onBackground,
                )
                DkIconButton(
                    imageVector = Icons.Rounded.Add,
                    contentDescription = "新建离线下载",
                    onClick = {
                        sheetError = null
                        probeRes = null
                        showCreateSheet = true
                    },
                    tint = colors.primary,
                )
            }
        },
        lazyContent = lazy@{
            if (activeNode == null) {
                item(key = "no_node") {
                    DkCard {
                        DkEmptyState(
                            title = "尚未添加服务端节点",
                            description = "添加 DropDock 服务端节点后即可远程发起多线程 / HLS / yt-dlp 离线下载，并自动转存 OpenList。",
                            icon = Icons.Rounded.CloudDownload,
                        )
                        Spacer(Modifier.height(DkSpacing.md))
                        DkButton(
                            text = "添加服务端节点",
                            onClick = onOpenAddNode,
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                }
                return@lazy
            }

            if (needsLogin) {
                item(key = "needs_login") {
                    DkCard(containerColor = colors.primaryContainer) {
                        DkText("需要管理员登录", style = DkTextStyle.Title, color = colors.onPrimaryContainer)
                        DkText(
                            "请先登录当前节点后再查看或创建离线下载任务。",
                            style = DkTextStyle.Body,
                            color = colors.onPrimaryContainer,
                            modifier = Modifier.padding(top = DkSpacing.xs),
                        )
                        DkButton(
                            text = "前往登录",
                            variant = DkButtonVariant.Tonal,
                            onClick = onOpenLogin,
                            modifier = Modifier.padding(top = DkSpacing.md),
                        )
                    }
                }
                return@lazy
            }

            item(key = "tabs") {
                DkTabRow(
                    tabs = listOf("全部 (${tasks.size})", "进行中 (${activeTasks.size})", "已完成 (${completedTasks.size})"),
                    selectedIndex = filterTab,
                    onSelect = { filterTab = it },
                    modifier = Modifier.padding(bottom = DkSpacing.md),
                )
            }

            if (loading && tasks.isEmpty()) {
                item(key = "loading") {
                    DkLoadingIndicator(modifier = Modifier.fillMaxWidth().padding(vertical = DkSpacing.xxl))
                }
            } else if (error != null) {
                item(key = "error") {
                    DkErrorState(
                        title = "加载离线下载失败",
                        description = error,
                        retryLabel = "重试",
                        onRetry = onRefresh,
                    )
                }
            } else if (visible.isEmpty()) {
                item(key = "empty") {
                    DkCard {
                        DkEmptyState(
                            title = "暂无离线下载任务",
                            description = "点击右上角 + 粘贴直链 / m3u8 / 视频网址或 cURL，也可从其他 App 直接“分享链接到 DropDock”。",
                            icon = Icons.Rounded.CloudDownload,
                        )
                        Spacer(Modifier.height(DkSpacing.md))
                        DkButton(
                            text = "新建离线下载",
                            onClick = { showCreateSheet = true },
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                }
            } else {
                itemsIndexed(visible, key = { _, t -> "dl:${t.id}" }) { idx, task ->
                    DkGroupItem(index = idx, count = visible.size) {
                        DownloadTaskCardRow(
                            task = task,
                            onPause = { onPause(task.id) },
                            onResume = { onResume(task.id) },
                            onRetry = { onRetry(task.id) },
                            onDelete = { onDelete(task.id) },
                            onPreview = {
                                if (task.relativePath.isNotEmpty()) {
                                    onPreviewCompleted(task.rootId, task.relativePath, task.filename, task.totalSize)
                                }
                            },
                            onPushToTG = {
                                if (task.relativePath.isNotEmpty()) {
                                    onPushToTG(task.rootId, task.relativePath)
                                }
                            },
                            onTransferToCloud = {
                                if (task.relativePath.isNotEmpty()) {
                                    onTransferToCloud(task.rootId, task.relativePath)
                                }
                            },
                        )
                    }
                }
            }
        },
    )

    // Create + Smart Probe BottomSheet
    DkBottomSheet(
        visible = showCreateSheet,
        onDismiss = { showCreateSheet = false },
        title = "新建离线下载",
    ) {
        DkFormField(
            label = "下载地址或 Copy as cURL",
            value = urlText,
            onValueChange = { urlText = it },
            hint = "支持直链 / m3u8 / mpd / B站 / YouTube / cURL",
        )
        Spacer(Modifier.height(DkSpacing.sm))

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.spacedBy(DkSpacing.sm),
        ) {
            DkButton(
                text = if (probing) "嗅探中…" else "智能嗅探",
                variant = DkButtonVariant.Tonal,
                enabled = !probing && urlText.isNotBlank() && activeNode != null,
                onClick = {
                    val node = activeNode ?: return@DkButton
                    scope.launch {
                        probing = true
                        sheetError = null
                        runCatching { api.probeDownload(node.activeUrl, node.token, urlText) }
                            .onSuccess { res ->
                                probeRes = res
                                customName = res.filename
                                selectedVariant = res.variants.firstOrNull()?.let { v ->
                                    if (res.engine == "ytdlp") v.id else v.url.ifEmpty { v.id }
                                }.orEmpty()
                            }
                            .onFailure { sheetError = it.message ?: "嗅探失败" }
                        probing = false
                    }
                },
                modifier = Modifier.weight(1f),
            )
            DkButton(
                text = if (submitting) "提交中…" else "开始下载",
                enabled = !submitting && urlText.isNotBlank() && activeNode != null,
                onClick = {
                    val node = activeNode ?: return@DkButton
                    scope.launch {
                        submitting = true
                        sheetError = null
                        runCatching {
                            api.createDownload(
                                baseUrl = node.activeUrl,
                                token = node.token,
                                url = probeRes?.finalUrl?.ifEmpty { urlText } ?: urlText,
                                rootId = selectedRootId,
                                filename = customName,
                                saveSubdir = saveSubdir,
                                engine = probeRes?.engine ?: "auto",
                                selectedVariant = selectedVariant,
                                autoCloudMode = autoCloudMode,
                                cloudProfileId = selectedCloudProfileId,
                                cloudTargetDir = cloudTargetDir,
                                autoTgMode = autoTgMode,
                                tgProfileId = selectedTgProfileId,
                            )
                        }.onSuccess {
                            showCreateSheet = false
                            urlText = ""
                            customName = ""
                            probeRes = null
                            onRefresh()
                        }.onFailure {
                            sheetError = it.message ?: "创建任务失败"
                        }
                        submitting = false
                    }
                },
                modifier = Modifier.weight(1f),
            )
        }

        val pr = probeRes
        if (pr != null) {
            Spacer(Modifier.height(DkSpacing.sm))
            DkCard(containerColor = colors.surfaceContainer) {
                Row(
                    horizontalArrangement = Arrangement.spacedBy(DkSpacing.xs),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    DkStatusTag(text = pr.engine.uppercase(), color = colors.primary)
                    if (pr.totalSize > 0) {
                        DkText(Formatters.bytes(pr.totalSize), style = DkTextStyle.Caption, fontFamily = FontFamily.Monospace)
                    }
                    if (pr.extensionFixed) {
                        DkStatusTag(text = "后缀已自动纠正", color = colors.positive)
                    }
                }
                if (pr.variants.isNotEmpty()) {
                    Spacer(Modifier.height(DkSpacing.xs))
                    val opts = pr.variants.take(5)
                    val cur = opts.firstOrNull {
                        (if (pr.engine == "ytdlp") it.id else it.url.ifEmpty { it.id }) == selectedVariant
                    } ?: opts.first()
                    DkChipGroup(
                        options = opts,
                        selected = cur,
                        onSelect = { v -> selectedVariant = if (pr.engine == "ytdlp") v.id else v.url.ifEmpty { v.id } },
                        label = { it.label },
                    )
                }
            }
        }

        if (roots.size > 1) {
            Spacer(Modifier.height(DkSpacing.sm))
            DkText("落盘根目录", style = DkTextStyle.Caption, color = colors.onSurfaceVariant)
            Spacer(Modifier.height(DkSpacing.xs))
            DkChipGroup(
                options = roots,
                selected = roots.firstOrNull { it.id == selectedRootId } ?: roots.first(),
                onSelect = { selectedRootId = it.id },
                label = { it.name },
            )
        }

        Spacer(Modifier.height(DkSpacing.sm))
        DkFormField(
            label = "自定义文件名（可选）",
            value = customName,
            onValueChange = { customName = it },
            hint = "留空由嗅探器自动识别真实扩展名",
        )
        Spacer(Modifier.height(DkSpacing.xs))
        DkFormField(
            label = "相对子目录（可选）",
            value = saveSubdir,
            onValueChange = { saveSubdir = it },
            hint = "留空按服务端自动分类规则存放",
        )

        Spacer(Modifier.height(DkSpacing.sm))
        DkText("下载完自动转存 OpenList", style = DkTextStyle.Caption, color = colors.onSurfaceVariant)
        Spacer(Modifier.height(DkSpacing.xs))
        val modeOptions = listOf("default" to "跟随全局", "enabled" to "强制转存", "disabled" to "仅落盘")
        DkSegmented(
            options = modeOptions,
            selected = modeOptions.firstOrNull { it.first == autoCloudMode } ?: modeOptions.first(),
            onSelect = { autoCloudMode = it.first },
            label = { it.second },
        )

        if (autoCloudMode == "enabled") {
            val enabledProfs = openListProfiles.filter { it.enabled }
            if (enabledProfs.isNotEmpty()) {
                Spacer(Modifier.height(DkSpacing.xs))
                DkChipGroup(
                    options = enabledProfs,
                    selected = enabledProfs.firstOrNull { it.id == selectedCloudProfileId } ?: enabledProfs.first(),
                    onSelect = { selectedCloudProfileId = it.id },
                    label = { it.name },
                )
            }
            Spacer(Modifier.height(DkSpacing.xs))
            DkFormField(
                label = "目标云盘路径（留空用默认）",
                value = cloudTargetDir,
                onValueChange = { cloudTargetDir = it },
                hint = "/阿里云盘/离线下载",
            )
        }

        Spacer(Modifier.height(DkSpacing.sm))
        DkText("下载完自动推送 Telegram", style = DkTextStyle.Caption, color = colors.onSurfaceVariant)
        Spacer(Modifier.height(DkSpacing.xs))
        val tgModeOptions = listOf("default" to "跟随全局", "enabled" to "强制推 TG", "disabled" to "不推 TG")
        DkSegmented(
            options = tgModeOptions,
            selected = tgModeOptions.firstOrNull { it.first == autoTgMode } ?: tgModeOptions.first(),
            onSelect = { autoTgMode = it.first },
            label = { it.second },
        )
        if (autoTgMode == "enabled") {
            val enabledTg = tgProfiles.filter { it.enabled }
            if (enabledTg.isNotEmpty()) {
                Spacer(Modifier.height(DkSpacing.xs))
                DkChipGroup(
                    options = enabledTg,
                    selected = enabledTg.firstOrNull { it.id == selectedTgProfileId } ?: enabledTg.first(),
                    onSelect = { selectedTgProfileId = it.id },
                    label = { it.name },
                )
            }
        }

        if (!sheetError.isNullOrBlank()) {
            Spacer(Modifier.height(DkSpacing.xs))
            DkText(sheetError.orEmpty(), style = DkTextStyle.Caption, color = colors.error)
        }
    }
}

@Composable
private fun DownloadTaskCardRow(
    task: DownloadTaskItem,
    onPause: () -> Unit,
    onResume: () -> Unit,
    onRetry: () -> Unit,
    onDelete: () -> Unit,
    onPreview: () -> Unit,
    onPushToTG: () -> Unit,
    onTransferToCloud: () -> Unit,
) {
    val colors = dkColors()
    val pct = (task.progress / 100.0).toFloat().coerceIn(0f, 1f)
    val (statusLabel, statusColor) = when (task.status) {
        "completed" -> "已完成" to colors.positive
        "failed" -> "失败" to colors.error
        "downloading" -> "下载中" to colors.primary
        "merging" -> "混流中" to colors.primary
        "probing" -> "嗅探中" to colors.primary
        "paused" -> "已暂停" to colors.onSurfaceVariant
        else -> "排队中" to colors.onSurfaceVariant
    }

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = DkSpacing.lg, vertical = DkSpacing.md),
    ) {
        Row(modifier = Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Column(modifier = Modifier.weight(1f)) {
                DkText(
                    text = task.filename.ifEmpty { task.url },
                    style = DkTextStyle.Subtitle,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                Row(
                    horizontalArrangement = Arrangement.spacedBy(DkSpacing.xs),
                    verticalAlignment = Alignment.CenterVertically,
                    modifier = Modifier.padding(top = DkSpacing.xs),
                ) {
                    DkStatusTag(text = task.engine.uppercase(), color = colors.onSurfaceVariant)
                    DkStatusTag(text = statusLabel, color = statusColor)
                    if (task.cleanedSegments > 0) {
                        DkStatusTag(text = "清洗${task.cleanedSegments}", color = colors.primary)
                    }
                }
            }

            Spacer(Modifier.width(DkSpacing.xs))

            if (task.isRunning) {
                DkIconButton(Icons.Rounded.Pause, "暂停", onClick = onPause, tint = colors.onSurfaceVariant)
            } else if (task.status == "paused") {
                DkIconButton(Icons.Rounded.PlayArrow, "继续", onClick = onResume, tint = colors.primary)
            } else if (task.status == "failed" || task.status == "canceled") {
                DkIconButton(Icons.Rounded.Refresh, "重试", onClick = onRetry, tint = colors.primary)
            } else if (task.status == "completed" && task.relativePath.isNotEmpty()) {
                DkIconButton(Icons.Rounded.Visibility, "在线预览", onClick = onPreview, tint = colors.onBackground)
                DkIconButton(Icons.Rounded.Send, "推送到 TG", onClick = onPushToTG, tint = colors.primary)
                DkIconButton(Icons.Rounded.CloudUpload, "转存到 OpenList", onClick = onTransferToCloud, tint = colors.primary)
            }
            DkIconButton(Icons.Rounded.Delete, "删除", onClick = onDelete, tint = colors.onSurfaceVariant)
        }

        Spacer(Modifier.height(DkSpacing.sm))
        DkProgressBar(
            progress = if (task.status == "probing" || task.status == "merging") null else pct,
            modifier = Modifier.fillMaxWidth(),
        )
        Spacer(Modifier.height(DkSpacing.xs))

        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            val detail = when {
                task.errorMessage.isNotEmpty() -> task.errorMessage
                task.status == "downloading" && task.speed > 0 ->
                    "${Formatters.speed(task.speed.toDouble())} · 剩余 ${Formatters.eta(task.eta.toDouble())}"
                task.totalSegments > 0 -> "切片 ${task.completedSegments}/${task.totalSegments}"
                else -> "/${task.rootId}/${task.relativePath}".trimEnd('/')
            }
            DkText(
                text = detail,
                style = DkTextStyle.Caption,
                color = if (task.errorMessage.isNotEmpty()) colors.error else colors.onSurfaceVariant,
                maxLines = 2,
                modifier = Modifier.weight(1f),
            )
            if (task.totalSize > 0) {
                Spacer(Modifier.width(DkSpacing.sm))
                DkText(
                    text = "${Formatters.bytes(task.downloadedSize)} / ${Formatters.bytes(task.totalSize)}",
                    style = DkTextStyle.Caption,
                    color = colors.onSurfaceVariant,
                    fontFamily = FontFamily.Monospace,
                )
            }
        }
    }
}
