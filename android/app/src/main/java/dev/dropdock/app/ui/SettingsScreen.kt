package dev.dropdock.app.ui

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Add
import androidx.compose.material.icons.rounded.CloudUpload
import androidx.compose.material.icons.rounded.Delete
import androidx.compose.material.icons.rounded.Link
import androidx.compose.material.icons.rounded.Send
import androidx.compose.material.icons.rounded.Storage
import androidx.compose.material.icons.rounded.Wifi
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import dev.daji.designkit.core.theme.DkColorMode
import dev.daji.designkit.core.theme.DkUiMode
import dev.daji.designkit.ui.DkArrowRow
import dev.daji.designkit.ui.DkChromeState
import dev.daji.designkit.ui.DkColorPicker
import dev.daji.designkit.ui.DkDropdown
import dev.daji.designkit.ui.DkGroupItem
import dev.daji.designkit.ui.DkRow
import dev.daji.designkit.ui.DkScreen
import dev.daji.designkit.ui.DkSection
import dev.daji.designkit.ui.DkSegmented
import dev.daji.designkit.ui.DkSlider
import dev.daji.designkit.ui.DkSpacing
import dev.daji.designkit.ui.DkStatusTag
import dev.daji.designkit.ui.DkSwitchRow
import dev.daji.designkit.ui.DkText
import dev.daji.designkit.ui.DkTextStyle
import dev.daji.designkit.ui.dkColors
import dev.dropdock.app.model.AppearancePrefs
import dev.dropdock.app.model.ConflictPolicy
import dev.dropdock.app.model.ServerNode
import dev.dropdock.app.model.TransferPrefs
import kotlin.math.roundToInt

private val SPEED_LIMIT_OPTIONS = listOf(
    0 to "不限速",
    2 to "2 MB/s",
    5 to "5 MB/s",
    10 to "10 MB/s",
    20 to "20 MB/s",
    50 to "50 MB/s",
)

private val COLOR_MODE_OPTIONS = listOf(
    DkColorMode.SYSTEM to "跟随系统",
    DkColorMode.LIGHT to "浅色",
    DkColorMode.DARK to "深色",
    DkColorMode.MONET_SYSTEM to "壁纸动态色（系统）",
    DkColorMode.DARK_AMOLED to "深色 AMOLED",
)

