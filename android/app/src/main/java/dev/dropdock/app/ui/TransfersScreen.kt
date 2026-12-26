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
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.rounded.CloudUpload
import androidx.compose.material.icons.rounded.Folder
import androidx.compose.material.icons.rounded.InsertDriveFile
import androidx.compose.material.icons.rounded.Pause
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Refresh
import androidx.compose.material.icons.rounded.Send
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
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
import dev.daji.designkit.ui.DkChromeState
import dev.daji.designkit.ui.DkEmptyState
import dev.daji.designkit.ui.DkGroupItem
import dev.daji.designkit.ui.DkIconButton
import dev.daji.designkit.ui.DkProgressBar
import dev.daji.designkit.ui.DkRow
import dev.daji.designkit.ui.DkScreen
import dev.daji.designkit.ui.DkSpacing
import dev.daji.designkit.ui.DkStatusTag
import dev.daji.designkit.ui.DkTabRow
import dev.daji.designkit.ui.DkText
import dev.daji.designkit.ui.DkTextStyle
import dev.daji.designkit.ui.dkColors
import dev.dropdock.app.model.OpenListJobItem
import dev.dropdock.app.model.ServerNode
import dev.dropdock.app.model.TGJobItem
import dev.dropdock.app.model.TransferStatus
import dev.dropdock.app.model.TransferTask
import dev.dropdock.app.util.Formatters

