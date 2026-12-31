package dev.dropdock.app.ui

import android.content.ContentValues
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.MediaStore
import android.widget.Toast
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.isImeVisible
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.PagerDefaults.flingBehavior
import androidx.compose.foundation.pager.PagerState
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.CloudDownload
import androidx.compose.material.icons.rounded.Folder
import androidx.compose.material.icons.rounded.Settings
import androidx.compose.material.icons.rounded.SwapVert
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.res.stringResource
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import dev.daji.designkit.core.theme.DkTheme
import dev.daji.designkit.ui.DkBottomBar
import dev.daji.designkit.ui.DkBottomSheet
import dev.daji.designkit.ui.DkButton
import dev.daji.designkit.ui.DkChipGroup
import dev.daji.designkit.ui.DkChromeState
import dev.daji.designkit.ui.DkCodeBlock
import dev.daji.designkit.ui.DkFormField
import dev.daji.designkit.ui.DkLayout
import dev.daji.designkit.ui.DkNavItem
import dev.daji.designkit.ui.DkNavigationRail
import dev.daji.designkit.ui.DkSpacing
import dev.daji.designkit.ui.DkText
import dev.daji.designkit.ui.DkTextStyle
import dev.daji.designkit.ui.LocalDkBackdrop
import dev.daji.designkit.ui.LocalDkBottomBarVisible
import dev.daji.designkit.ui.dkColors
import dev.dropdock.app.AppContainer
import dev.dropdock.app.R
import dev.dropdock.app.model.AppearancePrefs
import dev.dropdock.app.model.DownloadTaskItem
import dev.dropdock.app.model.FileEntry
import dev.dropdock.app.model.OpenListJobItem
import dev.dropdock.app.model.OpenListProfileItem
import dev.dropdock.app.model.ServerNode
import dev.dropdock.app.model.SiteCookieItem
import dev.dropdock.app.model.StorageRoot
import dev.dropdock.app.model.TGJobItem
import dev.dropdock.app.model.TGProfileItem
import dev.dropdock.app.model.TransferPrefs
import dev.dropdock.app.net.ApiHttpException
import java.io.File
import java.io.FileOutputStream
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import top.yukonga.miuix.kmp.blur.layerBackdrop
import top.yukonga.miuix.kmp.blur.rememberLayerBackdrop
import top.yukonga.miuix.kmp.material.isRuntimeShaderSupported
import top.yukonga.miuix.kmp.utils.PagerNavigationSpringSpec

private enum class RootTab(val labelRes: Int) {
    Transfers(R.string.nav_transfers),
    Downloads(R.string.nav_downloads),
    Files(R.string.nav_files),
    Settings(R.string.nav_settings);

    val icon
        get() = when (this) {
            Transfers -> Icons.Rounded.SwapVert
            Downloads -> Icons.Rounded.CloudDownload
            Files -> Icons.Rounded.Folder
            Settings -> Icons.Rounded.Settings
        }
}

private sealed interface SecondaryRoute {
    data class ServerEditor(val node: ServerNode?) : SecondaryRoute
    data class NodeLogin(val node: ServerNode, val maxSessionHours: Int) : SecondaryRoute
    data class OpenListManager(val node: ServerNode) : SecondaryRoute
    data class TelegramManager(val node: ServerNode) : SecondaryRoute
    data class FilePreview(
        val node: ServerNode,
        val rootId: String,
        val entry: FileEntry,
        val siblings: List<FileEntry>,
    ) : SecondaryRoute
    data class ShareLinks(val node: ServerNode) : SecondaryRoute
    data class Trash(val node: ServerNode) : SecondaryRoute
}