@Composable
fun SettingsScreen(
    nodes: List<ServerNode>,
    activeNodeId: String,
    transferPrefs: TransferPrefs,
    appearance: AppearancePrefs,
    listState: LazyListState,
    chromeState: DkChromeState?,
    onEditNode: (ServerNode?) -> Unit,
    onOpenOpenList: () -> Unit,
    onOpenTelegram: () -> Unit,
    onOpenLinks: () -> Unit,
    onOpenTrash: () -> Unit,
    onUpdateTransferPrefs: ((TransferPrefs) -> TransferPrefs) -> Unit,
    onUpdateAppearance: ((AppearancePrefs) -> AppearancePrefs) -> Unit,
) {
    val colors = dkColors()
    var sliderVal by remember(transferPrefs.concurrency) {
        mutableFloatStateOf(transferPrefs.concurrency.toFloat())
    }

    DkScreen(
        title = "设置",
        listState = listState,
        chromeState = chromeState,
    ) {
        // Section 1: Server Nodes & Remote Management
        DkSection(title = "服务端节点与管理") {
            val totalRows = nodes.size + 5
            Column {
                nodes.forEachIndexed { idx, node ->
                    DkGroupItem(index = idx, count = totalRows) {
                        DkRow(
                            title = node.name,
                            summary = listOfNotNull(
                                node.lanUrl.takeIf { it.isNotEmpty() }?.let { "LAN: $it" },
                                node.wanUrl.takeIf { it.isNotEmpty() }?.let { "WAN: $it" },
                            ).joinToString(" · "),
                            leadingIcon = Icons.Rounded.Storage,
                            trailing = {
                                val label = when {
                                    node.activeChannel == "lan" -> "LAN"
                                    node.activeChannel == "wan" -> "WAN"
                                    node.id == activeNodeId -> "当前"
                                    else -> ""
                                }
                                if (label.isNotEmpty()) {
                                    DkStatusTag(
                                        text = label,
                                        color = if (node.activeChannel == "lan") colors.positive else colors.primary,
                                    )
                                }
                            },
                            onClick = { onEditNode(node) },
                        )
                    }
                }
                DkGroupItem(index = nodes.size, count = totalRows) {
                    DkArrowRow(
                        title = "添加服务端节点",
                        summary = "配置 VPS 或 iStoreOS 的 LAN/WAN 双地址",
                        leadingIcon = Icons.Rounded.Add,
                        onClick = { onEditNode(null) },
                    )
                }
                DkGroupItem(index = nodes.size + 1, count = totalRows) {
                    DkArrowRow(
                        title = "Telegram 群组推送管理",
                        summary = "配置多群组/Topic、本地 Bot API 零拷贝与智能转码策略",
                        leadingIcon = Icons.Rounded.Send,
                        onClick = onOpenTelegram,
                    )
                }
                DkGroupItem(index = nodes.size + 2, count = totalRows) {
                    DkArrowRow(
                        title = "OpenList 云盘实例管理",
                        summary = "配置多实例令牌续签、本地挂载复制映射与连接测试",
                        leadingIcon = Icons.Rounded.CloudUpload,
                        onClick = onOpenOpenList,
                    )
                }
                DkGroupItem(index = nodes.size + 3, count = totalRows) {
                    DkArrowRow(
                        title = "临时收集与分享链接",
                        summary = "查看、复制或吊销当前节点的临时链接",
                        leadingIcon = Icons.Rounded.Link,
                        onClick = onOpenLinks,
                    )
                }
                DkGroupItem(index = nodes.size + 4, count = totalRows) {
                    DkArrowRow(
                        title = "同盘回收站",
                        summary = "还原误删文件或手动彻底清空",
                        leadingIcon = Icons.Rounded.Delete,
                        onClick = onOpenTrash,
                    )
                }
            }
        }

        // Section 2: Transfer Strategy
        DkSection(title = "传输策略") {
            Column {
                DkGroupItem(index = 0, count = 4) {
                    DkSwitchRow(
                        title = "仅 Wi-Fi 上传",
                        summary = "切至蜂窝移动流量时自动挂起队列，回到 Wi-Fi 后自动续传",
                        leadingIcon = Icons.Rounded.Wifi,
                        checked = transferPrefs.wifiOnly,
                        onCheckedChange = { checked -> onUpdateTransferPrefs { it.copy(wifiOnly = checked) } },
                    )
                }
                DkGroupItem(index = 1, count = 4) {
                    Column(Modifier.fillMaxWidth().padding(horizontal = DkSpacing.lg, vertical = DkSpacing.md)) {
                        DkText(
                            text = "单文件并发分片数：${sliderVal.roundToInt()} 线程",
                            style = DkTextStyle.Subtitle,
                        )
                        DkText(
                            text = "高延迟 VPS 建议 3–4 线程，内网千兆可开至 4–6 线程",
                            style = DkTextStyle.Caption,
                            color = colors.onSurfaceVariant,
                            modifier = Modifier.padding(top = DkSpacing.xxs, bottom = DkSpacing.xs),
                        )
                        DkSlider(
                            value = sliderVal,
                            onValueChange = { sliderVal = it },
                            valueRange = 1f..6f,
                            steps = 4,
                            onValueChangeFinished = {
                                val next = sliderVal.roundToInt().coerceIn(1, 6)
                                onUpdateTransferPrefs { it.copy(concurrency = next) }
                            },
                        )
                    }
                }
                DkGroupItem(index = 2, count = 4) {
                    val selectedSpeedLabel = SPEED_LIMIT_OPTIONS.firstOrNull { it.first == transferPrefs.speedLimitMbps }?.second ?: "不限速"
                    Column(Modifier.fillMaxWidth().padding(horizontal = DkSpacing.lg, vertical = DkSpacing.md)) {
                        DkDropdown(
                            label = "上传限速（保护家宽上行）",
                            selected = selectedSpeedLabel,
                            options = SPEED_LIMIT_OPTIONS.map { it.second },
                            onSelect = { chosen ->
                                val mbps = SPEED_LIMIT_OPTIONS.firstOrNull { it.second == chosen }?.first ?: 0
                                onUpdateTransferPrefs { it.copy(speedLimitMbps = mbps) }
                            },
                        )
                    }
                }
                DkGroupItem(index = 3, count = 4) {
                    Column(Modifier.fillMaxWidth().padding(horizontal = DkSpacing.lg, vertical = DkSpacing.md)) {
                        DkText(
                            text = "同名文件冲突策略",
                            style = DkTextStyle.Subtitle,
                            modifier = Modifier.padding(bottom = DkSpacing.sm),
                        )
                        DkSegmented(
                            options = ConflictPolicy.entries,
                            selected = transferPrefs.conflictPolicy,
                            onSelect = { p -> onUpdateTransferPrefs { it.copy(conflictPolicy = p) } },
                            label = { it.label },
                        )
                    }
                }
            }
        }

        // Section 3: DesignKit Appearance (Dual Theme + Liquid Glass)
        DkSection(title = "外观与主题（DesignKit）") {
            Column {
                DkGroupItem(index = 0, count = 5) {
                    Column(Modifier.fillMaxWidth().padding(horizontal = DkSpacing.lg, vertical = DkSpacing.md)) {
                        DkText(
                            text = "界面设计语言",
                            style = DkTextStyle.Subtitle,
                            modifier = Modifier.padding(bottom = DkSpacing.sm),
                        )
                        DkSegmented(
                            options = listOf(DkUiMode.Miuix, DkUiMode.Material),
                            selected = appearance.uiMode,
                            onSelect = { mode -> onUpdateAppearance { it.copy(uiMode = mode) } },
                            label = { if (it == DkUiMode.Miuix) "Miuix" else "Material 3 Expressive" },
                        )
                    }
                }
                DkGroupItem(index = 1, count = 5) {
                    val selectedLabel = COLOR_MODE_OPTIONS.firstOrNull { it.first == appearance.colorMode }?.second ?: "跟随系统"
                    Column(Modifier.fillMaxWidth().padding(horizontal = DkSpacing.lg, vertical = DkSpacing.md)) {
                        DkDropdown(
                            label = "明暗与取色模式",
                            selected = selectedLabel,
                            options = COLOR_MODE_OPTIONS.map { it.second },
                            onSelect = { chosen ->
                                val m = COLOR_MODE_OPTIONS.firstOrNull { it.second == chosen }?.first ?: DkColorMode.SYSTEM
                                onUpdateAppearance { it.copy(colorMode = m) }
                            },
                        )
                    }
                }
                DkGroupItem(index = 2, count = 5) {
                    DkSwitchRow(
                        title = "液态玻璃悬浮底栏",
                        summary = "支持实时着色器的设备启用折射玻璃，旧系统自动回退实色表面",
                        checked = appearance.glass,
                        onCheckedChange = { checked -> onUpdateAppearance { it.copy(glass = checked) } },
                    )
                }
                DkGroupItem(index = 3, count = 5) {
                    DkSwitchRow(
                        title = "纯黑深色背景",
                        summary = "深色模式下将页面表面切换为 OLED 纯黑",
                        checked = appearance.pureBlack,
                        onCheckedChange = { checked -> onUpdateAppearance { it.copy(pureBlack = checked) } },
                    )
                }
                DkGroupItem(index = 4, count = 5) {
                    Column(Modifier.fillMaxWidth().padding(horizontal = DkSpacing.lg, vertical = DkSpacing.md)) {
                        DkText(
                            text = "主题强调色",
                            style = DkTextStyle.Subtitle,
                            modifier = Modifier.padding(bottom = DkSpacing.sm),
                        )
                        DkColorPicker(
                            selected = appearance.keyColor,
                            onSelect = { c -> onUpdateAppearance { it.copy(keyColor = c) } },
                        )
                    }
                }
            }
        }

        Spacer(Modifier.height(DkSpacing.md))
    }
}