@Composable
fun TransfersScreen(
    tasks: List<TransferTask>,
    cloudJobs: List<OpenListJobItem>,
    tgJobs: List<TGJobItem>,
    requestedSubTab: Int?,
    onConsumeSubTab: () -> Unit,
    activeNode: ServerNode?,
    listState: LazyListState,
    chromeState: DkChromeState?,
    onPickFiles: () -> Unit,
    onPickFolder: () -> Unit,
    onPause: (String) -> Unit,
    onResume: (String) -> Unit,
    onCancel: (String) -> Unit,
    onPauseAll: () -> Unit,
    onResumeAll: () -> Unit,
    onClearCompleted: () -> Unit,
    onRefreshCloudJobs: () -> Unit,
    onRetryCloudJob: (String) -> Unit,
    onCancelCloudJob: (String) -> Unit,
    onDeleteCloudJob: (String) -> Unit,
    onClearCloudJobs: () -> Unit,
    onRefreshTGJobs: () -> Unit,
    onRetryTGJob: (String) -> Unit,
    onCancelTGJob: (String) -> Unit,
    onDeleteTGJob: (String) -> Unit,
    onClearTGJobs: () -> Unit,
    onAddNode: () -> Unit,
) {
    val colors = dkColors()
    var subTab by rememberSaveable { mutableIntStateOf(0) }
    var showUploadSheet by remember { mutableStateOf(false) }

    LaunchedEffect(requestedSubTab) {
        if (requestedSubTab != null) {
            subTab = requestedSubTab
            onConsumeSubTab()
        }
    }

    val ongoing = remember(tasks) { tasks.filter { it.status != TransferStatus.COMPLETED } }
    val completed = remember(tasks) { tasks.filter { it.status == TransferStatus.COMPLETED } }
    val visibleList = if (subTab == 0) ongoing else completed

    val activeRunning = remember(ongoing) { ongoing.filter { it.isActive } }
    val totalSpeed = remember(activeRunning) {
        activeRunning.filter { it.status == TransferStatus.UPLOADING }.sumOf { it.speedBps }
    }

    DkScreen(
        title = "传输",
        subtitle = activeNode?.let {
            val ch = when (it.activeChannel) {
                "lan" -> "LAN 内网直连"
                "wan" -> "WAN 公网"
                else -> "未探测"
            }
            "${it.name} · $ch"
        } ?: "尚未添加服务端节点",
        listState = listState,
        chromeState = chromeState,
        actions = {
            if (activeRunning.isNotEmpty()) {
                DkIconButton(
                    imageVector = Icons.Rounded.Pause,
                    contentDescription = "全部暂停",
                    onClick = onPauseAll,
                    tint = colors.onBackground,
                )
            } else if (ongoing.any { it.status == TransferStatus.PAUSED || it.status == TransferStatus.ERROR }) {
                DkIconButton(
                    imageVector = Icons.Rounded.PlayArrow,
                    contentDescription = "全部继续",
                    onClick = onResumeAll,
                    tint = colors.primary,
                )
            }
            DkIconButton(
                imageVector = Icons.Rounded.Add,
                contentDescription = "发起上传",
                onClick = {
                    if (activeNode == null) onAddNode() else showUploadSheet = true
                },
                tint = colors.onBackground,
            )
        },
        lazyContent = {
            if (activeRunning.isNotEmpty()) {
                item(key = "summary_card") {
                    val channelTag = activeRunning.firstOrNull { it.channel.isNotEmpty() }?.channel
                    DkCard(
                        containerColor = colors.primaryContainer,
                        modifier = Modifier.padding(bottom = DkSpacing.md),
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            DkText(
                                text = "后台前台服务保活中 · ${activeRunning.size} 项",
                                style = DkTextStyle.Subtitle,
                                color = colors.onPrimaryContainer,
                            )
                            if (!channelTag.isNullOrEmpty()) {
                                DkStatusTag(
                                    text = if (channelTag == "lan") "LAN" else "WAN",
                                    color = if (channelTag == "lan") colors.positive else colors.primary,
                                )
                            }
                        }
                        Spacer(Modifier.height(DkSpacing.xs))
                        DkText(
                            text = Formatters.speed(totalSpeed),
                            style = DkTextStyle.Headline,
                            color = colors.onPrimaryContainer,
                            fontFamily = FontFamily.Monospace,
                        )
                        DkText(
                            text = "息屏或切后台时将持续按偏移流式上传，断网或切回 Wi-Fi 后自动续传",
                            style = DkTextStyle.Caption,
                            color = colors.onPrimaryContainer,
                            modifier = Modifier.padding(top = DkSpacing.xs),
                        )
                    }
                }
            }

            item(key = "subtabs") {
                Column(modifier = Modifier.padding(bottom = DkSpacing.md)) {
                    DkTabRow(
                        tabs = listOf(
                            "上传 (${ongoing.size})",
                            "完成 (${completed.size})",
                            "云盘 (${cloudJobs.size})",
                            "TG (${tgJobs.size})",
                        ),
                        selectedIndex = subTab,
                        onSelect = {
                            subTab = it
                            if (it == 2) onRefreshCloudJobs()
                            else if (it == 3) onRefreshTGJobs()
                        },
                    )
                    if (subTab == 1 && completed.isNotEmpty()) {
                        Row(
                            modifier = Modifier.fillMaxWidth().padding(top = DkSpacing.sm),
                            horizontalArrangement = Arrangement.End,
                        ) {
                            DkButton(
                                text = "清空已完成记录",
                                variant = DkButtonVariant.Text,
                                onClick = onClearCompleted,
                            )
                        }
                    } else if (subTab == 2) {
                        Row(
                            modifier = Modifier.fillMaxWidth().padding(top = DkSpacing.sm),
                            horizontalArrangement = Arrangement.End,
                        ) {
                            DkButton(
                                text = "刷新",
                                variant = DkButtonVariant.Text,
                                onClick = onRefreshCloudJobs,
                            )
                            if (cloudJobs.isNotEmpty()) {
                                DkButton(
                                    text = "清理已完成/跳过",
                                    variant = DkButtonVariant.Text,
                                    onClick = onClearCloudJobs,
                                )
                            }
                        }
                    } else if (subTab == 3) {
                        Row(
                            modifier = Modifier.fillMaxWidth().padding(top = DkSpacing.sm),
                            horizontalArrangement = Arrangement.End,
                        ) {
                            DkButton(
                                text = "刷新",
                                variant = DkButtonVariant.Text,
                                onClick = onRefreshTGJobs,
                            )
                            if (tgJobs.isNotEmpty()) {
                                DkButton(
                                    text = "清理已完成/跳过",
                                    variant = DkButtonVariant.Text,
                                    onClick = onClearTGJobs,
                                )
                            }
                        }
                    }
                }
            }

            if (subTab == 3) {
                if (tgJobs.isEmpty()) {
                    item(key = "empty_tg") {
                        DkCard {
                            DkEmptyState(
                                title = "暂无 Telegram 推送记录",
                                description = "在「文件」或「下载」页点击推送到 TG，即可查看转码、分段与发送进度。",
                                icon = Icons.Rounded.Send,
                            )
                        }
                    }
                } else {
                    itemsIndexed(tgJobs, key = { _, j -> "tg:${j.id}" }) { index, job ->
                        DkGroupItem(index = index, count = tgJobs.size) {
                            TGJobRow(
                                job = job,
                                onRetry = { onRetryTGJob(job.id) },
                                onCancel = { onCancelTGJob(job.id) },
                                onDelete = { onDeleteTGJob(job.id) },
                            )
                        }
                    }
                }
            } else if (subTab == 2) {
                if (cloudJobs.isEmpty()) {
                    item(key = "empty_cloud") {
                        DkCard {
                            DkEmptyState(
                                title = "暂无 OpenList 云盘转存记录",
                                description = "在「文件」或「下载」页点击转存到 OpenList，即可实时查看 Copy/Put 进度与同文件跳过结果。",
                                icon = Icons.Rounded.CloudUpload,
                            )
                        }
                    }
                } else {
                    itemsIndexed(cloudJobs, key = { _, j -> "cloud:${j.id}" }) { index, job ->
                        DkGroupItem(index = index, count = cloudJobs.size) {
                            CloudJobRow(
                                job = job,
                                onRetry = { onRetryCloudJob(job.id) },
                                onCancel = { onCancelCloudJob(job.id) },
                                onDelete = { onDeleteCloudJob(job.id) },
                            )
                        }
                    }
                }
            } else if (visibleList.isEmpty()) {
                item(key = "empty") {
                    DkCard {
                        DkEmptyState(
                            title = if (subTab == 0) "暂无进行中的传输" else "暂无已完成记录",
                            description = if (activeNode == null) {
                                "先添加一个 DropDock 服务端节点（支持 iStoreOS / VPS 双地址），即可开始大文件断点续传。"
                            } else {
                                "支持选择多个大文件、整个文件夹，或从手机相册/文件管理器直接“分享到 DropDock”。"
                            },
                            icon = Icons.Rounded.CloudUpload,
                        )
                        Spacer(Modifier.height(DkSpacing.md))
                        DkButton(
                            text = if (activeNode == null) "添加服务端节点" else "选择文件 / 文件夹上传",
                            onClick = { if (activeNode == null) onAddNode() else showUploadSheet = true },
                            modifier = Modifier.fillMaxWidth(),
                        )
                    }
                }
            } else {
                itemsIndexed(visibleList, key = { _, item -> "task:${item.localId}" }) { index, task ->
                    DkGroupItem(index = index, count = visibleList.size) {
                        TransferTaskRow(
                            task = task,
                            onPause = { onPause(task.localId) },
                            onResume = { onResume(task.localId) },
                            onCancel = { onCancel(task.localId) },
                        )
                    }
                }
            }
        },
    )

    DkBottomSheet(
        visible = showUploadSheet,
        onDismiss = { showUploadSheet = false },
        title = "上传到当前服务端",
    ) {
        DkRow(
            title = "选择文件（支持多选）",
            summary = "直接按偏移流式读取 content:// 文件，不占用手机临时缓存",
            leadingIcon = Icons.Rounded.InsertDriveFile,
            onClick = {
                showUploadSheet = false
                onPickFiles()
            },
        )
        DkRow(
            title = "选择整个文件夹",
            summary = "通过系统目录授权递归上传并保留完整子目录结构",
            leadingIcon = Icons.Rounded.Folder,
            onClick = {
                showUploadSheet = false
                onPickFolder()
            },
        )
    }
}

