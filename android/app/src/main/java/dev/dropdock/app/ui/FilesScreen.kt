package dev.dropdock.app.ui

import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Checklist
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.CloudUpload
import androidx.compose.material.icons.rounded.Code
import androidx.compose.material.icons.rounded.CreateNewFolder
import androidx.compose.material.icons.rounded.Delete
import androidx.compose.material.icons.rounded.Description
import androidx.compose.material.icons.rounded.Download
import androidx.compose.material.icons.rounded.DriveFileRenameOutline
import androidx.compose.material.icons.rounded.Folder
import androidx.compose.material.icons.rounded.FolderZip
import androidx.compose.material.icons.rounded.Image
import androidx.compose.material.icons.rounded.InsertDriveFile
import androidx.compose.material.icons.rounded.Link
import androidx.compose.material.icons.rounded.MoreVert
import androidx.compose.material.icons.rounded.Movie
import androidx.compose.material.icons.rounded.MusicNote
import androidx.compose.material.icons.rounded.PictureAsPdf
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.SelectAll
import androidx.compose.material.icons.rounded.Send
import androidx.compose.material.icons.rounded.Storage
import androidx.compose.material.icons.rounded.Visibility
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import dev.daji.designkit.ui.DkBottomSheet
import dev.daji.designkit.ui.DkButton
import dev.daji.designkit.ui.DkButtonVariant
import dev.daji.designkit.ui.DkCard
import dev.daji.designkit.ui.DkCheckbox
import dev.daji.designkit.ui.DkChromeState
import dev.daji.designkit.ui.DkDialog
import dev.daji.designkit.ui.DkEmptyState
import dev.daji.designkit.ui.DkErrorState
import dev.daji.designkit.ui.DkFilterChip
import dev.daji.designkit.ui.DkFormField
import dev.daji.designkit.ui.DkGroupItem
import dev.daji.designkit.ui.DkIconButton
import dev.daji.designkit.ui.DkLoadingIndicator
import dev.daji.designkit.ui.DkMenu
import dev.daji.designkit.ui.DkRow
import dev.daji.designkit.ui.DkScreen
import dev.daji.designkit.ui.DkSearchBar
import dev.daji.designkit.ui.DkSegmented
import dev.daji.designkit.ui.DkSpacing
import dev.daji.designkit.ui.DkStatusTag
import dev.daji.designkit.ui.DkText
import dev.daji.designkit.ui.DkTextStyle
import dev.daji.designkit.ui.dkColors
import dev.dropdock.app.R
import dev.dropdock.app.model.FileEntry
import dev.dropdock.app.model.ServerNode
import dev.dropdock.app.model.StorageRoot
import dev.dropdock.app.util.Formatters

private fun fileEntryIcon(entry: FileEntry): ImageVector {
    if (entry.isDir) return Icons.Rounded.Folder
    val ext = entry.name.substringAfterLast('.', "").lowercase()
    return when (ext) {
        "jpg", "jpeg", "png", "gif", "webp", "svg", "bmp", "heic", "heif", "avif" -> Icons.Rounded.Image
        "mp4", "m4v", "mkv", "mov", "webm", "avi", "ts", "flv", "wmv", "3gp" -> Icons.Rounded.Movie
        "mp3", "m4a", "aac", "flac", "ogg", "opus", "wav", "wma" -> Icons.Rounded.MusicNote
        "pdf" -> Icons.Rounded.PictureAsPdf
        "md", "txt", "log", "doc", "docx", "csv" -> Icons.Rounded.Description
        "json", "yaml", "yml", "toml", "xml", "go", "kt", "java", "ts", "tsx", "js", "py", "rs", "sh", "sql", "html", "css" -> Icons.Rounded.Code
        "zip", "rar", "7z", "tar", "gz", "xz", "bz2" -> Icons.Rounded.FolderZip
        else -> Icons.Rounded.InsertDriveFile
    }
}

private fun compactBytes(bytes: Long): String {
    if (bytes <= 0L) return "0B"
    val gb = bytes / (1024.0 * 1024.0 * 1024.0)
    if (gb >= 1.0) return String.format("%.0fG", gb)
    val mb = bytes / (1024.0 * 1024.0)
    return String.format("%.0fM", mb)
}

