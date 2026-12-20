# DropDock Android UI 设计与 `android-designkit-skill` 优化追踪

> 本文档记录 DropDock Android 端（Phase 3）遵循 `android-designkit`（Skill v3.0.0 / Template API v1.0.0）的界面设计方案，以及在真实网络传输与文件管理业务落地过程中发现的 `android-designkit-skill` 优化建议，便于后续反向完善 DesignKit 技能与模板项目。

---

## 1. DropDock Android 端信息架构（基于 `android-designkit`）

### 1.1 主题与自适应布局原则
- 入口外层统一使用 `DkTheme(uiMode, config)`，保留 **Material 3 Expressive** 与 **Miuix** 双主题切换，以及 **液态玻璃底栏**（含低版本/不支持着色器设备实色回退）与 **纯黑深色模式** 开关。
- 窗口宽度 `< 600dp`：共享单层 `DkBottomBar`（配合 `DkChromeState` 与 `HorizontalPager` 连续 `pageOffset`）；
- 窗口宽度 `600dp–839dp`：切换为 `DkNavigationRail`（不传 `chromeState`，无多余底栏留白）；
- 窗口宽度 `>= 840dp`：文件页可采用双栏布局（左侧目录树/列表，右侧文件详情或当前传输任务详情）。

### 1.2 三 Tab 根路由与组件映射

| 根 Tab | 页面组件 | 核心 `Dk*` 控件映射 |
|---|---|---|
| **传输** (`transfers`) | `TransfersScreen` | `DkScreen(lazyContent)` + 顶部动作（`DkIconButton`）+ 通道摘要 `DkCard`（含 `DkStatusTag` 显示 LAN/WAN）+ `DkTabRow`（进行中/已完成）+ `DkGroupItem` + `DkProgressBar` + `DkEmptyState` + `DkBottomSheet`（选文件/选文件夹） |
| **文件** (`files`) | `FilesScreen` | `DkScreen(lazyContent)` + 节点切换 `DkBottomSheet` + 横向路径条 + `DkSearchBar` + `DkGroupItem` + `DkRow` / `DkMenu` + `DkErrorState`（断连重试与切换端点） |
| **设置** (`settings`) | `SettingsScreen` | `DkScreen` + `DkSection` + `Column` + `DkGroupItem` + `DkArrowRow`（节点列表、链接管理）+ `DkSwitchRow`（仅 Wi-Fi、液态玻璃、纯黑）+ `DkSegmented`（主题、重名策略）+ `DkSlider`（并发数）+ `DkColorPicker` |

### 1.3 二级路由（`DkNavigator` 返回栈，不传共享 `chromeState`）
- `ServerEditorScreen`：新增/编辑节点（`DkFormField`、`DkPasswordField`、LAN/WAN 双地址探测测试按钮与 `DkResultState` 反馈）。
- `ShareLinksScreen`：创建/管理临时收集链接与分享链接（`DkSwitchRow` 盲盒开关、`DkNumberField` 容量与次数上限、`DkCodeBlock` 一键复制链接与提取码）。
- `TrashScreen`：同盘回收站列表、单条还原、清空确认（`DkDialog`）。
- `ShareReceiverActivity`：承接系统 `ACTION_SEND` / `ACTION_SEND_MULTIPLE` 分享，选定目标节点与目录后直接入队并启动 `TransferForegroundService`。

---

## 2. 对 `android-designkit-skill` 的优化建议清单

### 阶段一：架构与 UI 设计阶段发现（对应 Skill v3.0.0 / API v1.0.0）

| 编号 | 类别 | 问题与证据（核自 `api.json` 与 `references/`） | 具体优化建议 | 优先级 |
|---|---|---|---|---|
| **DK-01** | `DkScreen` 能力 | `DkScreen` 独占 `lazyContent` 滚动与折叠顶栏连接，未暴露下拉刷新回调，宿主无法无冲突接入 Pull-to-Refresh | 为 `DkScreen` 增加 `refreshing: Boolean = false` 与 `onRefresh: (() -> Unit)? = null`（或在 `page-recipes.md` 补充兼容折叠顶栏的下拉刷新写法） | 高 |
| **DK-02** | `DkScreen` 布局槽位 | 组件库提供了 `DkFloatingActionButton` 与 `DkSnackbar`，但 `DkScreen` 无对应槽位，宿主难以正确避让悬浮液态玻璃底栏及 `chromeState` 显隐位移 | 在 `DkScreen` 增加 `floatingActionButton` 与 `snackbarHost` 槽位，内部统一联动 `DkSize.bottomBar`、系统导航栏与底栏显隐动画 | 高 |
| **DK-03** | 多选交互与长按 | `DkRow` 缺少 `onLongClick` 参数；`DkBottomActionBar` 仅支持单主按钮+单次槽位，无法直接承接文件管理等场景的“多选后 3–4 个批量操作” | 为 `DkRow` 补齐 `onLongClick: (() -> Unit)? = null`；新增或扩展多动作上下文底栏模式，并在 `page-recipes.md` 增加长按批量操作配方 | 高 |
| **DK-04** | `DkDialog` 与危险动作 | `DkDialog` 仅支持纯文本 `message: String`，无法在弹窗内嵌入 `DkTextField`（如重命名/新建目录）；`DkButtonVariant` 缺少 `Destructive` 样式 | 为 `DkDialog` 提供 `content: @Composable ColumnScope.() -> Unit` 重载，并增加 `confirmDestructive: Boolean = false` 与 `DkButtonVariant.Destructive` | 高 |
| **DK-05** | 语义色与进度条 | `dkColors()` 缺少 `success` / `warning` 语义色令牌；`DkProgressBar(progress: Float?)` 不支持状态色区分（活跃/暂停/错误/完成） | 在 `DkColors` 增补 `success`、`warning` 及对应 `on*`/`*Container` 令牌（适配 Miuix、Material、AMOLED 与 Monet）；为 `DkProgressBar` 增加可选 `color`/`trackColor` | 中 |
| **DK-06** | 高频动态数字排版 | `DkText` 未暴露 `fontFeatureSettings` 或 `tabularNums: Boolean`，传输速率/进度/计时实时刷新时数字横向抖动 | 为 `DkText` 新增 `tabularNums: Boolean = false`（应用 `fontFeatureSettings = "tnum"`），并在 `design-tokens.md` 说明指标/速率排版建议 | 中 |
| **DK-07** | 导航角标与液态玻璃 | `DkNavItem` 无内置 `badgeCount` / `showDot`，宿主在液态玻璃底栏的双层取样架构下自行叠加角标容易引起重影或透镜裁切错位 | 在 `DkNavItem` 原生支持角标字段，由 `DkBottomBar` / `DkLiquidBottomBar` / `DkNavigationRail` 统一绘制并保证取样层一致 | 中 |
| **DK-08** | 技能快照与模板接入 | `api.json` 缺少 `DkNavItem`、`DkThemeConfig`、`DkUiMode`、`DkColorMode`、`DkColors` 等类型定义；`template-setup.md` 绑定预览版 SDK `android-37.2` 且仅支持源码模块拷贝 | 在 `api.json` 增补 `"types"` 区块列出枚举与数据类字段；在 `template-setup.md` 补充稳定版 `compileSdk`（35/36）适配说明，并评估提供 JitPack/Maven 坐标以简化独立项目接入 | 中 |

### 阶段二：Phase 3 真实编码与真机/预览验收补充
> 待 Phase 3 接入 DesignKit 模板编译并在 Android 端落地后，补充真实构建、动效、双主题对比与窄屏/大字号验收中发现的新条目。
