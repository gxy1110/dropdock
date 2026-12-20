package dev.dropdock.app.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Delete
import androidx.compose.material.icons.rounded.Link
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.RestoreFromTrash
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import dev.daji.designkit.ui.DkButton
import dev.daji.designkit.ui.DkButtonVariant
import dev.daji.designkit.ui.DkCard
import dev.daji.designkit.ui.DkCodeBlock
import dev.daji.designkit.ui.DkDialog
import dev.daji.designkit.ui.DkDropdown
import dev.daji.designkit.ui.DkEmptyState
import dev.daji.designkit.ui.DkFormField
import dev.daji.designkit.ui.DkGroupItem
import dev.daji.designkit.ui.DkIconButton
import dev.daji.designkit.ui.DkLoadingIndicator
import dev.daji.designkit.ui.DkPasswordField
import dev.daji.designkit.ui.DkResultState
import dev.daji.designkit.ui.DkScreen
import dev.daji.designkit.ui.DkSpacing
import dev.daji.designkit.ui.DkStatusTag
import dev.daji.designkit.ui.DkSwitchRow
import dev.daji.designkit.ui.DkText
import dev.daji.designkit.ui.DkTextStyle
import dev.daji.designkit.ui.dkColors
import dev.dropdock.app.R
import dev.dropdock.app.model.ServerNode
import dev.dropdock.app.model.ShareLinkItem
import dev.dropdock.app.model.TrashItem
import dev.dropdock.app.net.DropDockApi
import dev.dropdock.app.util.Formatters
import java.util.UUID
import kotlinx.coroutines.launch