@Composable
private fun TransferTaskRow(
    task: TransferTask,
    onPause: () -> Unit,
    onResume: () -> Unit,
    onCancel: () -> Unit,
) {
    val colors = dkColors()
    val progress = if (task.fileSize > 0L) {
        (task.uploadedBytes.toFloat() / task.fileSize.toFloat()).coerceIn(0f, 1f)
    } else if (task.status == TransferStatus.COMPLETED) {
        1f
    } else {
        0f
    }

    val statusText = when (task.status) {
        TransferStatus.QUEUED -> "排队等待中"
        TransferStatus.HASHING -> "计算 50ms 抽样指纹…"
        TransferStatus.UPLOADING -> "${Formatters.speed(task.speedBps)} · 剩余 ${Formatters.eta(task.etaSec)}"
        TransferStatus.PAUSED -> "已暂停（服务端保留断点）"
        TransferStatus.WAITING_WIFI -> "已挂起：等待 Wi-Fi 恢复"
        TransferStatus.WAITING_NETWORK -> "网络中断，恢复后自动续传…"
        TransferStatus.FINALIZING -> "原子重命名落盘中…"
        TransferStatus.COMPLETED -> if (task.skipped) "同名已跳过" else "上传完成（逐片 SHA-256 校验通过）"
        TransferStatus.ERROR -> task.error ?: "上传失败"
    }

    val statusColor = when (task.status) {
        TransferStatus.COMPLETED -> colors.positive
        TransferStatus.ERROR -> colors.error
        TransferStatus.UPLOADING, TransferStatus.HASHING, TransferStatus.FINALIZING -> colors.primary
        else -> colors.onSurfaceVariant
    }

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
                DkText(
                    text = task.filename,
                    style = DkTextStyle.Subtitle,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                Row(
                    horizontalArrangement = Arrangement.spacedBy(DkSpacing.xs),
                    verticalAlignment = Alignment.CenterVertically,
                    modifier = Modifier.padding(top = DkSpacing.xs),
                ) {
                    if (task.resumed) {
                        DkStatusTag(text = "秒续传", color = colors.positive)
                    }
                    if (task.channel == "lan") {
                        DkStatusTag(text = "LAN", color = colors.positive)
                    } else if (task.channel == "wan") {
                        DkStatusTag(text = "WAN", color = colors.primary)
                    }
                    DkText(
                        text = "/${task.rootId}/${task.targetDir}".trimEnd('/'),
                        style = DkTextStyle.Caption,
                        color = colors.onSurfaceVariant,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }

            Spacer(Modifier.width(DkSpacing.xs))

            if (task.isActive) {
                DkIconButton(
                    imageVector = Icons.Rounded.Pause,
                    contentDescription = "暂停任务",
                    onClick = onPause,
                    tint = colors.onSurfaceVariant,
                )
            } else if (task.status == TransferStatus.PAUSED || task.status == TransferStatus.ERROR) {
                DkIconButton(
                    imageVector = if (task.status == TransferStatus.ERROR) Icons.Rounded.Refresh else Icons.Rounded.PlayArrow,
                    contentDescription = "继续任务",
                    onClick = onResume,
                    tint = colors.primary,
                )
            }
            DkIconButton(
                imageVector = Icons.Rounded.Close,
                contentDescription = "移除任务",
                onClick = onCancel,
                tint = colors.onSurfaceVariant,
            )
        }

        Spacer(Modifier.height(DkSpacing.sm))

        DkProgressBar(
            progress = if (task.status == TransferStatus.HASHING || task.status == TransferStatus.FINALIZING) null else progress,
            modifier = Modifier.fillMaxWidth(),
        )

        Spacer(Modifier.height(DkSpacing.xs))

        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            DkText(
                text = statusText,
                style = DkTextStyle.Caption,
                color = statusColor,
                maxLines = 2,
                modifier = Modifier.weight(1f),
            )
            Spacer(Modifier.width(DkSpacing.sm))
            DkText(
                text = "${Formatters.bytes(task.uploadedBytes)} / ${Formatters.bytes(task.fileSize)}",
                style = DkTextStyle.Caption,
                color = colors.onSurfaceVariant,
                fontFamily = FontFamily.Monospace,
            )
        }
    }
}

