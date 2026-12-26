# DropDock Android UI 设计与 `android-designkit-skill` 优化反馈报告

> 本文档记录 DropDock Android 端（Phase 3）基于真实 [gxy1110/designkit](https://github.com/gxy1110/designkit)（Skill v3.0.0 / `:core` & `:components` v1.0.0）完成全量接入、编码与 CI 实测编译（`:app:testDebugUnitTest` + `:app:assembleDebug` 一次通过）后的落地架构，以及汇总的 **11 条可直接用于改进 `android-designkit-skill` 与 `designkit` 模板仓库的工程优化建议**。

---

## 1. DropDock Android 端 DesignKit 落地架构

- **真实模块复用**：完整引入 `designkit` 的 `:core` 与 `:components` 模块（保留 `android/DESIGNKIT_LICENSE` 原仓库许可与署名），入口外层统一使用 `DkTheme(uiMode, config)`，支持运行时热切换 **Miuix** 与 **Material 3 Expressive** 双设计语言、明暗/壁纸动态取色、纯黑 OLED 深色背景、自定义种子色与 **液态玻璃悬浮底栏**（不支持运行时着色器的旧设备自动实色回退）。
- **自适应三页根导航**：`< 600dp` 采用 `HorizontalPager` + 单层共享 `DkBottomBar`（连续 `pageOffset` + `DkChromeState` 滚动隐显），`>= 600dp` 平板自动切换 `DkNavigationRail`。
  - **传输**（`TransfersScreen`）：前台服务状态摘要 `DkCard`、进行中/已完成 `DkTabRow`、`DkGroupItem` + `DkProgressBar` + `LAN`/`WAN`/`秒续传` `DkStatusTag`、`DkBottomSheet` 选择多文件或整文件夹。
  - **文件**（`FilesScreen`）：节点切换 `DkBottomSheet`、根目录 `DkChipGroup`、路径面包屑 `DkFilterChip`、`DkSearchBar`、`DkGroupItem` + `DkRow` 文件操作单、断连 `DkErrorState`。
  - **设置**（`SettingsScreen`）：服务端节点列表、仅 Wi-Fi / 并发滑块 / 限速下拉 / 重名分段选择、DesignKit 双主题与 `DkColorPicker`。
- **二级路由与系统分享**：`ServerEditorScreen`（双地址并发探测 + `DkResultState`）、`NodeLoginScreen`（`DkPasswordField` + 会话时长选择）、`ShareLinksScreen`（`DkCodeBlock` 一键复制）、`TrashScreen`（一键还原 / `DkDialog` 清空），以及承接 `ACTION_SEND` / `ACTION_SEND_MULTIPLE` 的系统分享上传弹窗。

---

## 2. 对 `android-designkit-skill` 与 `designkit` 仓库的优化建议（11 条）

以下条目均已在 DropDock 的真实编码与 Gradle 编译中逐一验证，按工程收益分为 **架构封装 / 组件能力 / 视觉令牌 / 技能文档与分发** 四类：

### A. 架构封装与接入体验（Phase 3 真实接入新发现）

| 编号 | 问题与实操证据 | 优化建议 | 优先级 |
|---|---|---|---|
| **DK-09** | **宿主被迫直接依赖并导入 Miuix 内部 API**：在编写 [DropDockApp.kt](file:///c:/projects/上传工具/android/app/src/main/java/dev/dropdock/app/ui/DropDockApp.kt) 时，虽然页面本身严格只用 `Dk*` 控件，但只要实现液态玻璃 `HorizontalPager` + 共享底栏，就不得不在 `app/build.gradle.kts` 显式引入 `miuix-ui`、`miuix-nav`、`miuix-blur`、`miuix-glass`，并在宿主导入 `layerBackdrop`、`rememberLayerBackdrop`、`isRuntimeShaderSupported`、`PagerNavigationSpringSpec` 四个 Miuix 内部符号（因为 `:components` 用了 `implementation` 且未提供上层壳封装）。 | 在 `:components` 新增 `DkPagerScaffold`（或导出 `rememberDkBackdrop(enabled)`、`Modifier.dkBackdropSource(...)`、`DkMotion.pagerSpringSpec`），把所有 `top.yukonga.miuix.kmp.*` 细节完全封装在 `:components` 内部，宿主只依赖 `:core` 与 `:components` 即可零 Miuix 导入完成液态玻璃翻页底栏。 | **高** |
| **DK-10** | **非行类控件嵌入 `DkGroupItem` 缺少统一内边距容器**：在编写 [SettingsScreen.kt](file:///c:/projects/上传工具/android/app/src/main/java/dev/dropdock/app/ui/SettingsScreen.kt) 时，`DkSwitchRow` / `DkArrowRow` 自带内边距，而 `DkSlider`、`DkDropdown`、`DkSegmented`、`DkColorPicker` 无外框留白，宿主必须每次手写 `Column(Modifier.fillMaxWidth().padding(horizontal = DkSpacing.lg, vertical = DkSpacing.md))`，在 Miuix 与 Material 不同密度下容易出现缩进不齐。 | 在 `:components` 补齐 `DkSliderRow`、`DkDropdownRow`、`DkSegmentedRow`（或提供通用的 `DkGroupContent` 内边距包装器），并在 `page-recipes.md` 示范如何与 `DkSwitchRow` 混排进同一 `DkSection`。 | **中** |
| **DK-11** | **独立项目接入仍需整目录拷贝源码模块**：`designkit` CI 已产出 `core-release.aar` 与 `components-release.aar`，但 `template-setup.md` 仍要求下游工程拷贝 `:core`/`:components` 源码并手动配置 `tools:overrideLibrary`。 | 建议通过 JitPack 或 GitHub Packages 发布版本化 Maven 坐标（如 `dev.daji.designkit:core:1.0.0`、`components:1.0.0`），并在 `template-setup.md` 补充 2 行依赖接入指南，显著降低下游工程维护体积。 | **中** |

### B. 页面壳与核心控件能力缺口

| 编号 | 问题与实操证据 | 优化建议 | 优先级 |
|---|---|---|---|
| **DK-01** | **`DkScreen` 缺少下拉刷新支持**：`DkScreen` 独占了 `lazyContent` 的滚动容器与 `DockScrollConnection` 嵌套滚动连接，网络列表页（如 [FilesScreen.kt](file:///c:/projects/上传工具/android/app/src/main/java/dev/dropdock/app/ui/FilesScreen.kt)）无法在不冲突折叠顶栏的前提下直接套下拉刷新，目前只能退回到顶栏放刷新图标。 | 为 `DkScreen` 增加可选参数 `refreshing: Boolean = false` 与 `onRefresh: (() -> Unit)? = null`，内部协调折叠顶栏手势与 Material/Miuix 下拉刷新指示器。 | **高** |
| **DK-02** | **`DkScreen` 缺少 `floatingActionButton` 与 `snackbarHost` 槽位**：`:components` 虽提供了 `DkFloatingActionButton` 与 `DkSnackbar`，但 `DkScreen` 未预留槽位；当与悬浮液态玻璃 `DkBottomBar` 及 `chromeState` 滚动隐显并存时，宿主手算避让高度极易发生遮挡。 | 在 `DkScreen` 增加 `floatingActionButton` 与 `snackbarHost` 槽位，内部统一联动 `DkSize.bottomBar`、系统导航栏高度及底栏隐显位移。 | **高** |
| **DK-03** | **`DkRow` 缺少长按事件且缺少多选批量底栏**：`DkRow` 仅有 `onClick` 而无 `onLongClick`；`DkBottomActionBar` 仅支持 1 个主按钮 + 1 个次槽位，文件管理等列表长按进入多选后的 3–4 个批量动作（下载/移动/分享/删除）无法直接承接。 | 为 `DkRow` 增加 `onLongClick: (() -> Unit)? = null`（底层改用 `combinedClickable`）；扩展多动作上下文底栏模式，并在 `page-recipes.md` 增加长按批量操作配方。 | **高** |
| **DK-04** | **`DkDialog` 仅支持纯文本且缺少危险操作语义（已在实操中踩到）**：在实现 [FilesScreen.kt](file:///c:/projects/上传工具/android/app/src/main/java/dev/dropdock/app/ui/FilesScreen.kt) 的“新建文件夹 / 重命名”时，因 `DkDialog` 只收 `message: String`，被迫全部改用 `DkBottomSheet`；同时“删除 / 清空回收站 / 吊销链接”确认按钮无法用红色危险态突出警示。 | 新增 `DkDialog` 内容槽重载（`content: @Composable ColumnScope.() -> Unit`），并为 `DkDialog` 增加 `confirmDestructive: Boolean = false` 以及 `DkButtonVariant.Destructive`。 | **高** |

### C. 色彩令牌、排版与导航细节

| 编号 | 问题与实操证据 | 优化建议 | 优先级 |
|---|---|---|---|
| **DK-05** | **语义色文档滞后 + 缺少 `warning` 令牌 + `DkProgressBar` 不可调色**：核查真实 `DkPalette.kt` 后发现 `DkColors` **实际已内置** `positive` / `positiveContainer` / `onPositiveContainer` / `positiveDecoration`（我们在 DropDock 的 LAN 与完成态成功复用），但 `references/design-tokens.md` 与 `references/api.json` **完全未记录**这 4 个字段；同时仍缺 `warning` 语义色（用于 WAN/等待 Wi-Fi），且 `DkProgressBar(progress: Float?)` 不支持状态色。 | 1) 在 `design-tokens.md` 补全 `positive*` 文档；<br>2) 在 `DkColors` 增补 `warning` / `warningContainer` / `onWarningContainer`；<br>3) 为 `DkProgressBar` 增加可选 `color` / `trackColor` 参数。 | **中** |
| **DK-06** | **`DkText` 缺少等宽数字（`tnum`）开关**：在 [TransfersScreen.kt](file:///c:/projects/上传工具/android/app/src/main/java/dev/dropdock/app/ui/TransfersScreen.kt) 展示高频刷新的速率与已传字节时，因 `DkText` 未暴露 `fontFeatureSettings` / `tabularNums`，只能退而使用 `FontFamily.Monospace` 防数字左右抖动。 | 为 `DkText` 增加 `tabularNums: Boolean = false`（设置 `fontFeatureSettings = "tnum"`），既保留品牌正文字体美感又彻底消除高频数值抖动。 | **中** |
| **DK-07** | **`DkNavItem` 缺少角标支持**：虽有独立 `DkBadge`，但 `DkNavItem(label, icon)` 无法携带 `badgeCount` / `showDot`；在液态玻璃底栏“普通层 + 强调色取样副本层”的双层渲染机制下，宿主难以自行安全叠加“当前活跃传输数”角标。 | 在 `DkNavItem` 增加 `badgeCount: Int? = null` / `showBadgeDot: Boolean = false`，由 `DkBottomBar` / `DkLiquidBottomBar` / `DkNavigationRail` 统一绘制并确保透镜取样无重影。 | **中** |

### D. 技能元数据（`references/api.json`）完善

| 编号 | 问题与实操证据 | 优化建议 | 优先级 |
|---|---|---|---|
| **DK-08** | **`api.json` 缺少公开数据类/枚举定义**：当前 `api.json` 只包含 `functions` 与 `tokens`，缺少 `DkNavItem`、`DkThemeConfig`、`DkUiMode`、`DkColorMode`、`DkPaletteStyle`、`DkCardPress`、`DkButtonVariant` 和 `DkColors` 属性表（导致未克隆源码前容易漏掉 `positive*` 等已有属性或写错枚举值）。 | 在 `scripts/verify.py` 导出 `api.json` 时增补 `"types"` 区块，列出所有公开枚举、数据类字段与默认值，让仅安装技能的场景也能写出零编译错误代码。 | **中** |

### E. 真机实测视觉缺陷修复（v0.3.0 新增反馈）

| 编号 | 问题与实操证据 | 优化建议 | 优先级 |
|---|---|---|---|
| **DK-12** | **`DkScreen` 顶栏 `actions` 槽位使用了 `Box` 而非 `Row`，导致多图标重叠**：在 [DkShell.kt](file:///c:/projects/上传工具/android/components/src/main/java/dev/daji/designkit/ui/DkShell.kt#L210-L214) 中，`actions()` 被包在 `Box` 中；凡是传入 >=2 个 `DkIconButton` 的页面（如 DropDock 离线下载页的刷新+`+`、文件页的节点+刷新+更多），所有按钮都会叠在同一个像素坐标上无法区分与点击。 | 将 `DkShell.kt` 中的 `actions` 容器改为 `Row(verticalAlignment = Alignment.CenterVertically)`（或把 `actions` 类型升级为 `@Composable RowScope.() -> Unit`），确保多操作按钮天然横向排布。DropDock 已在本地 `:components` 修复。 | **高** |
| **DK-13** | **`DkFilterChip` 在 Miuix 浅色模式下选中态对比度过低，观感类似禁用态**：在 [DkChoices.kt](file:///c:/projects/上传工具/android/components/src/main/java/dev/daji/designkit/ui/DkChoices.kt#L88-L112) 中，选中态使用 `colors.secondaryContainer` 与 `colors.onSecondaryContainer`，在 Miuix 浅色配色下表现为浅灰底配浅灰字，比未选中项（黑字）更暗淡。 | 选中态改为主题主色低透明底 + 主色前景 + 轻描边（`primary.copy(alpha = 0.14f/0.24f)` + `primary` 文字与勾选图标 + `primary.copy(alpha = 0.45f)` 细边框），确保在 Miuix 与 Material 3 明暗四套配色下均有清晰活跃态。DropDock 已在本地 `:components` 修复。 | **高** |
