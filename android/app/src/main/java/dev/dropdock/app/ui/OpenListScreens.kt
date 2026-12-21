package dev.dropdock.app.ui

import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.CloudUpload
import androidx.compose.material.icons.rounded.Delete
import androidx.compose.material.icons.rounded.Folder
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.style.TextOverflow
import dev.daji.designkit.ui.DkBottomSheet
import dev.daji.designkit.ui.DkButton
import dev.daji.designkit.ui.DkButtonVariant
import dev.daji.designkit.ui.DkCard
import dev.daji.designkit.ui.DkChipGroup
import dev.daji.designkit.ui.DkEmptyState
import dev.daji.designkit.ui.DkFormField
import dev.daji.designkit.ui.DkGroupItem
import dev.daji.designkit.ui.DkIconButton
import dev.daji.designkit.ui.DkLoadingIndicator
import dev.daji.designkit.ui.DkPasswordField
import dev.daji.designkit.ui.DkRow
import dev.daji.designkit.ui.DkScreen
import dev.daji.designkit.ui.DkSegmented
import dev.daji.designkit.ui.DkSpacing
import dev.daji.designkit.ui.DkStatusTag
import dev.daji.designkit.ui.DkText
import dev.daji.designkit.ui.DkTextStyle
import dev.daji.designkit.ui.dkColors
import dev.dropdock.app.R
import dev.dropdock.app.model.OpenListPathMappingItem
import dev.dropdock.app.model.OpenListProfileItem
import dev.dropdock.app.model.OpenListRemoteEntryItem
import dev.dropdock.app.model.ServerNode
import dev.dropdock.app.model.StorageRoot
import dev.dropdock.app.net.DropDockApi
import kotlinx.coroutines.launch