@Composable
private fun CloudJobRow(
    job: OpenListJobItem,
    onRetry: () -> Unit,
    onCancel: () -> Unit,
    onDelete: () -> Unit,
) {
    val colors = dkColors()
    val pct = (job.progress / 100.0).toFloat().coerceIn(0f, 1f)
    val (stLabel, stColor) = when (job.status) {
        "completed" -> "已转存" to colors.positive
        "skipped" -> "同文件跳过" to colors.positive
        "failed" -> "失败" to colors.error
        "polling" -> "OpenList 处理中" to colors.primary
        "uploading" -> "上传中" to colors.primary
        "checking" -> "判重中" to colors.primary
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
                    text = job.remoteName,
                    style = DkTextStyle.Subtitle,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                Row(
                    horizontalArrangement = Arrangement.spacedBy(DkSpacing.xs),
                    verticalAlignment = Alignment.CenterVertically,
                    modifier = Modifier.padding(top = DkSpacing.xs),
                ) {
                    DkStatusTag(text = stLabel, color = stColor)
                    DkStatusTag(
                        text = if (job.transferMode == "copy") "COPY" else if (job.transferMode == "put") "PUT" else "AUTO",
                        color = colors.onSurfaceVariant,
                    )
                }
            }
            Spacer(Modifier.width(DkSpacing.xs))
            if (job.status == "failed" || job.status == "canceled") {
                DkIconButton(Icons.Rounded.Refresh, "重试", onClick = onRetry, tint = colors.primary)
            }
            if (job.isActive) {
                DkIconButton(Icons.Rounded.Close, "取消", onClick = onCancel, tint = colors.onSurfaceVariant)
            } else {
                DkIconButton(Icons.Rounded.Close, "移除记录", onClick = onDelete, tint = colors.onSurfaceVariant)
            }
        }

        Spacer(Modifier.height(DkSpacing.sm))
        DkProgressBar(
            progress = if (job.status == "checking") null else pct,
            modifier = Modifier.fillMaxWidth(),
        )
        Spacer(Modifier.height(DkSpacing.xs))

        val desc = when {
            job.errorMessage.isNotEmpty() -> job.errorMessage
            job.skipReason.isNotEmpty() -> job.skipReason
            job.statusMessage.isNotEmpty() -> job.statusMessage
            else -> "${job.profileName}: ${job.remoteDir}"
        }
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            DkText(
                text = desc,
                style = DkTextStyle.Caption,
                color = if (job.errorMessage.isNotEmpty()) colors.error else colors.onSurfaceVariant,
                maxLines = 2,
                modifier = Modifier.weight(1f),
            )
            if (job.fileSize > 0) {
                Spacer(Modifier.width(DkSpacing.sm))
                DkText(
                    text = Formatters.bytes(job.fileSize),
                    style = DkTextStyle.Caption,
                    color = colors.onSurfaceVariant,
                    fontFamily = FontFamily.Monospace,
                )
            }
        }
    }
}