@Composable
fun ServerEditorScreen(
    existing: ServerNode?,
    api: DropDockApi,
    onSave: (ServerNode) -> Unit,
    onDelete: ((String) -> Unit)?,
    onBack: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    var name by remember(existing) { mutableStateOf(existing?.name.orEmpty()) }
    var lanUrl by remember(existing) { mutableStateOf(existing?.lanUrl.orEmpty()) }
    var wanUrl by remember(existing) { mutableStateOf(existing?.wanUrl.orEmpty()) }
    var preferLan by remember(existing) { mutableStateOf(existing?.preferLan ?: true) }
    var serverId by remember(existing) { mutableStateOf(existing?.serverId.orEmpty()) }
    var testing by remember { mutableStateOf(false) }
    var testSuccess by remember { mutableStateOf<Boolean?>(null) }
    var testDetail by remember { mutableStateOf("") }
    var confirmDelete by remember { mutableStateOf(false) }

    DkScreen(
        title = if (existing == null) "添加服务端节点" else "编辑节点",
        onBack = onBack,
        backContentDescription = stringResource(R.string.back),
    ) {
        DkCard {
            DkFormField(
                label = "节点名称",
                value = name,
                onValueChange = { name = it },
                hint = "例如：家里 iStoreOS / 新加坡 VPS",
            )
            Spacer(Modifier.height(DkSpacing.md))
            DkFormField(
                label = "局域网地址（可选，优先内网满速直连）",
                value = lanUrl,
                onValueChange = { lanUrl = it },
                hint = "http://192.168.31.62:9080",
            )
            Spacer(Modifier.height(DkSpacing.md))
            DkFormField(
                label = "公网地址（可选，外网/5G 自动切回）",
                value = wanUrl,
                onValueChange = { wanUrl = it },
                hint = "https://nas.example.com",
            )
            Spacer(Modifier.height(DkSpacing.sm))
            DkSwitchRow(
                title = "内网可达时自动优先局域网",
                summary = "手机回到家里 Wi-Fi 时自动探测并无缝切至 LAN 续传",
                checked = preferLan,
                onCheckedChange = { preferLan = it },
            )
            Spacer(Modifier.height(DkSpacing.md))
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(DkSpacing.sm),
            ) {
                DkButton(
                    text = if (testing) "探测中…" else "测试双地址",
                    variant = DkButtonVariant.Tonal,
                    enabled = !testing && (lanUrl.isNotBlank() || wanUrl.isNotBlank()),
                    onClick = {
                        scope.launch {
                            testing = true
                            testSuccess = null
                            val candidate = ServerNode(
                                id = existing?.id ?: "probe",
                                name = name,
                                lanUrl = lanUrl,
                                wanUrl = wanUrl,
                                serverId = serverId,
                                preferLan = preferLan,
                            )
                            val probe = api.probeNode(candidate)
                            testing = false
                            if (probe.ping != null) {
                                serverId = probe.ping.serverId
                                if (name.isBlank()) name = probe.ping.serverName
                                testSuccess = true
                                testDetail = buildString {
                                    append("节点：${probe.ping.serverName} v${probe.ping.version}\n")
                                    append("LAN: ${if (probe.lanOk) "可达" else "未连接"} · WAN: ${if (probe.wanOk) "可达" else "未连接"}\n")
                                    append("将优先走：${probe.channel.uppercase()} (${probe.activeUrl})")
                                }
                            } else {
                                testSuccess = false
                                testDetail = probe.error ?: "均不可达，请核对地址与端口"
                            }
                        }
                    },
                    modifier = Modifier.weight(1f),
                )
                DkButton(
                    text = "保存节点",
                    enabled = lanUrl.isNotBlank() || wanUrl.isNotBlank(),
                    onClick = {
                        val node = ServerNode(
                            id = existing?.id ?: "node_${UUID.randomUUID().toString().take(8)}",
                            name = name.trim(),
                            lanUrl = lanUrl.trim(),
                            wanUrl = wanUrl.trim(),
                            serverId = serverId,
                            token = existing?.token.orEmpty(),
                            preferLan = preferLan,
                            activeChannel = existing?.activeChannel.orEmpty(),
                            activeUrl = existing?.activeUrl.orEmpty(),
                        )
                        onSave(node)
                    },
                    modifier = Modifier.weight(1f),
                )
            }
        }

        val ok = testSuccess
        if (ok != null) {
            Spacer(Modifier.height(DkSpacing.md))
            DkCard {
                DkResultState(
                    title = if (ok) "双地址连通性探测通过" else "连接探测失败",
                    description = testDetail,
                    success = ok,
                )
            }
        }

        if (existing != null && onDelete != null) {
            Spacer(Modifier.height(DkSpacing.lg))
            DkButton(
                text = "移除此服务端节点",
                variant = DkButtonVariant.Text,
                onClick = { confirmDelete = true },
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }

    DkDialog(
        visible = confirmDelete,
        title = "移除节点",
        message = "确定从本机移除服务端「${existing?.name.orEmpty()}」吗？不会影响服务端上的任何文件。",
        confirmLabel = "移除",
        dismissLabel = "取消",
        onConfirm = {
            confirmDelete = false
            existing?.id?.let { onDelete?.invoke(it) }
        },
        onDismiss = { confirmDelete = false },
    )
}

@Composable
fun NodeLoginScreen(
    node: ServerNode,
    maxSessionHours: Int,
    api: DropDockApi,
    onLoggedIn: (token: String, expiresAt: Long) -> Unit,
    onBack: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    val colors = dkColors()
    var password by remember { mutableStateOf("") }
    val presets = remember(maxSessionHours) {
        val cap = maxSessionHours.coerceAtLeast(1)
        listOf(1 to "1 小时", 6 to "6 小时", 12 to "12 小时", 24 to "24 小时", 168 to "7 天", 720 to "30 天")
            .filter { it.first <= cap }
            .ifEmpty { listOf(cap to "$cap 小时") }
    }
    var selectedTtl by remember(presets) { mutableStateOf(presets.last()) }
    var submitting by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }

    DkScreen(
        title = "登录 ${node.name}",
        onBack = onBack,
        backContentDescription = stringResource(R.string.back),
    ) {
        DkCard {
            DkText(
                text = "当前连接：${node.activeUrl.ifEmpty { node.lanUrl.ifEmpty { node.wanUrl } }}",
                style = DkTextStyle.Caption,
                color = colors.onSurfaceVariant,
            )
            Spacer(Modifier.height(DkSpacing.md))
            DkPasswordField(
                value = password,
                onValueChange = { password = it; error = null },
                label = "管理员密码",
            )
            Spacer(Modifier.height(DkSpacing.md))
            DkDropdown(
                label = "本次登录有效期",
                selected = selectedTtl.second,
                options = presets.map { it.second },
                onSelect = { label ->
                    selectedTtl = presets.firstOrNull { it.second == label } ?: presets.last()
                },
            )
            if (error != null) {
                DkText(
                    text = error.orEmpty(),
                    style = DkTextStyle.Caption,
                    color = colors.error,
                    modifier = Modifier.padding(top = DkSpacing.sm),
                )
            }
            Spacer(Modifier.height(DkSpacing.lg))
            DkButton(
                text = if (submitting) "正在登录…" else "登录并保存会话",
                enabled = password.isNotEmpty() && !submitting,
                onClick = {
                    scope.launch {
                        submitting = true
                        error = null
                        try {
                            val base = node.activeUrl.ifEmpty {
                                api.probeNode(node).activeUrl
                            }
                            if (base.isEmpty()) throw IllegalStateException("服务端当前不可达")
                            val res = api.login(base, password, selectedTtl.first)
                            onLoggedIn(res.token, res.expiresAt)
                        } catch (e: Exception) {
                            error = e.message ?: "登录失败"
                        } finally {
                            submitting = false
                        }
                    }
                },
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
}

@Composable
fun ShareLinksScreen(
    node: ServerNode,
    api: DropDockApi,
    onBack: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    val colors = dkColors()
    var links by remember { mutableStateOf<List<ShareLinkItem>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var revokeTarget by remember { mutableStateOf<ShareLinkItem?>(null) }

    fun reload() {
        scope.launch {
            loading = true
            runCatching {
                links = api.listLinks(node.activeUrl, node.token)
            }
            loading = false
        }
    }

    LaunchedEffect(node.id, node.activeUrl, node.token) { reload() }

    val publicOrigin = node.wanUrl.ifEmpty { node.activeUrl.ifEmpty { node.lanUrl } }.trimEnd('/')

    DkScreen(
        title = "临时收集与分享链接",
        onBack = onBack,
        backContentDescription = stringResource(R.string.back),
        actions = {
            DkIconButton(
                imageVector = Icons.Rounded.Refresh,
                contentDescription = "刷新",
                onClick = ::reload,
                tint = colors.onBackground,
            )
        },
        lazyContent = {
            if (loading && links.isEmpty()) {
                item(key = "loading") { DkLoadingIndicator(Modifier.fillMaxWidth().padding(vertical = DkSpacing.xxl)) }
            } else if (links.isEmpty()) {
                item(key = "empty") {
                    DkCard {
                        DkEmptyState(
                            title = "暂无临时链接",
                            description = "在「文件」页点击任意文件或文件夹的操作菜单即可生成分享下载链接或盲盒收集链接。",
                            icon = Icons.Rounded.Link,
                        )
                    }
                }
            } else {
                itemsIndexed(links, key = { _, l -> l.id }) { _, lnk ->
                    val prefix = if (lnk.type == "collect") "c" else "s"
                    val url = "$publicOrigin/$prefix/${lnk.code}"
                    DkCard(modifier = Modifier.padding(bottom = DkSpacing.md)) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Row(horizontalArrangement = Arrangement.spacedBy(DkSpacing.xs)) {
                                DkStatusTag(
                                    text = if (lnk.type == "collect") "文件收集" else "文件分享",
                                    color = if (lnk.type == "collect") colors.primary else colors.positive,
                                )
                                if (lnk.hasPassword) DkStatusTag(text = "提取码", color = colors.onSurfaceVariant)
                                if (lnk.type == "collect" && !lnk.allowList) {
                                    DkStatusTag(text = "盲盒", color = colors.onSurfaceVariant)
                                }
                            }
                            DkIconButton(
                                imageVector = Icons.Rounded.Delete,
                                contentDescription = "吊销链接",
                                onClick = { revokeTarget = lnk },
                                tint = colors.error,
                            )
                        }
                        DkText(
                            text = "/${lnk.rootId}/${lnk.relPath}".trimEnd('/'),
                            style = DkTextStyle.Subtitle,
                            modifier = Modifier.padding(top = DkSpacing.xs, bottom = DkSpacing.sm),
                        )
                        DkCodeBlock(code = url, codeLabel = "访问地址", copyLabel = "复制")
                        DkText(
                            text = if (lnk.type == "collect") {
                                "已收 ${Formatters.bytes(lnk.usedTotalSize)} · 有效期 ${if (lnk.expiresAt > 0) Formatters.timestamp(lnk.expiresAt) else "永久"}"
                            } else {
                                "已下载 ${lnk.downloadCount} 次 · 有效期 ${if (lnk.expiresAt > 0) Formatters.timestamp(lnk.expiresAt) else "永久"}"
                            },
                            style = DkTextStyle.Caption,
                            color = colors.onSurfaceVariant,
                            modifier = Modifier.padding(top = DkSpacing.xs),
                        )
                    }
                }
            }
        },
    )

    val rev = revokeTarget
    DkDialog(
        visible = rev != null,
        title = "吊销临时链接",
        message = "确定吊销该链接吗？访客将立即无法访问。",
        confirmLabel = "吊销",
        dismissLabel = "取消",
        onConfirm = {
            val id = rev?.id
            revokeTarget = null
            if (id != null) {
                scope.launch {
                    runCatching { api.deleteLink(node.activeUrl, node.token, id) }
                    reload()
                }
            }
        },
        onDismiss = { revokeTarget = null },
    )
}

@Composable
fun TrashScreen(
    node: ServerNode,
    api: DropDockApi,
    onBack: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    val colors = dkColors()
    var items by remember { mutableStateOf<List<TrashItem>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var confirmEmpty by remember { mutableStateOf(false) }

    fun reload() {
        scope.launch {
            loading = true
            runCatching { items = api.listTrash(node.activeUrl, node.token) }
            loading = false
        }
    }

    LaunchedEffect(node.id, node.activeUrl, node.token) { reload() }

    DkScreen(
        title = "回收站",
        onBack = onBack,
        backContentDescription = stringResource(R.string.back),
        actions = {
            if (items.isNotEmpty()) {
                DkIconButton(
                    imageVector = Icons.Rounded.Delete,
                    contentDescription = "清空回收站",
                    onClick = { confirmEmpty = true },
                    tint = colors.error,
                )
            }
            DkIconButton(
                imageVector = Icons.Rounded.Refresh,
                contentDescription = "刷新",
                onClick = ::reload,
                tint = colors.onBackground,
            )
        },
        lazyContent = {
            if (loading && items.isEmpty()) {
                item(key = "loading") { DkLoadingIndicator(Modifier.fillMaxWidth().padding(vertical = DkSpacing.xxl)) }
            } else if (items.isEmpty()) {
                item(key = "empty") {
                    DkCard {
                        DkEmptyState(
                            title = "回收站是空的",
                            description = "在服务端开启同盘回收站时，删除的文件会暂存于此并在到期后自动清理。",
                            icon = Icons.Rounded.Delete,
                        )
                    }
                }
            } else {
                itemsIndexed(items, key = { _, it -> it.id }) { index, item ->
                    DkGroupItem(index = index, count = items.size) {
                        Column(Modifier.fillMaxWidth().padding(horizontal = DkSpacing.lg, vertical = DkSpacing.md)) {
                            DkText(text = item.name, style = DkTextStyle.Subtitle)
                            DkText(
                                text = "原位置 /${item.rootId}/${item.originalPath} · ${Formatters.bytes(item.size)}",
                                style = DkTextStyle.Caption,
                                color = colors.onSurfaceVariant,
                                modifier = Modifier.padding(top = DkSpacing.xxs),
                            )
                            Row(
                                modifier = Modifier.fillMaxWidth().padding(top = DkSpacing.sm),
                                horizontalArrangement = Arrangement.spacedBy(DkSpacing.sm),
                            ) {
                                DkButton(
                                    text = "还原",
                                    variant = DkButtonVariant.Tonal,
                                    leadingIcon = Icons.Rounded.RestoreFromTrash,
                                    onClick = {
                                        scope.launch {
                                            runCatching { api.restoreTrash(node.activeUrl, node.token, listOf(item.id)) }
                                            reload()
                                        }
                                    },
                                    modifier = Modifier.weight(1f),
                                )
                                DkButton(
                                    text = "彻底删除",
                                    variant = DkButtonVariant.Text,
                                    onClick = {
                                        scope.launch {
                                            runCatching { api.purgeTrash(node.activeUrl, node.token, ids = listOf(item.id)) }
                                            reload()
                                        }
                                    },
                                    modifier = Modifier.weight(1f),
                                )
                            }
                        }
                    }
                }
            }
        },
    )

    DkDialog(
        visible = confirmEmpty,
        title = "清空回收站",
        message = "确定彻底删除回收站中的全部 ${items.size} 项吗？此操作不可恢复。",
        confirmLabel = "彻底清空",
        dismissLabel = "取消",
        onConfirm = {
            confirmEmpty = false
            scope.launch {
                runCatching { api.purgeTrash(node.activeUrl, node.token, all = true) }
                reload()
            }
        },
        onDismiss = { confirmEmpty = false },
    )
}