@Composable
fun DropDockApp(
    container: AppContainer,
    incomingSharedUris: List<Uri>,
    onConsumeSharedUris: () -> Unit,
    incomingSharedUrl: String? = null,
    onConsumeSharedUrl: () -> Unit = {},
) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()

    val nodes by container.prefs.nodesFlow.collectAsStateWithLifecycle(initialValue = emptyList())
    val activeNodeId by container.prefs.activeNodeIdFlow.collectAsStateWithLifecycle(initialValue = "")
    val transferPrefs by container.prefs.transferPrefsFlow.collectAsStateWithLifecycle(initialValue = TransferPrefs())
    val appearance by container.prefs.appearanceFlow.collectAsStateWithLifecycle(initialValue = AppearancePrefs())
    val tasks by container.transferEngine.tasks.collectAsStateWithLifecycle()
    val lastCompletedAt by container.transferEngine.lastCompletedAt.collectAsStateWithLifecycle()

    val activeNode = remember(nodes, activeNodeId) {
        nodes.firstOrNull { it.id == activeNodeId } ?: nodes.firstOrNull()
    }

    // Remote Files State
    var roots by remember { mutableStateOf<List<StorageRoot>>(emptyList()) }
    var activeRootId by rememberSaveable { mutableStateOf("") }
    var currentPath by rememberSaveable { mutableStateOf("") }
    var fileEntries by remember { mutableStateOf<List<FileEntry>>(emptyList()) }
    var fileQuery by rememberSaveable { mutableStateOf("") }
    var filesLoading by remember { mutableStateOf(false) }
    var filesError by remember { mutableStateOf<String?>(null) }
    var needsLogin by remember { mutableStateOf(false) }
    var maxSessionHours by remember { mutableStateOf(24) }

    // Offline Downloads, OpenList & Telegram State
    var downloadTasks by remember { mutableStateOf<List<DownloadTaskItem>>(emptyList()) }
    var downloadsLoading by remember { mutableStateOf(false) }
    var downloadsError by remember { mutableStateOf<String?>(null) }
    var openListProfiles by remember { mutableStateOf<List<OpenListProfileItem>>(emptyList()) }
    var openListJobs by remember { mutableStateOf<List<OpenListJobItem>>(emptyList()) }
    var tgProfiles by remember { mutableStateOf<List<TGProfileItem>>(emptyList()) }
    var tgJobs by remember { mutableStateOf<List<TGJobItem>>(emptyList()) }
    var siteCookies by remember { mutableStateOf<List<SiteCookieItem>>(emptyList()) }
    var cloudTransferTarget by remember { mutableStateOf<Pair<String, List<String>>?>(null) }
    var tgPushTarget by remember { mutableStateOf<Pair<String, List<String>>?>(null) }
    var requestedTransfersSubTab by remember { mutableStateOf<Int?>(null) }

    // Generated Link Result Sheet
    var createdLinkUrl by remember { mutableStateOf<String?>(null) }

    // Navigation & DesignKit Pager / Glass Chrome
    var secondary by remember { mutableStateOf<SecondaryRoute?>(null) }
    val pagerState = rememberPagerState(pageCount = { RootTab.entries.size })
    var requestedTab by remember { mutableStateOf<Int?>(null) }
    val tabChrome = remember { RootTab.entries.map { DkChromeState() } }
    val chromeState = tabChrome[pagerState.currentPage]
    val listStates = remember { RootTab.entries.map { LazyListState() } }

    val width = with(LocalDensity.current) { LocalWindowInfo.current.containerSize.width.toDp() }
    val rail = width >= DkLayout.railBreakpoint
    val backdrop = if (!rail && appearance.glass && isRuntimeShaderSupported()) rememberLayerBackdrop() else null

    fun goToTab(index: Int) {
        if (requestedTab == index || (pagerState.settledPage == index && !pagerState.isScrollInProgress)) return
        requestedTab = index
        tabChrome[index].bottomBarVisible = true
        chromeState.bottomBarVisible = true
        scope.launch {
            try {
                if (appearance.reducedMotion) pagerState.scrollToPage(index)
                else pagerState.animateScrollToPage(index, animationSpec = PagerNavigationSpringSpec)
            } finally {
                if (requestedTab == index) requestedTab = null
            }
        }
    }

    fun refreshDownloadsAndCloud(silent: Boolean = false) {
        val node = activeNode ?: return
        if (node.activeUrl.isEmpty() || node.token.isEmpty() || needsLogin) return
        scope.launch {
            if (!silent) downloadsLoading = true
            downloadsError = null
            runCatching {
                val dl = container.api.listDownloads(node.activeUrl, node.token)
                val profs = container.api.listOpenListProfiles(node.activeUrl, node.token)
                val jobs = container.api.listOpenListJobs(node.activeUrl, node.token)
                val tProfs = runCatching { container.api.listTGProfiles(node.activeUrl, node.token) }.getOrDefault(emptyList())
                val tJobs = runCatching { container.api.listTGJobs(node.activeUrl, node.token) }.getOrDefault(emptyList())
                val cookies = runCatching { container.api.listCookies(node.activeUrl, node.token) }.getOrDefault(emptyList())
                downloadTasks = dl
                openListProfiles = profs
                openListJobs = jobs
                tgProfiles = tProfs
                tgJobs = tJobs
                siteCookies = cookies
            }.onFailure { err ->
                if (err is ApiHttpException && err.statusCode == 401) {
                    needsLogin = true
                    container.prefs.updateNode(node.id) { it.copy(token = "") }
                } else if (!silent) {
                    downloadsError = err.message ?: "加载失败"
                }
            }
            if (!silent) downloadsLoading = false
        }
    }

    fun refreshRemote(probeFirst: Boolean = false) {
        val node = activeNode ?: return
        scope.launch {
            filesLoading = true
            filesError = null
            try {
                var baseUrl = node.activeUrl
                if (probeFirst || baseUrl.isEmpty()) {
                    val probe = container.api.probeNode(node)
                    baseUrl = probe.activeUrl
                    if (probe.ping != null) {
                        maxSessionHours = probe.ping.sessionTtlHours
                        container.prefs.updateNode(node.id) {
                            it.copy(
                                activeChannel = probe.channel,
                                activeUrl = probe.activeUrl,
                                serverId = it.serverId.ifEmpty { probe.ping.serverId },
                            )
                        }
                    }
                }
                if (baseUrl.isEmpty()) {
                    needsLogin = false
                    filesError = "无法连接局域网或公网地址，请检查网络或编辑节点地址"
                    return@launch
                }
                if (node.token.isEmpty()) {
                    needsLogin = true
                    return@launch
                }
                val fetchedRoots = container.api.listRoots(baseUrl, node.token)
                roots = fetchedRoots
                val chosenRoot = if (activeRootId.isNotEmpty() && fetchedRoots.any { it.id == activeRootId }) {
                    activeRootId
                } else {
                    fetchedRoots.firstOrNull()?.id.orEmpty()
                }
                activeRootId = chosenRoot
                needsLogin = false
                if (chosenRoot.isNotEmpty()) {
                    fileEntries = container.api.listFiles(baseUrl, node.token, chosenRoot, currentPath)
                }
                refreshDownloadsAndCloud(silent = true)
            } catch (e: ApiHttpException) {
                if (e.statusCode == 401) {
                    needsLogin = true
                    container.prefs.updateNode(node.id) { it.copy(token = "") }
                } else {
                    filesError = e.message
                }
            } catch (e: Exception) {
                filesError = e.message ?: "加载失败"
            } finally {
                filesLoading = false
            }
        }
    }

    LaunchedEffect(activeNode?.id, activeNode?.token) {
        currentPath = ""
        fileQuery = ""
        if (activeNode != null) refreshRemote(probeFirst = true)
    }

    LaunchedEffect(activeRootId, currentPath, lastCompletedAt) {
        if (activeNode != null && activeRootId.isNotEmpty() && !needsLogin) {
            refreshRemote(probeFirst = false)
        }
    }

    // Redirect shared URL straight to Downloads tab
    LaunchedEffect(incomingSharedUrl) {
        if (!incomingSharedUrl.isNullOrBlank()) {
            secondary = null
            goToTab(RootTab.Downloads.ordinal)
        }
    }

    // Lifecycle-scoped polling when viewing Downloads / Transfers and tasks are active
    LaunchedEffect(pagerState.currentPage, activeNode?.id, needsLogin) {
        while (true) {
            delay(3000)
            val onLiveTab = pagerState.currentPage == RootTab.Downloads.ordinal ||
                pagerState.currentPage == RootTab.Transfers.ordinal
            val hasLiveWork = downloadTasks.any { it.isRunning } ||
                openListJobs.any { it.isActive } ||
                tgJobs.any { it.isActive }
            if (onLiveTab && activeNode != null && !needsLogin && (hasLiveWork || pagerState.currentPage == RootTab.Downloads.ordinal)) {
                refreshDownloadsAndCloud(silent = true)
            }
        }
    }

    // SAF Multi-file & Folder Pickers
    val pickFilesLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenMultipleDocuments(),
    ) { uris ->
        val node = activeNode ?: return@rememberLauncherForActivityResult
        if (uris.isNotEmpty()) {
            val targetRoot = activeRootId.ifEmpty { roots.firstOrNull()?.id ?: "uploads" }
            scope.launch {
                container.transferEngine.enqueueUris(uris, node.id, targetRoot, currentPath)
                goToTab(RootTab.Transfers.ordinal)
            }
        }
    }

    val pickFolderLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenDocumentTree(),
    ) { treeUri ->
        val node = activeNode ?: return@rememberLauncherForActivityResult
        if (treeUri != null) {
            val targetRoot = activeRootId.ifEmpty { roots.firstOrNull()?.id ?: "uploads" }
            scope.launch {
                container.transferEngine.enqueueTreeUri(treeUri, node.id, targetRoot, currentPath)
                goToTab(RootTab.Transfers.ordinal)
            }
        }
    }

    BackHandler(enabled = secondary != null || (pagerState.currentPage == RootTab.Files.ordinal && currentPath.isNotEmpty())) {
        when {
            secondary != null -> secondary = null
            pagerState.currentPage == RootTab.Files.ordinal && currentPath.isNotEmpty() -> {
                currentPath = currentPath.substringBeforeLast('/', "")
            }
        }
    }

    DkTheme(uiMode = appearance.uiMode, config = appearance.toThemeConfig()) {
        val colors = dkColors()
        val navItems = RootTab.entries.map { DkNavItem(stringResource(it.labelRes), it.icon) }

        Row(Modifier.fillMaxSize().background(colors.background)) {
            if (rail) {
                DkNavigationRail(
                    items = navItems,
                    selectedIndex = requestedTab ?: pagerState.currentPage,
                    onSelect = { idx ->
                        secondary = null
                        goToTab(idx)
                    },
                )
            }

            Box(Modifier.weight(1f).fillMaxHeight()) {
                val sec = secondary
                if (sec != null) {
                    when (sec) {
                        is SecondaryRoute.ServerEditor -> ServerEditorScreen(
                            existing = sec.node,
                            api = container.api,
                            onSave = { saved ->
                                scope.launch {
                                    val clean = container.prefs.upsertNode(saved)
                                    container.prefs.setActiveNodeId(clean.id)
                                    val probe = container.api.probeNode(clean)
                                    if (probe.ping != null) {
                                        maxSessionHours = probe.ping.sessionTtlHours
                                        val updated = container.prefs.updateNode(clean.id) {
                                            it.copy(
                                                serverId = it.serverId.ifEmpty { probe.ping.serverId },
                                                activeChannel = probe.channel,
                                                activeUrl = probe.activeUrl,
                                            )
                                        } ?: clean
                                        secondary = if (updated.token.isEmpty()) {
                                            SecondaryRoute.NodeLogin(updated, probe.ping.sessionTtlHours)
                                        } else null
                                    } else {
                                        secondary = null
                                    }
                                }
                            },
                            onDelete = if (sec.node != null) {
                                { id ->
                                    scope.launch {
                                        container.prefs.deleteNode(id)
                                        secondary = null
                                    }
                                }
                            } else null,
                            onBack = { secondary = null },
                        )

                        is SecondaryRoute.NodeLogin -> NodeLoginScreen(
                            node = sec.node,
                            maxSessionHours = sec.maxSessionHours,
                            api = container.api,
                            onLoggedIn = { tok, _ ->
                                scope.launch {
                                    container.prefs.updateNode(sec.node.id) { it.copy(token = tok) }
                                    needsLogin = false
                                    secondary = null
                                    refreshRemote(probeFirst = false)
                                }
                            },
                            onBack = { secondary = null },
                        )

                        is SecondaryRoute.OpenListManager -> OpenListManagerScreen(
                            node = sec.node,
                            roots = roots,
                            api = container.api,
                            onBack = {
                                secondary = null
                                refreshDownloadsAndCloud(silent = true)
                            },
                        )

                        is SecondaryRoute.TelegramManager -> TelegramManagerScreen(
                            node = sec.node,
                            api = container.api,
                            onBack = {
                                secondary = null
                                refreshDownloadsAndCloud(silent = true)
                            },
                        )

                        is SecondaryRoute.FilePreview -> FilePreviewScreen(
                            node = sec.node,
                            rootId = sec.rootId,
                            initialEntry = sec.entry,
                            siblingEntries = sec.siblings,
                            api = container.api,
                            onBack = { secondary = null },
                            onDownloadEntry = { entry ->
                                scope.launch {
                                    Toast.makeText(context, "开始下载 ${entry.name}…", Toast.LENGTH_SHORT).show()
                                    runCatching {
                                        downloadToPublicDownloads(context, container, sec.node, sec.rootId, entry)
                                    }.onSuccess {
                                        Toast.makeText(context, "已保存至 Downloads/${entry.name}", Toast.LENGTH_LONG).show()
                                    }.onFailure {
                                        Toast.makeText(context, "下载失败：${it.message}", Toast.LENGTH_LONG).show()
                                    }
                                }
                            },
                            onPushTG = { rid, rel ->
                                tgPushTarget = rid to listOf(rel)
                            },
                            onTransferCloud = { rid, rel ->
                                cloudTransferTarget = rid to listOf(rel)
                            },
                        )

                        is SecondaryRoute.ShareLinks -> ShareLinksScreen(
                            node = sec.node,
                            api = container.api,
                            onBack = { secondary = null },
                        )

                        is SecondaryRoute.Trash -> TrashScreen(
                            node = sec.node,
                            api = container.api,
                            onBack = { secondary = null; refreshRemote(probeFirst = false) },
                        )
                    }
                } else {
                    HorizontalPager(
                        state = pagerState,
                        flingBehavior = flingBehavior(
                            state = pagerState,
                            snapAnimationSpec = PagerNavigationSpringSpec,
                        ),
                        modifier = Modifier
                            .fillMaxSize()
                            .then(if (backdrop != null) Modifier.layerBackdrop(backdrop) else Modifier)
                            .background(colors.background),
                        key = { RootTab.entries[it].name },
                    ) { page ->
                        when (RootTab.entries[page]) {
                            RootTab.Transfers -> TransfersScreen(
                                tasks = tasks,
                                cloudJobs = openListJobs,
                                tgJobs = tgJobs,
                                requestedSubTab = requestedTransfersSubTab,
                                onConsumeSubTab = { requestedTransfersSubTab = null },
                                activeNode = activeNode,
                                listState = listStates[page],
                                chromeState = tabChrome[page].takeUnless { rail },
                                onPickFiles = { pickFilesLauncher.launch(arrayOf("*/*")) },
                                onPickFolder = { pickFolderLauncher.launch(null) },
                                onPause = container.transferEngine::pauseTask,
                                onResume = container.transferEngine::resumeTask,
                                onCancel = { container.transferEngine.cancelTask(it, true) },
                                onPauseAll = container.transferEngine::pauseAll,
                                onResumeAll = container.transferEngine::resumeAll,
                                onClearCompleted = container.transferEngine::clearCompleted,
                                onRefreshCloudJobs = { refreshDownloadsAndCloud(silent = false) },
                                onRetryCloudJob = { id ->
                                    val n = activeNode ?: return@TransfersScreen
                                    scope.launch {
                                        runCatching { container.api.retryOpenListJob(n.activeUrl, n.token, id) }
                                            .onSuccess { refreshDownloadsAndCloud(silent = true) }
                                    }
                                },
                                onCancelCloudJob = { id ->
                                    val n = activeNode ?: return@TransfersScreen
                                    scope.launch {
                                        runCatching { container.api.cancelOpenListJob(n.activeUrl, n.token, id) }
                                            .onSuccess { refreshDownloadsAndCloud(silent = true) }
                                    }
                                },
                                onDeleteCloudJob = { id ->
                                    val n = activeNode ?: return@TransfersScreen
                                    scope.launch {
                                        runCatching { container.api.deleteOpenListJob(n.activeUrl, n.token, id) }
                                            .onSuccess { refreshDownloadsAndCloud(silent = true) }
                                    }
                                },
                                onClearCloudJobs = {
                                    val n = activeNode ?: return@TransfersScreen
                                    scope.launch {
                                        runCatching { container.api.clearOpenListJobs(n.activeUrl, n.token) }
                                            .onSuccess { refreshDownloadsAndCloud(silent = true) }
                                    }
                                },
                                onRefreshTGJobs = { refreshDownloadsAndCloud(silent = false) },
                                onRetryTGJob = { id ->
                                    val n = activeNode ?: return@TransfersScreen
                                    scope.launch {
                                        runCatching { container.api.retryTGJob(n.activeUrl, n.token, id) }
                                            .onSuccess { refreshDownloadsAndCloud(silent = true) }
                                    }
                                },
                                onCancelTGJob = { id ->
                                    val n = activeNode ?: return@TransfersScreen
                                    scope.launch {
                                        runCatching { container.api.cancelTGJob(n.activeUrl, n.token, id) }
                                            .onSuccess { refreshDownloadsAndCloud(silent = true) }
                                    }
                                },
                                onDeleteTGJob = { id ->
                                    val n = activeNode ?: return@TransfersScreen
                                    scope.launch {
                                        runCatching { container.api.deleteTGJob(n.activeUrl, n.token, id) }
                                            .onSuccess { refreshDownloadsAndCloud(silent = true) }
                                    }
                                },
                                onClearTGJobs = {
                                    val n = activeNode ?: return@TransfersScreen
                                    scope.launch {
                                        runCatching { container.api.clearTGJobs(n.activeUrl, n.token) }
                                            .onSuccess { refreshDownloadsAndCloud(silent = true) }
                                    }
                                },
                                onAddNode = { secondary = SecondaryRoute.ServerEditor(null) },
                            )

                            RootTab.Downloads -> DownloadsScreen(
                                activeNode = activeNode,
                                roots = roots,
                                openListProfiles = openListProfiles,
                                tgProfiles = tgProfiles,
                                siteCookies = siteCookies,
                                tasks = downloadTasks,
                                loading = downloadsLoading,
                                error = downloadsError,
                                needsLogin = needsLogin,
                                prefilledUrl = incomingSharedUrl,
                                onConsumePrefilledUrl = onConsumeSharedUrl,
                                api = container.api,
                                listState = listStates[page],
                                chromeState = tabChrome[page].takeUnless { rail },
                                onRefresh = { refreshDownloadsAndCloud(silent = false) },
                                onOpenLogin = {
                                    activeNode?.let { secondary = SecondaryRoute.NodeLogin(it, maxSessionHours) }
                                },
                                onOpenAddNode = { secondary = SecondaryRoute.ServerEditor(null) },
                                onPause = { id ->
                                    val n = activeNode ?: return@DownloadsScreen
                                    scope.launch {
                                        runCatching { container.api.pauseDownload(n.activeUrl, n.token, id) }
                                            .onSuccess { refreshDownloadsAndCloud(silent = true) }
                                    }
                                },
                                onResume = { id ->
                                    val n = activeNode ?: return@DownloadsScreen
                                    scope.launch {
                                        runCatching { container.api.resumeDownload(n.activeUrl, n.token, id) }
                                            .onSuccess { refreshDownloadsAndCloud(silent = true) }
                                    }
                                },
                                onRetry = { id ->
                                    val n = activeNode ?: return@DownloadsScreen
                                    scope.launch {
                                        runCatching { container.api.retryDownload(n.activeUrl, n.token, id) }
                                            .onSuccess { refreshDownloadsAndCloud(silent = true) }
                                    }
                                },
                                onDelete = { id ->
                                    val n = activeNode ?: return@DownloadsScreen
                                    scope.launch {
                                        runCatching { container.api.deleteDownload(n.activeUrl, n.token, id, false) }
                                            .onSuccess { refreshDownloadsAndCloud(silent = true) }
                                    }
                                },
                                onPreviewCompleted = { rid, rel, name, size ->
                                    val n = activeNode ?: return@DownloadsScreen
                                    val fe = FileEntry(name = name, path = rel, isDir = false, size = size, mtime = 0L)
                                    secondary = SecondaryRoute.FilePreview(n, rid, fe, listOf(fe))
                                },
                                onPushToTG = { rid, rel ->
                                    tgPushTarget = rid to listOf(rel)
                                },
                                onTransferToCloud = { rid, rel ->
                                    cloudTransferTarget = rid to listOf(rel)
                                },
                            )

                            RootTab.Files -> FilesScreen(
                                nodes = nodes,
                                activeNode = activeNode,
                                roots = roots,
                                activeRootId = activeRootId,
                                currentPath = currentPath,
                                entries = fileEntries,
                                query = fileQuery,
                                loading = filesLoading,
                                error = filesError,
                                needsLogin = needsLogin,
                                listState = listStates[page],
                                chromeState = tabChrome[page].takeUnless { rail },
                                onQueryChange = { fileQuery = it },
                                onSelectNode = { n ->
                                    scope.launch { container.prefs.setActiveNodeId(n.id) }
                                },
                                onSelectRoot = { rid ->
                                    activeRootId = rid
                                    currentPath = ""
                                },
                                onNavigatePath = { next ->
                                    currentPath = next
                                    fileQuery = ""
                                },
                                onRefresh = { refreshRemote(probeFirst = true) },
                                onUploadFilesHere = { pickFilesLauncher.launch(arrayOf("*/*")) },
                                onUploadFolderHere = { pickFolderLauncher.launch(null) },
                                onCreateFolder = { name ->
                                    val node = activeNode ?: return@FilesScreen
                                    val full = if (currentPath.isEmpty()) name else "$currentPath/$name"
                                    scope.launch {
                                        runCatching { container.api.mkdir(node.activeUrl, node.token, activeRootId, full) }
                                            .onSuccess { refreshRemote(false) }
                                            .onFailure { Toast.makeText(context, it.message, Toast.LENGTH_SHORT).show() }
                                    }
                                },
                                onRenameEntry = { entry, newName ->
                                    val node = activeNode ?: return@FilesScreen
                                    scope.launch {
                                        runCatching { container.api.rename(node.activeUrl, node.token, activeRootId, entry.path, newName) }
                                            .onSuccess { refreshRemote(false) }
                                            .onFailure { Toast.makeText(context, it.message, Toast.LENGTH_SHORT).show() }
                                    }
                                },
                                onDeleteEntries = { paths ->
                                    val node = activeNode ?: return@FilesScreen
                                    scope.launch {
                                        runCatching { container.api.deleteFiles(node.activeUrl, node.token, activeRootId, paths) }
                                            .onSuccess { refreshRemote(false) }
                                            .onFailure { Toast.makeText(context, it.message, Toast.LENGTH_SHORT).show() }
                                    }
                                },
                                onDownloadEntry = { entry ->
                                    val node = activeNode ?: return@FilesScreen
                                    scope.launch {
                                        Toast.makeText(context, "开始下载 ${entry.name}…", Toast.LENGTH_SHORT).show()
                                        runCatching {
                                            downloadToPublicDownloads(context, container, node, activeRootId, entry)
                                        }.onSuccess {
                                            Toast.makeText(context, "已保存至 Downloads/${entry.name}", Toast.LENGTH_LONG).show()
                                        }.onFailure {
                                            Toast.makeText(context, "下载失败：${it.message}", Toast.LENGTH_LONG).show()
                                        }
                                    }
                                },
                                onPreviewEntry = { entry, siblings ->
                                    val node = activeNode ?: return@FilesScreen
                                    secondary = SecondaryRoute.FilePreview(node, activeRootId, entry, siblings)
                                },
                                onTransferEntriesToCloud = { paths ->
                                    cloudTransferTarget = activeRootId to paths
                                },
                                onPushEntriesToTG = { paths ->
                                    tgPushTarget = activeRootId to paths
                                },
                                onCreateLinkForEntry = { relPath, _, type ->
                                    val node = activeNode ?: return@FilesScreen
                                    scope.launch {
                                        runCatching {
                                            val lnk = container.api.createLink(
                                                baseUrl = node.activeUrl,
                                                token = node.token,
                                                type = type,
                                                rootId = activeRootId,
                                                relPath = relPath,
                                            )
                                            val origin = node.wanUrl.ifEmpty { node.activeUrl }.trimEnd('/')
                                            val p = if (lnk.type == "collect") "c" else "s"
                                            createdLinkUrl = "$origin/$p/${lnk.code}"
                                        }.onFailure {
                                            Toast.makeText(context, "生成链接失败：${it.message}", Toast.LENGTH_SHORT).show()
                                        }
                                    }
                                },
                                onOpenLogin = {
                                    activeNode?.let { secondary = SecondaryRoute.NodeLogin(it, maxSessionHours) }
                                },
                                onOpenAddNode = { secondary = SecondaryRoute.ServerEditor(null) },
                                onOpenTrash = { activeNode?.let { secondary = SecondaryRoute.Trash(it) } },
                                onOpenLinks = { activeNode?.let { secondary = SecondaryRoute.ShareLinks(it) } },
                            )

                            RootTab.Settings -> SettingsScreen(
                                nodes = nodes,
                                activeNodeId = activeNode?.id.orEmpty(),
                                transferPrefs = transferPrefs,
                                appearance = appearance,
                                listState = listStates[page],
                                chromeState = tabChrome[page].takeUnless { rail },
                                onEditNode = { secondary = SecondaryRoute.ServerEditor(it) },
                                onOpenOpenList = { activeNode?.let { secondary = SecondaryRoute.OpenListManager(it) } },
                                onOpenTelegram = { activeNode?.let { secondary = SecondaryRoute.TelegramManager(it) } },
                                onOpenLinks = { activeNode?.let { secondary = SecondaryRoute.ShareLinks(it) } },
                                onOpenTrash = { activeNode?.let { secondary = SecondaryRoute.Trash(it) } },
                                onUpdateTransferPrefs = { transform ->
                                    scope.launch { container.prefs.updateTransferPrefs(transform) }
                                },
                                onUpdateAppearance = { transform ->
                                    scope.launch { container.prefs.updateAppearance(transform) }
                                },
                            )
                        }
                    }

                    if (!rail) {
                        CompositionLocalProvider(
                            LocalDkBackdrop provides backdrop,
                            LocalDkBottomBarVisible provides (chromeState.bottomBarVisible && !WindowInsets.isImeVisible),
                        ) {
                            DropDockPagerDock(
                                pager = pagerState,
                                requested = requestedTab,
                                items = navItems,
                                onSelect = ::goToTab,
                                glass = appearance.glass,
                                modifier = Modifier.align(Alignment.BottomCenter),
                            )
                        }
                    }
                }
            }
        }

        // OpenList Cloud Transfer BottomSheet
        val ct = cloudTransferTarget
        OpenListTransferSheet(
            visible = ct != null,
            onDismiss = { cloudTransferTarget = null },
            node = activeNode,
            rootId = ct?.first.orEmpty(),
            paths = ct?.second.orEmpty(),
            profiles = openListProfiles,
            api = container.api,
            onSubmitted = { count ->
                Toast.makeText(context, "已加入 $count 项 OpenList 转存队列", Toast.LENGTH_SHORT).show()
                refreshDownloadsAndCloud(silent = true)
                secondary = null
                requestedTransfersSubTab = 2
                goToTab(RootTab.Transfers.ordinal)
            },
            onOpenProfileManager = {
                activeNode?.let { secondary = SecondaryRoute.OpenListManager(it) }
            },
        )

        // Telegram Group Push BottomSheet
        val tt = tgPushTarget
        TelegramPushSheet(
            visible = tt != null,
            onDismiss = { tgPushTarget = null },
            node = activeNode,
            rootId = tt?.first.orEmpty(),
            paths = tt?.second.orEmpty(),
            profiles = tgProfiles,
            api = container.api,
            onSubmitted = { count ->
                Toast.makeText(context, "已加入 $count 项 Telegram 推送队列", Toast.LENGTH_SHORT).show()
                refreshDownloadsAndCloud(silent = true)
                secondary = null
                requestedTransfersSubTab = 3
                goToTab(RootTab.Transfers.ordinal)
            },
            onOpenProfileManager = {
                activeNode?.let { secondary = SecondaryRoute.TelegramManager(it) }
            },
        )

        // Generated Link Copy Sheet
        val linkUrl = createdLinkUrl
        DkBottomSheet(
            visible = linkUrl != null,
            onDismiss = { createdLinkUrl = null },
            title = "临时链接已生成",
        ) {
            if (linkUrl != null) {
                DkCodeBlock(code = linkUrl, codeLabel = "链接地址", copyLabel = "复制")
            }
        }

        // System Share-Sheet Upload Target Picker
        var shareSubDir by remember(incomingSharedUris) { mutableStateOf(currentPath) }
        DkBottomSheet(
            visible = incomingSharedUris.isNotEmpty(),
            onDismiss = onConsumeSharedUris,
            title = "分享到 DropDock (${incomingSharedUris.size} 项)",
        ) {
            if (activeNode == null) {
                DkText("请先添加一个 DropDock 服务端节点后再进行分享上传。", style = DkTextStyle.Body)
                Spacer(Modifier.height(DkSpacing.md))
                DkButton(
                    text = "前往添加节点",
                    onClick = {
                        onConsumeSharedUris()
                        secondary = SecondaryRoute.ServerEditor(null)
                    },
                    modifier = Modifier.fillMaxWidth(),
                )
            } else {
                DkText(
                    text = "目标节点：${activeNode.name}",
                    style = DkTextStyle.Subtitle,
                )
                if (roots.size > 1) {
                    Spacer(Modifier.height(DkSpacing.sm))
                    DkChipGroup(
                        options = roots,
                        selected = roots.firstOrNull { it.id == activeRootId } ?: roots.first(),
                        onSelect = { activeRootId = it.id },
                        label = { it.name },
                    )
                }
                Spacer(Modifier.height(DkSpacing.sm))
                DkFormField(
                    label = "目标相对目录（留空上传至根目录）",
                    value = shareSubDir,
                    onValueChange = { shareSubDir = it },
                )
                Spacer(Modifier.height(DkSpacing.md))
                DkButton(
                    text = "立即开始后台断点上传",
                    onClick = {
                        val urisToUpload = incomingSharedUris.toList()
                        val targetRoot = activeRootId.ifEmpty { roots.firstOrNull()?.id ?: "uploads" }
                        onConsumeSharedUris()
                        scope.launch {
                            container.transferEngine.enqueueUris(urisToUpload, activeNode.id, targetRoot, shareSubDir.trim())
                            secondary = null
                            goToTab(RootTab.Transfers.ordinal)
                        }
                    },
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        }
    }
}

@Composable
private fun DropDockPagerDock(
    pager: PagerState,
    requested: Int?,
    items: List<DkNavItem>,
    onSelect: (Int) -> Unit,
    glass: Boolean,
    modifier: Modifier,
) {
    DkBottomBar(
        items = items,
        selectedIndex = requested ?: pager.currentPage,
        pageOffset = requested?.toFloat() ?: (pager.currentPage + pager.currentPageOffsetFraction),
        onSelect = onSelect,
        glass = glass,
        modifier = modifier,
    )
}

private suspend fun downloadToPublicDownloads(
    context: android.content.Context,
    container: AppContainer,
    node: ServerNode,
    rootId: String,
    entry: FileEntry,
) = withContext(Dispatchers.IO) {
    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
        val values = ContentValues().apply {
            put(MediaStore.Downloads.DISPLAY_NAME, entry.name)
            put(MediaStore.Downloads.RELATIVE_PATH, Environment.DIRECTORY_DOWNLOADS + "/DropDock")
        }
        val uri = context.contentResolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values)
            ?: throw IllegalStateException("无法创建下载文件")
        context.contentResolver.openOutputStream(uri)?.use { out ->
            container.api.downloadFile(node.activeUrl, node.token, rootId, entry.path, out)
        }
    } else {
        val dir = context.getExternalFilesDir(Environment.DIRECTORY_DOWNLOADS) ?: context.filesDir
        dir.mkdirs()
        FileOutputStream(File(dir, entry.name)).use { out ->
            container.api.downloadFile(node.activeUrl, node.token, rootId, entry.path, out)
        }
    }
}
