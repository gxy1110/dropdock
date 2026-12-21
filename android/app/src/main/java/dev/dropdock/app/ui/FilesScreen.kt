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
import androidx.compose.material.icons.rounded.CloudUpload
import androidx.compose.material.icons.rounded.CreateNewFolder
import androidx.compose.material.icons.rounded.Delete
import androidx.compose.material.icons.rounded.Download
import androidx.compose.material.icons.rounded.DriveFileRenameOutline
import androidx.compose.material.icons.rounded.Folder
import androidx.compose.material.icons.rounded.InsertDriveFile
import androidx.compose.material.icons.rounded.Link
import androidx.compose.material.icons.rounded.MoreVert
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Storage
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import dev.daji.designkit.ui.DkBottomSheet
import dev.daji.designkit.ui.DkButton
import dev.daji.designkit.ui.DkButtonVariant
import dev.daji.designkit.ui.DkCard
import dev.daji.designkit.ui.DkChipGroup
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
    onDeleteEntry: (FileEntry) -> Unit,
    onDownloadEntry: (FileEntry) -> Unit,
    onTransferEntryToCloud: (FileEntry) -> Unit,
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
    var deleteConfirmTarget by remember { mutableStateOf<FileEntry?>(null) }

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
                    DkChipGroup(
                        options = roots,
                        selected = roots.firstOrNull { it.id == activeRootId } ?: roots.first(),
                        onSelect = { onSelectRoot(it.id) },
                        label = { "${it.name} (${Formatters.bytes(it.freeBytes)}可用)" },
                        modifier = Modifier.padding(bottom = DkSpacing.sm),
                    )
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
                    DkGroupItem(index = index, count = filtered.size) {
                        DkRow(
                            title = entry.name,
                            summary = if (entry.isDir) {
                                "文件夹 · ${Formatters.timestamp(entry.mtime)}"
                            } else {
                                "${Formatters.bytes(entry.size)} · ${Formatters.timestamp(entry.mtime)}"
                            },
                            leadingIcon = if (entry.isDir) Icons.Rounded.Folder else Icons.Rounded.InsertDriveFile,
                            onClick = {
                                if (entry.isDir) onNavigatePath(entry.path) else actionTarget = entry
                            },
                            trailing = {
                                DkIconButton(
                                    imageVector = Icons.Rounded.MoreVert,
                                    contentDescription = "文件操作",
                                    onClick = { actionTarget = entry },
                                    tint = colors.onSurfaceVariant,
                                )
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
                    title = "下载到手机 Downloads",
                    leadingIcon = Icons.Rounded.Download,
                    onClick = { actionTarget = null; onDownloadEntry(target) },
                )
            }
            DkRow(
                title = "转存到 OpenList 云盘",
                summary = "支持本地挂载 Copy 复制上传、同文件智能跳过与跨机流式上传",
                leadingIcon = Icons.Rounded.CloudUpload,
                onClick = { actionTarget = null; onTransferEntryToCloud(target) },
            )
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
                    deleteConfirmTarget = target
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
    val del = deleteConfirmTarget
    DkDialog(
        visible = del != null,
        title = "确认删除",
        message = "确定删除「${del?.name.orEmpty()}」吗？若服务端已开启回收站将移入 .trash，同时自动移除关联的临时链接。",
        confirmLabel = "删除",
        dismissLabel = "取消",
        onConfirm = {
            val cur = del
            deleteConfirmTarget = null
            if (cur != null) onDeleteEntry(cur)
        },
        onDismiss = { deleteConfirmTarget = null },
    )
}
