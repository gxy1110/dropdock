package dev.dropdock.app.ui

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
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
import androidx.compose.material.icons.rounded.ExpandLess
import androidx.compose.material.icons.rounded.ExpandMore
import androidx.compose.material.icons.rounded.Pause
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Send
import androidx.compose.material.icons.rounded.Tune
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
import androidx.compose.ui.unit.dp
import dev.daji.designkit.ui.DkBottomSheet
import dev.daji.designkit.ui.DkButton
import dev.daji.designkit.ui.DkButtonVariant
import dev.daji.designkit.ui.DkCard
import dev.daji.designkit.ui.DkChipGroup
import dev.daji.designkit.ui.DkChromeState
import dev.daji.designkit.ui.DkDivider
import dev.daji.designkit.ui.DkEmptyState
import dev.daji.designkit.ui.DkErrorState
import dev.daji.designkit.ui.DkFilterChip
import dev.daji.designkit.ui.DkFormField
import dev.daji.designkit.ui.DkGroupItem
import dev.daji.designkit.ui.DkIcon
import dev.daji.designkit.ui.DkIconButton
import dev.daji.designkit.ui.DkLoadingIndicator
import dev.daji.designkit.ui.DkProgressBar
import dev.daji.designkit.ui.DkRow
import dev.daji.designkit.ui.DkScreen
import dev.daji.designkit.ui.DkSegmented
import dev.daji.designkit.ui.DkSpacing
import dev.daji.designkit.ui.DkStatusTag
import dev.daji.designkit.ui.DkSwitchRow
import dev.daji.designkit.ui.DkTabRow
import dev.daji.designkit.ui.DkText
import dev.daji.designkit.ui.DkTextArea
import dev.daji.designkit.ui.DkTextStyle
import dev.daji.designkit.ui.dkColors
import dev.dropdock.app.model.DownloadProbeResult
import dev.dropdock.app.model.DownloadTaskItem
import dev.dropdock.app.model.OpenListProfileItem
import dev.dropdock.app.model.ServerNode
import dev.dropdock.app.model.SiteCookieItem
import dev.dropdock.app.model.StorageRoot
import dev.dropdock.app.model.TGProfileItem
import dev.dropdock.app.net.DropDockApi
import dev.dropdock.app.util.Formatters
import kotlinx.coroutines.launch
import kotlin.math.roundToLong