@Composable
fun OpenListTransferSheet(
    visible: Boolean,
    onDismiss: () -> Unit,
    node: ServerNode?,
    rootId: String,
    paths: List<String>,
    profiles: List<OpenListProfileItem>,
    api: DropDockApi,
    onSubmitted: (Int) -> Unit,
    onOpenProfileManager: () -> Unit,
) {
    val colors = dkColors()
    val scope = rememberCoroutineScope()
    val enabledProfiles = remember(profiles) { profiles.filter { it.enabled } }

    var selectedProfileId by remember(visible, enabledProfiles) {
        mutableStateOf(enabledProfiles.firstOrNull()?.id.orEmpty())
    }
    val activeProfile = enabledProfiles.firstOrNull { it.id == selectedProfileId }

    var remoteDir by remember(visible, activeProfile?.id) {
        mutableStateOf(activeProfile?.defaultTargetDir?.ifBlank { "/" } ?: "/")
    }
    var transferMode by remember(visible, activeProfile?.id) {
        mutableStateOf(activeProfile?.defaultTransferMode ?: "auto")
    }
    var conflictPolicy by remember(visible, activeProfile?.id) {
        mutableStateOf(activeProfile?.defaultConflictPolicy ?: "skip")
    }
    var localAction by remember(visible, activeProfile?.id) {
        mutableStateOf(activeProfile?.defaultLocalAction ?: "keep")
    }

    var browsing by remember(visible) { mutableStateOf(false) }
    var browseLoading by remember { mutableStateOf(false) }
    var browseDirs by remember { mutableStateOf<List<OpenListRemoteEntryItem>>(emptyList()) }
    var submitting by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }

    fun loadRemoteDirs(path: String, refresh: Boolean = false) {
        val n = node ?: return
        val pid = activeProfile?.id ?: return
        scope.launch {
            browseLoading = true
            error = null
            runCatching { api.browseOpenListRemote(n.activeUrl, n.token, pid, path, refresh) }
                .onSuccess { list -> browseDirs = list.filter { it.isDir } }
                .onFailure { error = it.message ?: "读取远端目录失败" }
            browseLoading = false
        }
    }

    DkBottomSheet(
        visible = visible,
        onDismiss = onDismiss,
        title = "转存到 OpenList 云盘 (${paths.size} 项)",
    ) {
        if (enabledProfiles.isEmpty()) {
            DkText("尚未配置 OpenList 实例，请先添加本地或远程 OpenList。", style = DkTextStyle.Body)
            Spacer(Modifier.height(DkSpacing.md))
            DkButton(
                text = "前往配置 OpenList 实例",
                onClick = {
                    onDismiss()
                    onOpenProfileManager()
                },
                modifier = Modifier.fillMaxWidth(),
            )
        } else {
            if (enabledProfiles.size > 1) {
                DkText("选择 OpenList 实例", style = DkTextStyle.Caption, color = colors.onSurfaceVariant)
                Spacer(Modifier.height(DkSpacing.xs))
                DkChipGroup(
                    options = enabledProfiles,
                    selected = activeProfile ?: enabledProfiles.first(),
                    onSelect = { selectedProfileId = it.id },
                    label = { it.name },
                )
                Spacer(Modifier.height(DkSpacing.sm))
            }

            val mapping = activeProfile?.pathMappings?.firstOrNull { it.rootId == rootId }
            DkText(
                text = if (mapping != null) {
                    "命中本地挂载映射 (${mapping.openListMountPath})：自动优先 /api/fs/copy 复制上传 + 同文件跳过"
                } else {
                    "未配置本地挂载映射：自动使用 PUT 流式上传 + 同文件跳过"
                },
                style = DkTextStyle.Caption,
                color = colors.primary,
            )
            Spacer(Modifier.height(DkSpacing.sm))

            DkFormField(
                label = "云盘目标目录",
                value = remoteDir,
                onValueChange = { remoteDir = it },
                hint = "/阿里云盘/中转",
            )
            Spacer(Modifier.height(DkSpacing.xs))
            Row(horizontalArrangement = Arrangement.spacedBy(DkSpacing.sm)) {
                DkButton(
                    text = if (browsing) "收起目录浏览" else "浏览 OpenList 目录",
                    variant = DkButtonVariant.Tonal,
                    onClick = {
                        browsing = !browsing
                        if (browsing) loadRemoteDirs(remoteDir.ifBlank { "/" }, false)
                    },
                )
                if (browsing && remoteDir != "/") {
                    DkButton(
                        text = "返回上级",
                        variant = DkButtonVariant.Text,
                        onClick = {
                            val parent = remoteDir.trimEnd('/').substringBeforeLast('/', "").ifEmpty { "/" }
                            remoteDir = parent
                            loadRemoteDirs(parent, false)
                        },
                    )
                }
            }

            if (browsing) {
                Spacer(Modifier.height(DkSpacing.xs))
                if (browseLoading) {
                    DkLoadingIndicator(modifier = Modifier.fillMaxWidth().padding(vertical = DkSpacing.md))
                } else {
                    Column(modifier = Modifier.fillMaxWidth()) {
                        browseDirs.take(8).forEach { dir ->
                            val nextPath = if (remoteDir == "/") "/${dir.name}" else "${remoteDir.trimEnd('/')}/${dir.name}"
                            DkRow(
                                title = dir.name,
                                leadingIcon = Icons.Rounded.Folder,
                                onClick = {
                                    remoteDir = nextPath
                                    loadRemoteDirs(nextPath, false)
                                },
                            )
                        }
                        if (browseDirs.isEmpty()) {
                            DkText("当前目录下没有子文件夹", style = DkTextStyle.Caption, color = colors.onSurfaceVariant)
                        }
                    }
                }
            }

            Spacer(Modifier.height(DkSpacing.sm))
            val modeOpts = listOf("auto" to "智能自动", "copy" to "Copy 复制", "put" to "Put 流式")
            DkSegmented(
                options = modeOpts,
                selected = modeOpts.firstOrNull { it.first == transferMode } ?: modeOpts.first(),
                onSelect = { transferMode = it.first },
                label = { it.second },
            )

            Spacer(Modifier.height(DkSpacing.xs))
            val confOpts = listOf("skip" to "冲突跳过", "overwrite" to "覆盖旧文件", "rename" to "自动重命名")
            DkSegmented(
                options = confOpts,
                selected = confOpts.firstOrNull { it.first == conflictPolicy } ?: confOpts.first(),
                onSelect = { conflictPolicy = it.first },
                label = { it.second },
            )

            Spacer(Modifier.height(DkSpacing.xs))
            val actOpts = listOf("keep" to "保留本地", "trash" to "移入回收站", "delete" to "删本地源")
            DkSegmented(
                options = actOpts,
                selected = actOpts.firstOrNull { it.first == localAction } ?: actOpts.first(),
                onSelect = { localAction = it.first },
                label = { it.second },
            )

            if (!error.isNullOrBlank()) {
                Spacer(Modifier.height(DkSpacing.xs))
                DkText(error.orEmpty(), style = DkTextStyle.Caption, color = colors.error)
            }

            Spacer(Modifier.height(DkSpacing.md))
            DkButton(
                text = if (submitting) "提交中…" else "开始转存到 OpenList",
                enabled = !submitting && activeProfile != null && node != null,
                onClick = {
                    val n = node ?: return@DkButton
                    val prof = activeProfile ?: return@DkButton
                    scope.launch {
                        submitting = true
                        error = null
                        runCatching {
                            api.createOpenListJobs(
                                baseUrl = n.activeUrl,
                                token = n.token,
                                profileId = prof.id,
                                rootId = rootId,
                                paths = paths,
                                remoteDir = remoteDir.trim().ifBlank { "/" },
                                transferMode = transferMode,
                                conflictPolicy = conflictPolicy,
                                localAction = localAction,
                            )
                        }.onSuccess { count ->
                            onDismiss()
                            onSubmitted(count)
                        }.onFailure {
                            error = it.message ?: "提交失败"
                        }
                        submitting = false
                    }
                },
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}

@Composable
fun OpenListManagerScreen(
    node: ServerNode,
    roots: List<StorageRoot>,
    api: DropDockApi,
    onBack: () -> Unit,
) {
    val colors = dkColors()
    val context = LocalContext.current
    val scope = rememberCoroutineScope()

    var profiles by remember { mutableStateOf<List<OpenListProfileItem>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var editing by remember { mutableStateOf<OpenListProfileItem?>(null) }
    var showEditor by remember { mutableStateOf(false) }

    // Editor fields
    var name by remember { mutableStateOf("") }
    var baseUrl by remember { mutableStateOf("http://127.0.0.1:5244") }
    var authMode by remember { mutableStateOf("password") }
    var username by remember { mutableStateOf("admin") }
    var password by remember { mutableStateOf("") }
    var staticToken by remember { mutableStateOf("") }
    var defaultDir by remember { mutableStateOf("/") }
    var mappingRoot by remember { mutableStateOf(roots.firstOrNull()?.id ?: "uploads") }
    var mappingPath by remember { mutableStateOf("") }
    var saving by remember { mutableStateOf(false) }

    fun reload() {
        scope.launch {
            loading = true
            runCatching { api.listOpenListProfiles(node.activeUrl, node.token) }
                .onSuccess { profiles = it }
                .onFailure { Toast.makeText(context, it.message, Toast.LENGTH_SHORT).show() }
            loading = false
        }
    }

    LaunchedEffect(node.id) { reload() }

    fun openEditor(prof: OpenListProfileItem?) {
        editing = prof
        name = prof?.name.orEmpty()
        baseUrl = prof?.baseUrl ?: "http://127.0.0.1:5244"
        authMode = prof?.authMode ?: "password"
        username = prof?.username ?: "admin"
        password = ""
        staticToken = ""
        defaultDir = prof?.defaultTargetDir ?: "/"
        val firstMap = prof?.pathMappings?.firstOrNull()
        mappingRoot = firstMap?.rootId ?: (roots.firstOrNull()?.id ?: "uploads")
        mappingPath = firstMap?.openListMountPath.orEmpty()
        showEditor = true
    }

    DkScreen(
        title = "OpenList 云盘实例",
        subtitle = node.name,
        onBack = onBack,
        backContentDescription = stringResource(R.string.back),
        actions = {
            DkIconButton(
                imageVector = Icons.Rounded.Refresh,
                contentDescription = "刷新",
                onClick = { reload() },
                tint = colors.onBackground,
            )
            DkIconButton(
                imageVector = Icons.Rounded.Add,
                contentDescription = "新增实例",
                onClick = { openEditor(null) },
                tint = colors.primary,
            )
        },
        lazyContent = {
            if (loading && profiles.isEmpty()) {
                item(key = "loading") {
                    DkLoadingIndicator(modifier = Modifier.fillMaxWidth().padding(vertical = DkSpacing.xxl))
                }
            } else if (profiles.isEmpty()) {
                item(key = "empty") {
                    DkCard {
                        DkEmptyState(
                            title = "尚未添加 OpenList 实例",
                            description = "配置后支持自动续签 JWT、同机 /api/fs/copy 零流量复制上传与跨机 PUT 流式上传。",
                            icon = Icons.Rounded.CloudUpload,
                        )
                        Spacer(Modifier.height(DkSpacing.md))
                        DkButton(
                            text = "新增 OpenList 实例",
                            onClick = { openEditor(null) },
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                }
            } else {
                itemsIndexed(profiles, key = { _, p -> p.id }) { idx, p ->
                    DkGroupItem(index = idx, count = profiles.size) {
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = DkSpacing.lg, vertical = DkSpacing.md),
                        ) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    DkText(p.name, style = DkTextStyle.Subtitle, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                    DkText(
                                        "${p.baseUrl} · 默认 ${p.defaultTargetDir}",
                                        style = DkTextStyle.Caption,
                                        color = colors.onSurfaceVariant,
                                        fontFamily = FontFamily.Monospace,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis,
                                    )
                                }
                                Spacer(Modifier.width(DkSpacing.xs))
                                val (stLabel, stColor) = when (p.lastStatus) {
                                    "ok" -> "正常" to colors.positive
                                    "auth_error" -> "令牌失效" to colors.error
                                    "error" -> "异常" to colors.error
                                    else -> "未测试" to colors.onSurfaceVariant
                                }
                                DkStatusTag(text = stLabel, color = stColor)
                            }

                            if (p.pathMappings.isNotEmpty()) {
                                Spacer(Modifier.height(DkSpacing.xs))
                                DkText(
                                    text = p.pathMappings.joinToString(" | ") { "[${it.rootId}] ↔ ${it.openListMountPath}" },
                                    style = DkTextStyle.Caption,
                                    color = colors.primary,
                                    fontFamily = FontFamily.Monospace,
                                )
                            }
                            if (p.lastError.isNotEmpty()) {
                                Spacer(Modifier.height(DkSpacing.xxs))
                                DkText(p.lastError, style = DkTextStyle.Caption, color = colors.error)
                            }

                            Spacer(Modifier.height(DkSpacing.sm))
                            Row(horizontalArrangement = Arrangement.spacedBy(DkSpacing.sm)) {
                                DkButton(
                                    text = "测试连接",
                                    variant = DkButtonVariant.Tonal,
                                    onClick = {
                                        scope.launch {
                                            runCatching { api.testOpenListProfile(node.activeUrl, node.token, p.id) }
                                                .onSuccess { msg ->
                                                    Toast.makeText(context, msg, Toast.LENGTH_SHORT).show()
                                                    reload()
                                                }
                                                .onFailure { err ->
                                                    Toast.makeText(context, err.message, Toast.LENGTH_LONG).show()
                                                    reload()
                                                }
                                        }
                                    },
                                )
                                DkButton(
                                    text = "编辑",
                                    variant = DkButtonVariant.Text,
                                    onClick = { openEditor(p) },
                                )
                                DkIconButton(
                                    imageVector = Icons.Rounded.Delete,
                                    contentDescription = "删除",
                                    onClick = {
                                        scope.launch {
                                            runCatching { api.deleteOpenListProfile(node.activeUrl, node.token, p.id) }
                                                .onSuccess { reload() }
                                        }
                                    },
                                    tint = colors.error,
                                )
                            }
                        }
                    }
                }
            }
        },
    )

    DkBottomSheet(
        visible = showEditor,
        onDismiss = { showEditor = false },
        title = if (editing == null) "新增 OpenList 实例" else "编辑 OpenList 实例",
    ) {
        DkFormField(label = "实例名称", value = name, onValueChange = { name = it }, hint = "如 iStoreOS OpenList")
        Spacer(Modifier.height(DkSpacing.xs))
        DkFormField(label = "OpenList 地址", value = baseUrl, onValueChange = { baseUrl = it }, hint = "http://192.168.31.62:5244")
        Spacer(Modifier.height(DkSpacing.xs))

        val authOpts = listOf("password" to "密码自动续签", "static_token" to "2FA 静态令牌")
        DkSegmented(
            options = authOpts,
            selected = authOpts.firstOrNull { it.first == authMode } ?: authOpts.first(),
            onSelect = { authMode = it.first },
            label = { it.second },
        )
        Spacer(Modifier.height(DkSpacing.xs))

        if (authMode == "static_token") {
            DkPasswordField(
                label = if (editing?.hasStaticToken == true) "静态令牌（留空不变）" else "OpenList 静态令牌",
                value = staticToken,
                onValueChange = { staticToken = it },
            )
        } else {
            DkFormField(label = "用户名", value = username, onValueChange = { username = it })
            Spacer(Modifier.height(DkSpacing.xs))
            DkPasswordField(
                label = if (editing?.hasPassword == true) "密码（留空保持不变）" else "密码",
                value = password,
                onValueChange = { password = it },
            )
        }

        Spacer(Modifier.height(DkSpacing.xs))
        DkFormField(label = "默认云盘目录", value = defaultDir, onValueChange = { defaultDir = it }, hint = "/阿里云盘/中转")
        Spacer(Modifier.height(DkSpacing.xs))
        DkFormField(
            label = "本地挂载路径映射（可选，用于 /api/fs/copy）",
            value = mappingPath,
            onValueChange = { mappingPath = it },
            hint = "例如 /local/uploads（对应根目录 $mappingRoot）",
        )
        Spacer(Modifier.height(DkSpacing.md))
        DkButton(
            text = if (saving) "保存中…" else "保存实例",
            enabled = !saving && name.isNotBlank() && baseUrl.isNotBlank(),
            onClick = {
                scope.launch {
                    saving = true
                    val mappings = if (mappingPath.isNotBlank()) {
                        listOf(OpenListPathMappingItem(mappingRoot, mappingPath.trim()))
                    } else emptyList()
                    runCatching {
                        api.saveOpenListProfile(
                            baseUrl = node.activeUrl,
                            token = node.token,
                            existingId = editing?.id,
                            name = name,
                            olBaseUrl = baseUrl,
                            authMode = authMode,
                            username = username,
                            password = password,
                            staticToken = staticToken,
                            defaultTargetDir = defaultDir,
                            defaultTransferMode = editing?.defaultTransferMode ?: "auto",
                            defaultConflictPolicy = editing?.defaultConflictPolicy ?: "skip",
                            defaultLocalAction = editing?.defaultLocalAction ?: "keep",
                            pathMappings = mappings,
                        )
                    }.onSuccess {
                        showEditor = false
                        reload()
                    }.onFailure {
                        Toast.makeText(context, it.message ?: "保存失败", Toast.LENGTH_LONG).show()
                    }
                    saving = false
                }
            },
            modifier = Modifier.fillMaxWidth(),
        )
    }
}
