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
import androidx.compose.material.icons.rounded.Delete
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Send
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
import dev.daji.designkit.ui.DkScreen
import dev.daji.designkit.ui.DkSegmented
import dev.daji.designkit.ui.DkSpacing
import dev.daji.designkit.ui.DkStatusTag
import dev.daji.designkit.ui.DkSwitchRow
import dev.daji.designkit.ui.DkText
import dev.daji.designkit.ui.DkTextStyle
import dev.daji.designkit.ui.dkColors
import dev.dropdock.app.R
import dev.dropdock.app.model.ServerNode
import dev.dropdock.app.model.TGPathMappingItem
import dev.dropdock.app.model.TGProfileItem
import dev.dropdock.app.net.DropDockApi
import kotlinx.coroutines.launch

@Composable
fun TelegramPushSheet(
    visible: Boolean,
    onDismiss: () -> Unit,
    node: ServerNode?,
    rootId: String,
    paths: List<String>,
    profiles: List<TGProfileItem>,
    api: DropDockApi,
    onSubmitted: (Int) -> Unit,
    onOpenProfileManager: () -> Unit,
) {
    val colors = dkColors()
    val scope = rememberCoroutineScope()
    val enabledProfiles = remember(profiles) { profiles.filter { it.enabled } }

    var selectedProfileId by remember(visible, enabledProfiles) {
        mutableStateOf((enabledProfiles.firstOrNull { it.isDefault } ?: enabledProfiles.firstOrNull())?.id.orEmpty())
    }
    val activeProfile = enabledProfiles.firstOrNull { it.id == selectedProfileId }

    var threadIdText by remember(visible, activeProfile?.id) {
        mutableStateOf(activeProfile?.messageThreadId?.takeIf { it > 0 }?.toString().orEmpty())
    }
    var caption by remember(visible) { mutableStateOf("") }
    var localAction by remember(visible, activeProfile?.id) {
        mutableStateOf(activeProfile?.defaultLocalAction ?: "keep")
    }
    var forcePush by remember(visible) { mutableStateOf(false) }
    var submitting by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }

    DkBottomSheet(
        visible = visible,
        onDismiss = onDismiss,
        title = "推送到 Telegram 群组 (${paths.size} 项)",
    ) {
        if (enabledProfiles.isEmpty()) {
            DkText("尚未配置 Telegram 推送目标，请先添加 Bot Token 与群组 Chat ID。", style = DkTextStyle.Body)
            Spacer(Modifier.height(DkSpacing.md))
            DkButton(
                text = "前往配置 Telegram 推送",
                onClick = {
                    onDismiss()
                    onOpenProfileManager()
                },
                modifier = Modifier.fillMaxWidth(),
            )
        } else {
            if (enabledProfiles.size > 1) {
                DkText("选择推送群组 / 频道", style = DkTextStyle.Caption, color = colors.onSurfaceVariant)
                Spacer(Modifier.height(DkSpacing.xs))
                DkChipGroup(
                    options = enabledProfiles,
                    selected = activeProfile ?: enabledProfiles.first(),
                    onSelect = { selectedProfileId = it.id },
                    label = { it.name },
                )
                Spacer(Modifier.height(DkSpacing.sm))
            }

            if (activeProfile != null) {
                DkText(
                    text = "目标 ${activeProfile.chatId} · 单段上限 ${activeProfile.maxSegmentMb}MB · 自动补齐封面与真实时长",
                    style = DkTextStyle.Caption,
                    color = colors.primary,
                )
                Spacer(Modifier.height(DkSpacing.sm))
            }

            DkFormField(
                label = "Topic 话题 ID（可选覆盖，留空为主群）",
                value = threadIdText,
                onValueChange = { threadIdText = it },
                hint = "如 12",
            )
            Spacer(Modifier.height(DkSpacing.xs))
            DkFormField(
                label = "自定义说明文案（留空按模板）",
                value = caption,
                onValueChange = { caption = it },
                hint = activeProfile?.captionTemplate ?: "{name}",
            )
            Spacer(Modifier.height(DkSpacing.sm))

            val actOpts = listOf("keep" to "保留本地", "trash" to "移入回收站", "delete" to "删本地源")
            DkSegmented(
                options = actOpts,
                selected = actOpts.firstOrNull { it.first == localAction } ?: actOpts.first(),
                onSelect = { localAction = it.first },
                label = { it.second },
            )
            Spacer(Modifier.height(DkSpacing.xs))
            DkSwitchRow(
                title = "忽略去重历史，强制重新推送",
                checked = forcePush,
                onCheckedChange = { forcePush = it },
            )

            if (!error.isNullOrBlank()) {
                Spacer(Modifier.height(DkSpacing.xs))
                DkText(error.orEmpty(), style = DkTextStyle.Caption, color = colors.error)
            }

            Spacer(Modifier.height(DkSpacing.md))
            DkButton(
                text = if (submitting) "提交中…" else "立即推送到 Telegram",
                enabled = !submitting && activeProfile != null && node != null,
                onClick = {
                    val n = node ?: return@DkButton
                    val prof = activeProfile ?: return@DkButton
                    scope.launch {
                        submitting = true
                        error = null
                        runCatching {
                            api.createTGJobs(
                                baseUrl = n.activeUrl,
                                token = n.token,
                                profileId = prof.id,
                                rootId = rootId,
                                paths = paths,
                                messageThreadId = threadIdText.trim().toLongOrNull(),
                                caption = caption,
                                localAction = localAction,
                                forcePush = forcePush,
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
fun TelegramManagerScreen(
    node: ServerNode,
    api: DropDockApi,
    onBack: () -> Unit,
) {
    val colors = dkColors()
    val context = LocalContext.current
    val scope = rememberCoroutineScope()

    var profiles by remember { mutableStateOf<List<TGProfileItem>>(emptyList()) }
    var loading by remember { mutableStateOf(true) }
    var editing by remember { mutableStateOf<TGProfileItem?>(null) }
    var showEditor by remember { mutableStateOf(false) }

    // Editor fields
    var name by remember { mutableStateOf("") }
    var botToken by remember { mutableStateOf("") }
    var apiBase by remember { mutableStateOf("http://host.docker.internal:8081") }
    var chatId by remember { mutableStateOf("") }
    var threadIdText by remember { mutableStateOf("") }
    var localPathEnabled by remember { mutableStateOf(true) }
    var maxSegText by remember { mutableStateOf("1800") }
    var transcodeMode by remember { mutableStateOf("smart") }
    var imageDualSend by remember { mutableStateOf(true) }
    var dedupEnabled by remember { mutableStateOf(true) }
    var silentSend by remember { mutableStateOf(false) }
    var isDefault by remember { mutableStateOf(false) }
    var saving by remember { mutableStateOf(false) }

    fun reload() {
        scope.launch {
            loading = true
            runCatching { api.listTGProfiles(node.activeUrl, node.token) }
                .onSuccess { profiles = it }
                .onFailure { Toast.makeText(context, it.message, Toast.LENGTH_SHORT).show() }
            loading = false
        }
    }

    LaunchedEffect(node.id) { reload() }

    fun openEditor(prof: TGProfileItem?) {
        editing = prof
        name = prof?.name.orEmpty()
        botToken = ""
        apiBase = prof?.apiBase ?: "http://host.docker.internal:8081"
        chatId = prof?.chatId.orEmpty()
        threadIdText = prof?.messageThreadId?.takeIf { it > 0 }?.toString().orEmpty()
        localPathEnabled = prof?.localPathEnabled ?: true
        maxSegText = (prof?.maxSegmentMb ?: 1800).toString()
        transcodeMode = prof?.transcodeMode ?: "smart"
        imageDualSend = prof?.imageDualSend ?: true
        dedupEnabled = prof?.dedupEnabled ?: true
        silentSend = prof?.silentSend ?: false
        isDefault = prof?.isDefault ?: profiles.isEmpty()
        showEditor = true
    }

    DkScreen(
        title = "Telegram 推送管理",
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
                contentDescription = "新增推送目标",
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
                            title = "尚未添加 Telegram 推送目标",
                            description = "配置 Bot Token 与群组 Chat ID 后，支持本地 2GB 零拷贝推送、智能 3 级转码及自动封面与真实时长。",
                            icon = Icons.Rounded.Send,
                        )
                        Spacer(Modifier.height(DkSpacing.md))
                        DkButton(
                            text = "新增 Telegram 目标",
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
                                        "${p.chatId}${if (p.messageThreadId > 0) " #${p.messageThreadId}" else ""} · ${p.apiBase}",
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
                                    "error" -> "异常" to colors.error
                                    else -> "未测试" to colors.onSurfaceVariant
                                }
                                DkStatusTag(text = stLabel, color = stColor)
                            }

                            Spacer(Modifier.height(DkSpacing.xs))
                            DkText(
                                text = "${if (p.localPathEnabled) "--local 零拷贝" else "流式上传"} · ≤${p.maxSegmentMb}MB · ${if (p.isDefault) "默认目标" else "可选目标"}",
                                style = DkTextStyle.Caption,
                                color = colors.primary,
                            )
                            if (p.lastError.isNotEmpty()) {
                                Spacer(Modifier.height(DkSpacing.xxs))
                                DkText(p.lastError, style = DkTextStyle.Caption, color = colors.error)
                            }

                            Spacer(Modifier.height(DkSpacing.sm))
                            Row(horizontalArrangement = Arrangement.spacedBy(DkSpacing.sm)) {
                                DkButton(
                                    text = "测试连通",
                                    variant = DkButtonVariant.Tonal,
                                    onClick = {
                                        scope.launch {
                                            runCatching { api.testTGProfile(node.activeUrl, node.token, p.id) }
                                                .onSuccess { msg ->
                                                    Toast.makeText(context, msg, Toast.LENGTH_LONG).show()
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
                                            runCatching { api.deleteTGProfile(node.activeUrl, node.token, p.id) }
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
        title = if (editing == null) "新增 Telegram 目标" else "编辑 Telegram 目标",
    ) {
        DkFormField(label = "配置名称", value = name, onValueChange = { name = it }, hint = "如 主资源群")
        Spacer(Modifier.height(DkSpacing.xs))
        DkPasswordField(
            label = if (editing?.hasBotToken == true) "Bot Token（留空不变）" else "Bot Token",
            value = botToken,
            onValueChange = { botToken = it },
        )
        Spacer(Modifier.height(DkSpacing.xs))
        DkFormField(label = "群组 / 频道 Chat ID", value = chatId, onValueChange = { chatId = it }, hint = "-1003906757195")
        Spacer(Modifier.height(DkSpacing.xs))
        DkFormField(label = "Topic 话题 ID（可选，0 为主群）", value = threadIdText, onValueChange = { threadIdText = it })
        Spacer(Modifier.height(DkSpacing.xs))
        DkFormField(
            label = "Bot API 地址",
            value = apiBase,
            onValueChange = { apiBase = it },
            hint = "http://host.docker.internal:8081",
        )
        Spacer(Modifier.height(DkSpacing.xs))
        Row(horizontalArrangement = Arrangement.spacedBy(DkSpacing.xs)) {
            DkButton(
                text = "本地 :8081",
                variant = DkButtonVariant.Tonal,
                onClick = {
                    apiBase = "http://host.docker.internal:8081"
                    localPathEnabled = true
                    maxSegText = "1800"
                },
            )
            DkButton(
                text = "官方 API",
                variant = DkButtonVariant.Tonal,
                onClick = {
                    apiBase = "https://api.telegram.org"
                    localPathEnabled = false
                    maxSegText = "45"
                },
            )
        }
        Spacer(Modifier.height(DkSpacing.xs))
        DkFormField(label = "单段上限 (MB)", value = maxSegText, onValueChange = { maxSegText = it })
        Spacer(Modifier.height(DkSpacing.sm))

        val transOpts = listOf("smart" to "智能3级", "remux_only" to "仅换壳", "none" to "原样直传")
        DkSegmented(
            options = transOpts,
            selected = transOpts.firstOrNull { it.first == transcodeMode } ?: transOpts.first(),
            onSelect = { transcodeMode = it.first },
            label = { it.second },
        )
        Spacer(Modifier.height(DkSpacing.xs))
        DkSwitchRow(title = "启用 Local Bot API 零拷贝 (--local)", checked = localPathEnabled, onCheckedChange = { localPathEnabled = it })
        DkSwitchRow(title = "大图预览 + 原图文档双发", checked = imageDualSend, onCheckedChange = { imageDualSend = it })
        DkSwitchRow(title = "同群同文件去重跳过", checked = dedupEnabled, onCheckedChange = { dedupEnabled = it })
        DkSwitchRow(title = "设为默认推送目标", checked = isDefault, onCheckedChange = { isDefault = it })
        DkSwitchRow(title = "静默推送（无通知声）", checked = silentSend, onCheckedChange = { silentSend = it })

        Spacer(Modifier.height(DkSpacing.md))
        DkButton(
            text = if (saving) "保存中…" else "保存推送目标",
            enabled = !saving && name.isNotBlank() && chatId.isNotBlank() && (editing != null || botToken.isNotBlank()),
            onClick = {
                scope.launch {
                    saving = true
                    val defaultMaps = if (localPathEnabled) {
                        editing?.localPathMaps?.takeIf { it.isNotEmpty() } ?: listOf(
                            TGPathMappingItem("/data", "/data"),
                            TGPathMappingItem("/app/temp", "/app/temp"),
                        )
                    } else emptyList()
                    runCatching {
                        api.saveTGProfile(
                            baseUrl = node.activeUrl,
                            token = node.token,
                            existingId = editing?.id,
                            name = name,
                            botToken = botToken,
                            apiBase = apiBase,
                            chatId = chatId,
                            messageThreadId = threadIdText.trim().toLongOrNull() ?: 0L,
                            localPathEnabled = localPathEnabled,
                            localPathMaps = defaultMaps,
                            maxSegmentMb = maxSegText.trim().toIntOrNull() ?: 1800,
                            transcodeMode = transcodeMode,
                            imageDualSend = imageDualSend,
                            dedupEnabled = dedupEnabled,
                            silentSend = silentSend,
                            isDefault = isDefault,
                            defaultLocalAction = editing?.defaultLocalAction ?: "keep",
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