@Composable
private fun TGJobRow(
    job: TGJobItem,
    onRetry: () -> Unit,
    onCancel: () -> Unit,
    onDelete: () -> Unit,
) {
    val colors = dkColors()
    val pct = (job.progress / 100.0).toFloat().coerceIn(0f, 1f)
    val (stLabel, stColor) = when (job.status) {
        "completed" -> "已推送" to colors.positive
        "skipped" -> "同群跳过" to colors.positive
        "failed" -> "失败" to colors.error
        "transcoding" -> "转码中" to colors.primary
        "splitting" -> "分段中" to colors.primary
        "uploading" -> "推送中" to colors.primary
        "probing" -> "探测中" to colors.primary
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
                    text = job.sourceName,
                    style = DkTextStyle.Subtitle,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
                Row(
                    horizontalArrangement = Arrangement.spacedBy(DkSpacing.xs),
                    verticalAlignment = Alignment.CenterVertically,
                    modifier = Modifier.padding(top = DkSpacing.xs),
                ) {
                    DkStatusTag(text = stLabel, color = stColor)
                    if (job.totalParts > 1) {
                        DkStatusTag(text = "${job.sentParts}/${job.totalParts}", color = colors.onSurfaceVariant)
                    }
                    if (job.profileName.isNotEmpty()) {
                        DkText(
                            text = job.profileName,
                            style = DkTextStyle.Caption,
                            color = colors.onSurfaceVariant,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                        )
                    }
                }
            }
            Spacer(Modifier.width(DkSpacing.xs))
            if (job.status == "failed" || job.status == "canceled") {
                DkIconButton(Icons.Rounded.Refresh, "重试", onClick = onRetry, tint = colors.primary)
            }
            if (job.isActive) {
                DkIconButton(Icons.Rounded.Close, "取消", onClick = onCancel, tint = colors.onSurfaceVariant)
            } else {
                DkIconButton(Icons.Rounded.Close, "移除记录", onClick = onDelete, tint = colors.onSurfaceVariant)
            }
        }

        Spacer(Modifier.height(DkSpacing.sm))
        DkProgressBar(
            progress = if (job.status == "probing" || job.status == "transcoding") null else pct,
            modifier = Modifier.fillMaxWidth(),
        )
        Spacer(Modifier.height(DkSpacing.xs))

        val desc = when {
            job.errorMessage.isNotEmpty() -> job.errorMessage
            job.skipReason.isNotEmpty() -> job.skipReason
            job.stageMessage.isNotEmpty() -> job.stageMessage
            else -> job.chatId
        }
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            DkText(
                text = desc,
                style = DkTextStyle.Caption,
                color = if (job.errorMessage.isNotEmpty()) colors.error else colors.onSurfaceVariant,
                maxLines = 2,
                modifier = Modifier.weight(1f),
            )
            if (job.fileSize > 0) {
                Spacer(Modifier.width(DkSpacing.sm))
                val right = if (job.speedBps > 0) Formatters.speed(job.speedBps.toDouble()) else Formatters.bytes(job.fileSize)
                DkText(
                    text = right,
                    style = DkTextStyle.Caption,
                    color = colors.onSurfaceVariant,
                    fontFamily = FontFamily.Monospace,
                )
            }
        }
    }
}