@Composable
fun FilesScreen(
    nodes: List<ServerNode>,
    activeNode: ServerNode?,
    roots: List<StorageRoot>,
    activeRootId: String,
    currentPath: String,
    entries: List<FileEntry>,
    query: String,
    loading: Boolean,
    error: String?,
    needsLogin: Boolean,
    listState: LazyListState,
    chromeState: DkChromeState?,
    onQueryChange: (String) -> Unit,
    onSelectNode: (ServerNode) -> Unit,
    onSelectRoot: (String) -> Unit,
    onNavigatePath: (String) -> Unit,
    onRefresh: () -> Unit,
    onUploadFilesHere: () -> Unit,
    onUploadFolderHere: () -> Unit,
    onCreateFolder: (String) -> Unit,
    onRenameEntry: (FileEntry, String) -> Unit,
    onDeleteEntries: (List<String>) -> Unit,
    onDownloadEntry: (FileEntry) -> Unit,
    onPreviewEntry: (FileEntry, List<FileEntry>) -> Unit,
    onTransferEntriesToCloud: (List<String>) -> Unit,
    onPushEntriesToTG: (List<String>) -> Unit,
    onCreateLinkForEntry: (relPath: String, isDir: Boolean, type: String) -> Unit,
    onOpenLogin: () -> Unit,
    onOpenAddNode: () -> Unit,
    onOpenTrash: () -> Unit,
    onOpenLinks: () -> Unit,
) {
    val colors = dkColors()
    var menuOpen by remember { mutableStateOf(false) }
    var showNodeSheet by remember { mutableStateOf(false) }
    var actionTarget by remember { mutableStateOf<FileEntry?>(null) }
    var showMkdirSheet by remember { mutableStateOf(false) }
    var mkdirName by remember { mutableStateOf("") }
    var renameTarget by remember { mutableStateOf<FileEntry?>(null) }
    var renameText by remember { mutableStateOf("") }
    var deleteConfirmPaths by remember { mutableStateOf<Pair<String, List<String>>?>(null) }
    var selectionMode by remember(activeRootId, currentPath) { mutableStateOf(false) }
    var selectedPaths by remember(activeRootId, currentPath) { mutableStateOf(setOf<String>()) }

    val filtered = remember(entries, query) {
        val term = query.trim()
        if (term.isEmpty()) entries else entries.filter { it.name.contains(term, ignoreCase = true) }
    }

    DkScreen(
        title = activeNode?.name ?: "文件",
        subtitle = if (activeNode != null && activeRootId.isNotEmpty()) {
            "/$activeRootId/$currentPath".trimEnd('/')
        } else null,
        listState = listState,
        chromeState = chromeState,
        actions = {
            if (activeNode != null) {
                if (selectionMode) {
                    DkIconButton(
                        imageVector = Icons.Rounded.SelectAll,
                        contentDescription = "全选/取消全选",
                        onClick = {
                            selectedPaths = if (selectedPaths.size == filtered.size) emptySet()
                            else filtered.map { it.path }.toSet()
                        },
                        tint = colors.primary,
                    )
                    DkIconButton(
                        imageVector = Icons.Rounded.Close,
                        contentDescription = "退出多选",
                        onClick = {
                            selectionMode = false
                            selectedPaths = emptySet()
                        },
                        tint = colors.onBackground,
                    )
                } else {
                    if (filtered.isNotEmpty()) {
                        DkIconButton(
                            imageVector = Icons.Rounded.Checklist,
                            contentDescription = "多选批量操作",
                            onClick = {
                                selectionMode = true
                                selectedPaths = emptySet()
                            },
                            tint = colors.onBackground,
                        )
                    }
                    DkIconButton(
                        imageVector = Icons.Rounded.Storage,
                        contentDescription = "切换服务端节点",
                        onClick = { showNodeSheet = true },
                        tint = colors.onBackground,
                    )
                    DkIconButton(
                        imageVector = Icons.Rounded.Refresh,
                        contentDescription = "刷新目录",
                        onClick = onRefresh,
                        tint = colors.onBackground,
                    )
                    Box {
                        DkIconButton(
                            imageVector = Icons.Rounded.MoreVert,
                            contentDescription = "更多操作",
                            onClick = { menuOpen = true },
                            tint = colors.onBackground,
                        )
                        DkMenu(expanded = menuOpen, onDismiss = { menuOpen = false }) {
                            DkRow(
                                title = "上传文件到此目录",
                                leadingIcon = Icons.Rounded.CloudUpload,
                                onClick = { menuOpen = false; onUploadFilesHere() },
                            )
                            DkRow(
                                title = "上传文件夹到此目录",
                                leadingIcon = Icons.Rounded.Folder,
                                onClick = { menuOpen = false; onUploadFolderHere() },
                            )
                            DkRow(
                                title = "新建文件夹",
                                leadingIcon = Icons.Rounded.CreateNewFolder,
                                onClick = { menuOpen = false; mkdirName = ""; showMkdirSheet = true },
                            )
                            DkRow(
                                title = "生成此目录收集链接",
                                leadingIcon = Icons.Rounded.Link,
                                onClick = { menuOpen = false; onCreateLinkForEntry(currentPath, true, "collect") },
                            )
                            DkRow(
                                title = "管理临时链接",
                                leadingIcon = Icons.Rounded.Link,
                                onClick = { menuOpen = false; onOpenLinks() },
                            )
                            DkRow(
                                title = "打开回收站",
                                leadingIcon = Icons.Rounded.Delete,
                                onClick = { menuOpen = false; onOpenTrash() },
                            )
                        }
                    }
                }
            }
        },
        lazyContent = lazy@{
            if (activeNode == null) {
                item(key = "no_node") {
                    DkCard {
                        DkEmptyState(
                            title = "尚未连接服务端",
                            description = "添加你的 VPS 或 iStoreOS 节点（支持配置 LAN + WAN 双地址）后即可浏览目录并上传文件。",
                            icon = Icons.Rounded.Storage,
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
                        DkText(
                            text = "需要管理员登录",
                            style = DkTextStyle.Title,
                            color = colors.onPrimaryContainer,
                        )
                        DkText(
                            text = "当前节点尚未登录，或容器重启/会话已过期，请重新输入管理员密码。",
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

            if (roots.size > 1) {
                item(key = "roots") {
                    val curRoot = roots.firstOrNull { it.id == activeRootId } ?: roots.first()
                    if (roots.size == 2) {
                        DkSegmented(
                            options = roots,
                            selected = curRoot,
                            onSelect = { onSelectRoot(it.id) },
                            label = { "${it.name} · ${compactBytes(it.freeBytes)}" },
                            modifier = Modifier.padding(bottom = DkSpacing.sm),
                        )
                    } else {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .horizontalScroll(rememberScrollState())
                                .padding(bottom = DkSpacing.sm),
                            horizontalArrangement = Arrangement.spacedBy(DkSpacing.xs),
                        ) {
                            roots.forEach { rt ->
                                DkFilterChip(
                                    text = "${rt.name} · ${compactBytes(rt.freeBytes)}",
                                    selected = rt.id == curRoot.id,
                                    onClick = { onSelectRoot(rt.id) },
                                    singleChoice = true,
                                )
                            }
                        }
                    }
                }
            }

            if (selectionMode) {
                item(key = "batch_bar") {
                    DkCard(
                        containerColor = colors.primaryContainer,
                        modifier = Modifier.padding(bottom = DkSpacing.sm),
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            DkText(
                                text = "已选择 ${selectedPaths.size} 项",
                                style = DkTextStyle.Subtitle,
                                color = colors.onPrimaryContainer,
                            )
                            Row(horizontalArrangement = Arrangement.spacedBy(DkSpacing.xs)) {
                                DkButton(
                                    text = "推 TG",
                                    variant = DkButtonVariant.Primary,
                                    enabled = selectedPaths.isNotEmpty(),
                                    onClick = {
                                        val picked = selectedPaths.toList()
                                        selectionMode = false
                                        selectedPaths = emptySet()
                                        onPushEntriesToTG(picked)
                                    },
                                )
                                DkButton(
                                    text = "转存",
                                    variant = DkButtonVariant.Tonal,
                                    enabled = selectedPaths.isNotEmpty(),
                                    onClick = {
                                        val picked = selectedPaths.toList()
                                        selectionMode = false
                                        selectedPaths = emptySet()
                                        onTransferEntriesToCloud(picked)
                                    },
                                )
                                DkIconButton(
                                    imageVector = Icons.Rounded.Delete,
                                    contentDescription = "批量删除",
                                    onClick = {
                                        if (selectedPaths.isNotEmpty()) {
                                            val picked = selectedPaths.toList()
                                            deleteConfirmPaths = "选中的 ${picked.size} 项" to picked
                                        }
                                    },
                                    tint = colors.error,
                                )
                            }
                        }
                    }
                }
            }

            if (currentPath.isNotEmpty()) {
                item(key = "breadcrumbs") {
                    val segments = currentPath.split("/")
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .horizontalScroll(rememberScrollState())
                            .padding(bottom = DkSpacing.sm),
                        horizontalArrangement = Arrangement.spacedBy(DkSpacing.xs),
                    ) {
                        DkFilterChip(
                            text = "根目录",
                            selected = false,
                            onClick = { onNavigatePath("") },
                        )
                        segments.forEachIndexed { idx, seg ->
                            val target = segments.take(idx + 1).joinToString("/")
                            DkFilterChip(
                                text = seg,
                                selected = idx == segments.lastIndex,
                                onClick = { onNavigatePath(target) },
                            )
                        }
                    }
                }
            }

            item(key = "search") {
                DkSearchBar(
                    value = query,
                    onValueChange = { next ->
                        onQueryChange(next)
                        listState.requestScrollToItem(0)
                    },
                    placeholder = stringResource(R.string.search_files_hint),
                    clearContentDescription = stringResource(R.string.clear),
                    modifier = Modifier.padding(bottom = DkSpacing.md),
                )
            }

            if (loading && entries.isEmpty()) {
                item(key = "loading") {
                    DkLoadingIndicator(modifier = Modifier.fillMaxWidth().padding(vertical = DkSpacing.xxl))
                }
            } else if (error != null) {
                item(key = "error") {
                    DkErrorState(
                        title = "加载目录失败",
                        description = error,
                        retryLabel = "重试并重新探测网络",
                        onRetry = onRefresh,
                    )
                }
            } else if (filtered.isEmpty()) {
                item(key = "empty") {
                    DkCard {
                        DkEmptyState(
                            title = if (query.isBlank()) "当前目录为空" else "未找到匹配文件",
                            description = if (query.isBlank()) {
                                "点击下方按钮即可直接上传大文件或整个文件夹到此目录。"
                            } else {
                                "清除搜索词可恢复完整目录列表。"
                            },
                            icon = Icons.Rounded.Folder,
                        )
                        if (query.isBlank()) {
                            Spacer(Modifier.height(DkSpacing.md))
                            DkButton(
                                text = "上传文件到此目录",
                                onClick = onUploadFilesHere,
                                modifier = Modifier.fillMaxWidth(),
                            )
                        }
                    }
                }
            } else {
                itemsIndexed(filtered, key = { _, e -> "entry:${e.path}" }) { index, entry ->
                    val isChecked = entry.path in selectedPaths
                    DkGroupItem(index = index, count = filtered.size) {
                        DkRow(
                            title = entry.name,
                            summary = if (entry.isDir) {
                                "文件夹 · ${Formatters.timestamp(entry.mtime)}"
                            } else {
                                "${Formatters.bytes(entry.size)} · ${Formatters.timestamp(entry.mtime)}"
                            },
                            leadingIcon = fileEntryIcon(entry),
                            onClick = {
                                if (selectionMode) {
                                    selectedPaths = if (isChecked) selectedPaths - entry.path else selectedPaths + entry.path
                                } else if (entry.isDir) {
                                    onNavigatePath(entry.path)
                                } else {
                                    onPreviewEntry(entry, filtered)
                                }
                            },
                            trailing = {
                                if (selectionMode) {
                                    DkCheckbox(
                                        checked = isChecked,
                                        onCheckedChange = { checked ->
                                            selectedPaths = if (checked) selectedPaths + entry.path else selectedPaths - entry.path
                                        },
                                        label = entry.name,
                                    )
                                } else {
                                    DkIconButton(
                                        imageVector = Icons.Rounded.MoreVert,
                                        contentDescription = "文件操作",
                                        onClick = { actionTarget = entry },
                                        tint = colors.onSurfaceVariant,
                                    )
                                }
                            },
                        )
                    }
                }
            }
        },
    )

    // Node Switcher Sheet
    DkBottomSheet(
        visible = showNodeSheet,
        onDismiss = { showNodeSheet = false },
        title = "切换服务端节点",
    ) {
        nodes.forEach { n ->
            DkRow(
                title = n.name,
                summary = listOfNotNull(
                    n.lanUrl.takeIf { it.isNotEmpty() }?.let { "LAN: $it" },
                    n.wanUrl.takeIf { it.isNotEmpty() }?.let { "WAN: $it" },
                ).joinToString("\n"),
                trailing = {
                    val tagText = when (n.activeChannel) {
                        "lan" -> "LAN"
                        "wan" -> "WAN"
                        else -> if (n.id == activeNode?.id) "当前" else ""
                    }
                    if (tagText.isNotEmpty()) {
                        DkStatusTag(
                            text = tagText,
                            color = if (n.activeChannel == "lan") colors.positive else colors.primary,
                        )
                    }
                },
                onClick = {
                    showNodeSheet = false
                    onSelectNode(n)
                },
            )
        }
        Spacer(Modifier.height(DkSpacing.sm))
        DkButton(
            text = "添加新服务端节点",
            variant = DkButtonVariant.Tonal,
            onClick = {
                showNodeSheet = false
                onOpenAddNode()
            },
            modifier = Modifier.fillMaxWidth(),
        )
    }

    // File / Folder Action Sheet
    val target = actionTarget
    DkBottomSheet(
        visible = target != null,
        onDismiss = { actionTarget = null },
        title = target?.name.orEmpty(),
    ) {
        if (target != null) {
            if (!target.isDir) {
                DkRow(
                    title = "在线预览",
                    summary = "支持图片缩放、视频/音频原生硬解与转流、PDF、文本与 Markdown",
                    leadingIcon = Icons.Rounded.Visibility,
                    onClick = { actionTarget = null; onPreviewEntry(target, filtered) },
                )
            }
            DkRow(
                title = "推送到 Telegram 群组",
                summary = "自动 3 级智能转码、补齐视频封面/真实时长与 VBR 安全分段",
                leadingIcon = Icons.Rounded.Send,
                onClick = { actionTarget = null; onPushEntriesToTG(listOf(target.path)) },
            )
            DkRow(
                title = "转存到 OpenList 云盘",
                summary = "支持本地挂载 Copy 复制上传、同文件智能跳过与跨机流式上传",
                leadingIcon = Icons.Rounded.CloudUpload,
                onClick = { actionTarget = null; onTransferEntriesToCloud(listOf(target.path)) },
            )
            if (!target.isDir) {
                DkRow(
                    title = "下载到手机 Downloads",
                    leadingIcon = Icons.Rounded.Download,
                    onClick = { actionTarget = null; onDownloadEntry(target) },
                )
            }
            DkRow(
                title = "生成分享下载链接",
                leadingIcon = Icons.Rounded.Link,
                onClick = { actionTarget = null; onCreateLinkForEntry(target.path, target.isDir, "share") },
            )
            if (target.isDir) {
                DkRow(
                    title = "生成盲盒收集上传链接",
                    leadingIcon = Icons.Rounded.CloudUpload,
                    onClick = { actionTarget = null; onCreateLinkForEntry(target.path, true, "collect") },
                )
            }
            DkRow(
                title = "重命名（自动同步关联链接）",
                leadingIcon = Icons.Rounded.DriveFileRenameOutline,
                onClick = {
                    actionTarget = null
                    renameTarget = target
                    renameText = target.name
                },
            )
            DkRow(
                title = "删除（默认移入同盘回收站）",
                leadingIcon = Icons.Rounded.Delete,
                onClick = {
                    actionTarget = null
                    deleteConfirmPaths = target.name to listOf(target.path)
                },
            )
        }
    }

    // Create Folder Sheet (using DkBottomSheet because DkDialog only accepts plain message string — noted in DesignKit feedback!)
    DkBottomSheet(
        visible = showMkdirSheet,
        onDismiss = { showMkdirSheet = false },
        title = "新建文件夹",
    ) {
        DkFormField(
            label = "文件夹名称",
            value = mkdirName,
            onValueChange = { mkdirName = it },
            hint = "支持多级路径如 Photos/2026",
        )
        Spacer(Modifier.height(DkSpacing.md))
        DkButton(
            text = "创建",
            enabled = mkdirName.isNotBlank(),
            onClick = {
                val n = mkdirName.trim()
                showMkdirSheet = false
                onCreateFolder(n)
            },
            modifier = Modifier.fillMaxWidth(),
        )
    }

    // Rename Sheet
    val rt = renameTarget
    DkBottomSheet(
        visible = rt != null,
        onDismiss = { renameTarget = null },
        title = "重命名",
    ) {
        DkFormField(
            label = "新名称",
            value = renameText,
            onValueChange = { renameText = it },
        )
        Spacer(Modifier.height(DkSpacing.md))
        DkButton(
            text = "保存名称",
            enabled = renameText.isNotBlank() && rt != null,
            onClick = {
                val cur = rt ?: return@DkButton
                val n = renameText.trim()
                renameTarget = null
                onRenameEntry(cur, n)
            },
            modifier = Modifier.fillMaxWidth(),
        )
    }

    // Delete Confirmation Dialog
    val del = deleteConfirmPaths
    DkDialog(
        visible = del != null,
        title = "确认删除",
        message = "确定删除「${del?.first.orEmpty()}」吗？若服务端已开启回收站将移入 .trash，同时自动移除关联的临时链接。",
        confirmLabel = "删除",
        dismissLabel = "取消",
        onConfirm = {
            val cur = del
            deleteConfirmPaths = null
            selectionMode = false
            selectedPaths = emptySet()
            if (cur != null) onDeleteEntries(cur.second)
        },
        onDismiss = { deleteConfirmPaths = null },
    )
}