@Composable
fun DownloadsScreen(
    activeNode: ServerNode?,
    roots: List<StorageRoot>,
    openListProfiles: List<OpenListProfileItem>,
    tgProfiles: List<TGProfileItem>,
    siteCookies: List<SiteCookieItem> = emptyList(),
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

    // Per-task advanced download parameters
    var showAdvanced by remember { mutableStateOf(false) }
    var engine by remember { mutableStateOf("auto") }
    var threadsText by remember { mutableStateOf("") }
    var speedLimitMbText by remember { mutableStateOf("") }
    var outputFormat by remember { mutableStateOf("") } // "" | mp4 | mkv | ts
    var duplicatePolicy by remember { mutableStateOf("") } // "" | rename | overwrite | skip
    var maxRetriesText by remember { mutableStateOf("") }
    var skipBadSegsMode by remember { mutableStateOf("default") } // default | enabled | disabled
    var proxyUrl by remember { mutableStateOf("") }
    var useSmartCategory by remember { mutableStateOf(true) }
    var insecureTls by remember { mutableStateOf(false) }
    var startPaused by remember { mutableStateOf(false) }
    var headerReferer by remember { mutableStateOf("") }
    var headerUa by remember { mutableStateOf("") }
    var headerCookie by remember { mutableStateOf("") }
    var headerAuth by remember { mutableStateOf("") }
    var extraHeadersText by remember { mutableStateOf("") }
    var selectedCookieId by remember { mutableStateOf("") } // "" | none | ck_xxx
    var ytdlpFormat by remember { mutableStateOf("") }
    var ytdlpExtraArgs by remember { mutableStateOf("") }

    var sheetError by remember { mutableStateOf<String?>(null) }
    var submitting by remember { mutableStateOf(false) }

    fun buildHeadersMap(): Map<String, String> {
        val map = linkedMapOf<String, String>()
        extraHeadersText.lineSequence().forEach { line ->
            val trimmed = line.trim()
            val idx = trimmed.indexOf(':')
            if (idx > 0) {
                val k = trimmed.substring(0, idx).trim()
                val v = trimmed.substring(idx + 1).trim()
                if (k.isNotEmpty() && v.isNotEmpty()) map[k] = v
            }
        }
        if (headerReferer.isNotBlank()) map["Referer"] = headerReferer.trim()
        if (headerUa.isNotBlank()) map["User-Agent"] = headerUa.trim()
        if (headerCookie.isNotBlank()) map["Cookie"] = headerCookie.trim()
        if (headerAuth.isNotBlank()) map["Authorization"] = headerAuth.trim()
        return map
    }

    fun resetAdvanced() {
        engine = "auto"
        threadsText = ""
        speedLimitMbText = ""
        outputFormat = ""
        duplicatePolicy = ""
        maxRetriesText = ""
        skipBadSegsMode = "default"
        proxyUrl = ""
        useSmartCategory = true
        insecureTls = false
        startPaused = false
        headerReferer = ""
        headerUa = ""
        headerCookie = ""
        headerAuth = ""
        extraHeadersText = ""
        selectedCookieId = ""
        ytdlpFormat = ""
        ytdlpExtraArgs = ""
    }

    val parsedThreads = threadsText.trim().toIntOrNull()?.coerceIn(0, 32) ?: 0
    val parsedSpeedBytes = speedLimitMbText.trim().toDoubleOrNull()?.takeIf { it > 0.0 }
        ?.let { (it * 1024.0 * 1024.0).roundToLong() } ?: 0L
    val parsedRetries = maxRetriesText.trim().toIntOrNull()?.coerceIn(0, 20) ?: 0
    val customAdvancedCount = remember(
        engine, parsedThreads, parsedSpeedBytes, outputFormat, duplicatePolicy,
        parsedRetries, skipBadSegsMode, proxyUrl, useSmartCategory, insecureTls, startPaused,
        headerReferer, headerUa, headerCookie, headerAuth, extraHeadersText,
        selectedCookieId, ytdlpFormat, ytdlpExtraArgs,
    ) {
        var c = 0
        if (engine != "auto") c++
        if (parsedThreads > 0) c++
        if (parsedSpeedBytes > 0L) c++
        if (outputFormat.isNotEmpty()) c++
        if (duplicatePolicy.isNotEmpty()) c++
        if (parsedRetries > 0) c++
        if (skipBadSegsMode != "default") c++
        if (proxyUrl.isNotBlank()) c++
        if (!useSmartCategory) c++
        if (insecureTls) c++
        if (startPaused) c++
        if (headerReferer.isNotBlank()) c++
        if (headerUa.isNotBlank()) c++
        if (headerCookie.isNotBlank()) c++
        if (headerAuth.isNotBlank()) c++
        c += extraHeadersText.lineSequence().count { ln ->
            val idx = ln.indexOf(':')
            idx > 0 && ln.substring(0, idx).isNotBlank() && ln.substring(idx + 1).isNotBlank()
        }
        if (selectedCookieId.isNotEmpty()) c++
        if (ytdlpFormat.isNotBlank()) c++
        if (ytdlpExtraArgs.isNotBlank()) c++
        c
    }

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
                        runCatching {
                            api.probeDownload(
                                baseUrl = node.activeUrl,
                                token = node.token,
                                rawUrl = urlText,
                                headers = buildHeadersMap(),
                                proxyUrl = proxyUrl,
                                insecureTls = insecureTls,
                                forceEngine = engine,
                                cookieId = selectedCookieId,
                                ytdlpExtraArgs = ytdlpExtraArgs,
                            )
                        }
                            .onSuccess { res ->
                                probeRes = res
                                if (customName.isBlank()) customName = res.filename
                                if (res.engine.isNotBlank()) engine = res.engine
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
                            val effectiveEngine = if (engine != "auto") engine else (probeRes?.engine ?: "auto")
                            api.createDownload(
                                baseUrl = node.activeUrl,
                                token = node.token,
                                url = probeRes?.finalUrl?.ifEmpty { urlText } ?: urlText,
                                rootId = selectedRootId,
                                filename = customName,
                                saveSubdir = saveSubdir,
                                useSmartCategory = useSmartCategory,
                                engine = effectiveEngine,
                                selectedVariant = selectedVariant,
                                threads = parsedThreads,
                                speedLimit = parsedSpeedBytes,
                                headers = buildHeadersMap(),
                                proxyUrl = proxyUrl,
                                insecureTls = insecureTls,
                                outputFormat = outputFormat,
                                ytdlpFormat = ytdlpFormat,
                                ytdlpExtraArgs = ytdlpExtraArgs,
                                cookieId = selectedCookieId,
                                duplicatePolicy = duplicatePolicy,
                                maxRetries = parsedRetries,
                                allowSkipBadSegs = when (skipBadSegsMode) {
                                    "enabled" -> true
                                    "disabled" -> false
                                    else -> null
                                },
                                autoStart = !startPaused,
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

        // Collapsible Per-Task Advanced Settings
        Spacer(Modifier.height(DkSpacing.md))
        DkCard(
            containerColor = if (showAdvanced || customAdvancedCount > 0) colors.primaryContainer.copy(alpha = 0.45f) else colors.surfaceContainer,
            contentPadding = PaddingValues(0.dp),
        ) {
            DkRow(
                title = if (customAdvancedCount > 0) "高级设置（已自定义 $customAdvancedCount 项）" else "高级设置",
                summary = "仅作用于本次下载：引擎 / 限速 / 请求头 / Cookie / yt-dlp 参数",
                leadingIcon = Icons.Rounded.Tune,
                trailing = {
                    DkIcon(
                        imageVector = if (showAdvanced) Icons.Rounded.ExpandLess else Icons.Rounded.ExpandMore,
                        tint = colors.onSurfaceVariant,
                    )
                },
                onClick = { showAdvanced = !showAdvanced },
                showArrow = false,
            )
        }

        AnimatedVisibility(
            visible = showAdvanced,
            enter = expandVertically() + fadeIn(),
            exit = shrinkVertically() + fadeOut(),
        ) {
            Column(modifier = Modifier.fillMaxWidth().padding(top = DkSpacing.sm)) {
                if (customAdvancedCount > 0) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.End,
                    ) {
                        DkButton(
                            text = "重置高级参数 ($customAdvancedCount)",
                            variant = DkButtonVariant.Text,
                            onClick = { resetAdvanced() },
                        )
                    }
                }

                // Group 1: Transfer & Engine Controls
                DkCard(containerColor = colors.surfaceContainer) {
                    DkText("1. 基础与传输控制", style = DkTextStyle.Subtitle)
                    Spacer(Modifier.height(DkSpacing.sm))

                    DkText("强制下载引擎", style = DkTextStyle.Caption, color = colors.onSurfaceVariant)
                    Spacer(Modifier.height(DkSpacing.xs))
                    val engineOpts = listOf(
                        "auto" to "自动",
                        "http" to "HTTP",
                        "hls" to "HLS",
                        "dash" to "DASH",
                        "ytdlp" to "yt-dlp",
                    )
                    DkChipGroup(
                        options = engineOpts,
                        selected = engineOpts.firstOrNull { it.first == engine } ?: engineOpts.first(),
                        onSelect = { engine = it.first },
                        label = { it.second },
                    )

                    Spacer(Modifier.height(DkSpacing.sm))
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(DkSpacing.sm),
                    ) {
                        DkFormField(
                            label = "并发线程 (1–32)",
                            value = threadsText,
                            onValueChange = { threadsText = it.filter { ch -> ch.isDigit() } },
                            hint = "留空跟随全局",
                            modifier = Modifier.weight(1f),
                        )
                        DkFormField(
                            label = "限速 (MB/s)",
                            value = speedLimitMbText,
                            onValueChange = { speedLimitMbText = it.filter { ch -> ch.isDigit() || ch == '.' } },
                            hint = "留空不限速",
                            modifier = Modifier.weight(1f),
                        )
                    }

                    Spacer(Modifier.height(DkSpacing.sm))
                    DkText("封装容器（流媒体）", style = DkTextStyle.Caption, color = colors.onSurfaceVariant)
                    Spacer(Modifier.height(DkSpacing.xs))
                    val fmtOpts = listOf("" to "全局", "mp4" to "MP4", "mkv" to "MKV", "ts" to "TS")
                    DkSegmented(
                        options = fmtOpts,
                        selected = fmtOpts.firstOrNull { it.first == outputFormat } ?: fmtOpts.first(),
                        onSelect = { outputFormat = it.first },
                        label = { it.second },
                    )

                    Spacer(Modifier.height(DkSpacing.sm))
                    DkText("同名文件策略", style = DkTextStyle.Caption, color = colors.onSurfaceVariant)
                    Spacer(Modifier.height(DkSpacing.xs))
                    val dupOpts = listOf("" to "全局", "rename" to "重命名", "overwrite" to "覆盖", "skip" to "跳过")
                    DkSegmented(
                        options = dupOpts,
                        selected = dupOpts.firstOrNull { it.first == duplicatePolicy } ?: dupOpts.first(),
                        onSelect = { duplicatePolicy = it.first },
                        label = { it.second },
                    )

                    Spacer(Modifier.height(DkSpacing.sm))
                    DkText("HLS 坏切片容错", style = DkTextStyle.Caption, color = colors.onSurfaceVariant)
                    Spacer(Modifier.height(DkSpacing.xs))
                    val segOpts = listOf("default" to "跟随全局", "enabled" to "允许跳过", "disabled" to "严格校验")
                    DkSegmented(
                        options = segOpts,
                        selected = segOpts.firstOrNull { it.first == skipBadSegsMode } ?: segOpts.first(),
                        onSelect = { skipBadSegsMode = it.first },
                        label = { it.second },
                    )

                    Spacer(Modifier.height(DkSpacing.sm))
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.spacedBy(DkSpacing.sm),
                    ) {
                        DkFormField(
                            label = "最大重试 (1–20)",
                            value = maxRetriesText,
                            onValueChange = { maxRetriesText = it.filter { ch -> ch.isDigit() } },
                            hint = "留空跟随全局",
                            modifier = Modifier.weight(1f),
                        )
                        DkFormField(
                            label = "单独代理 URL",
                            value = proxyUrl,
                            onValueChange = { proxyUrl = it },
                            hint = "http:// 或 socks5://",
                            modifier = Modifier.weight(1.4f),
                        )
                    }
                }

                Spacer(Modifier.height(DkSpacing.sm))
                DkCard(
                    containerColor = colors.surfaceContainer,
                    contentPadding = PaddingValues(0.dp),
                ) {
                    DkSwitchRow(
                        title = "按类型自动建子目录",
                        summary = "留空子目录时按 Videos/Images/Audio 分类",
                        checked = useSmartCategory,
                        onCheckedChange = { useSmartCategory = it },
                    )
                    DkDivider()
                    DkSwitchRow(
                        title = "跳过 TLS 证书校验",
                        summary = "兼容自签证书或特殊代理环境",
                        checked = insecureTls,
                        onCheckedChange = { insecureTls = it },
                    )
                    DkDivider()
                    DkSwitchRow(
                        title = "添加后先暂停",
                        summary = "仅创建任务，稍后手动开始下载",
                        checked = startPaused,
                        onCheckedChange = { startPaused = it },
                    )
                }

                // Group 2: Headers & Cookies
                Spacer(Modifier.height(DkSpacing.sm))
                DkCard(containerColor = colors.surfaceContainer) {
                    DkText("2. 请求头与身份认证", style = DkTextStyle.Subtitle)
                    Spacer(Modifier.height(DkSpacing.sm))

                    DkFormField(
                        label = "Referer",
                        value = headerReferer,
                        onValueChange = { headerReferer = it },
                        hint = "防盗链来源页 URL，如 https://example.com/",
                    )
                    Spacer(Modifier.height(DkSpacing.xs))
                    DkFormField(
                        label = "User-Agent（留空用全局默认）",
                        value = headerUa,
                        onValueChange = { headerUa = it },
                        hint = "Mozilla/5.0 ...",
                    )
                    Spacer(Modifier.height(DkSpacing.xs))
                    DkFormField(
                        label = "Cookie 请求头",
                        value = headerCookie,
                        onValueChange = { headerCookie = it },
                        hint = "k1=v1; k2=v2",
                    )
                    Spacer(Modifier.height(DkSpacing.xs))
                    DkFormField(
                        label = "Authorization",
                        value = headerAuth,
                        onValueChange = { headerAuth = it },
                        hint = "Bearer xxxxx",
                    )
                    Spacer(Modifier.height(DkSpacing.xs))
                    DkText("额外自定义 Header（每行一条 Name: Value）", style = DkTextStyle.Caption, color = colors.onSurfaceVariant)
                    Spacer(Modifier.height(DkSpacing.xs))
                    DkTextArea(
                        value = extraHeadersText,
                        onValueChange = { extraHeadersText = it },
                        placeholder = "Origin: https://example.com\nX-Token: abc123",
                    )

                    Spacer(Modifier.height(DkSpacing.sm))
                    DkText("站点 Cookie 文件（yt-dlp）", style = DkTextStyle.Caption, color = colors.onSurfaceVariant)
                    Spacer(Modifier.height(DkSpacing.xs))
                    val cookieOptions = buildList {
                        add("" to "自动按域名匹配")
                        add("none" to "本次禁用")
                        siteCookies.forEach { c -> add(c.id to "${c.name} (${c.domain})") }
                    }
                    DkChipGroup(
                        options = cookieOptions,
                        selected = cookieOptions.firstOrNull { it.first == selectedCookieId } ?: cookieOptions.first(),
                        onSelect = { selectedCookieId = it.first },
                        label = { it.second },
                    )
                }

                // Group 3: yt-dlp Advanced Parameters
                Spacer(Modifier.height(DkSpacing.sm))
                DkCard(containerColor = colors.surfaceContainer) {
                    DkText("3. yt-dlp 进阶参数", style = DkTextStyle.Subtitle)
                    Spacer(Modifier.height(DkSpacing.sm))

                    DkFormField(
                        label = "自定义格式表达式 (-f)",
                        value = ytdlpFormat,
                        onValueChange = { ytdlpFormat = it },
                        hint = "如 bestvideo[height<=1080]+bestaudio/best",
                    )
                    Spacer(Modifier.height(DkSpacing.xs))
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(DkSpacing.xs)) {
                        listOf(
                            "最高画质" to "bestvideo+bestaudio/best",
                            "1080P" to "bestvideo[height<=1080]+bestaudio/best[height<=1080]",
                            "仅音频" to "bestaudio/best",
                        ).forEach { (label, expr) ->
                            DkFilterChip(
                                text = label,
                                selected = ytdlpFormat == expr,
                                onClick = { ytdlpFormat = expr },
                            )
                        }
                    }

                    Spacer(Modifier.height(DkSpacing.sm))
                    DkFormField(
                        label = "附加 yt-dlp 命令行参数",
                        value = ytdlpExtraArgs,
                        onValueChange = { ytdlpExtraArgs = it },
                        hint = "支持引号；禁止 --exec / -o / -P 等受限参数",
                    )
                    Spacer(Modifier.height(DkSpacing.xs))
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(DkSpacing.xs)) {
                        listOf(
                            "+中文字幕" to "--write-subs --sub-langs \"zh-Hans,zh-Hant,zh,en\" --embed-subs",
                            "+提取MP3" to "-x --audio-format mp3 --audio-quality 0",
                            "+指纹伪装" to "--impersonate chrome",
                        ).forEach { (label, snippet) ->
                            DkFilterChip(
                                text = label,
                                selected = ytdlpExtraArgs.contains(snippet),
                                onClick = {
                                    if (!ytdlpExtraArgs.contains(snippet)) {
                                        ytdlpExtraArgs = if (ytdlpExtraArgs.isBlank()) snippet else "${ytdlpExtraArgs.trim()} $snippet"
                                    }
                                },
                            )
                        }
                    }
                }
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
                FlowRow(
                    horizontalArrangement = Arrangement.spacedBy(DkSpacing.xs),
                    verticalArrangement = Arrangement.spacedBy(DkSpacing.xs),
                    modifier = Modifier.padding(top = DkSpacing.xs),
                ) {
                    DkStatusTag(text = task.engine.uppercase(), color = colors.onSurfaceVariant)
                    DkStatusTag(text = statusLabel, color = statusColor)
                    if (task.cleanedSegments > 0) {
                        DkStatusTag(text = "清洗${task.cleanedSegments}", color = colors.primary)
                    }
                    if (task.speedLimit > 0L) {
                        DkStatusTag(text = "限速${Formatters.speed(task.speedLimit.toDouble())}", color = colors.onSurfaceVariant)
                    }
                    if (task.proxyUrl.isNotEmpty()) {
                        DkStatusTag(text = "代理", color = colors.primary)
                    }
                    if (task.customHeadersCount > 0) {
                        DkStatusTag(text = "${task.customHeadersCount}请求头", color = colors.onSurfaceVariant)
                    }
                    if (task.ytdlpExtraArgs.isNotEmpty()) {
                        DkStatusTag(text = "yt-dlp参数", color = colors.primary)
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
