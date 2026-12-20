package dev.dropdock.app.data

import android.content.Context
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.emptyPreferences
import androidx.datastore.preferences.core.intPreferencesKey
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import dev.daji.designkit.core.theme.DkColorMode
import dev.daji.designkit.core.theme.DkUiMode
import dev.dropdock.app.model.AppearancePrefs
import dev.dropdock.app.model.ConflictPolicy
import dev.dropdock.app.model.ServerNode
import dev.dropdock.app.model.TransferPrefs
import dev.dropdock.app.model.decodeNodesJson
import dev.dropdock.app.model.encodeNodesJson
import java.io.IOException
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.catch
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map

private val Context.dropDockStore by preferencesDataStore(name = "dropdock_prefs")

class AppPreferences(private val context: Context) {

    private object Keys {
        val NODES_JSON = stringPreferencesKey("nodes_json")
        val ACTIVE_NODE_ID = stringPreferencesKey("active_node_id")

        val WIFI_ONLY = booleanPreferencesKey("wifi_only")
        val CONCURRENCY = intPreferencesKey("concurrency")
        val WAN_CHUNK_MB = intPreferencesKey("wan_chunk_mb")
        val LAN_CHUNK_MB = intPreferencesKey("lan_chunk_mb")
        val SPEED_LIMIT_MBPS = intPreferencesKey("speed_limit_mbps")
        val CONFLICT_POLICY = stringPreferencesKey("conflict_policy")

        val UI_MODE = stringPreferencesKey("ui_mode")
        val COLOR_MODE = stringPreferencesKey("color_mode")
        val KEY_COLOR = intPreferencesKey("key_color")
        val GLASS = booleanPreferencesKey("glass")
        val PURE_BLACK = booleanPreferencesKey("pure_black")
        val REDUCED_MOTION = booleanPreferencesKey("reduced_motion")
    }

    private val safeData: Flow<Preferences> = context.dropDockStore.data.catch { e ->
        if (e is IOException) emit(emptyPreferences()) else throw e
    }

    val nodesFlow: Flow<List<ServerNode>> = safeData.map { p ->
        decodeNodesJson(p[Keys.NODES_JSON].orEmpty())
    }

    val activeNodeIdFlow: Flow<String> = safeData.map { p ->
        p[Keys.ACTIVE_NODE_ID].orEmpty()
    }

    val transferPrefsFlow: Flow<TransferPrefs> = safeData.map { p ->
        TransferPrefs(
            wifiOnly = p[Keys.WIFI_ONLY] ?: false,
            concurrency = (p[Keys.CONCURRENCY] ?: 3).coerceIn(1, 6),
            wanChunkMb = (p[Keys.WAN_CHUNK_MB] ?: 8).coerceIn(1, 64),
            lanChunkMb = (p[Keys.LAN_CHUNK_MB] ?: 16).coerceIn(2, 64),
            speedLimitMbps = (p[Keys.SPEED_LIMIT_MBPS] ?: 0).coerceAtLeast(0),
            conflictPolicy = ConflictPolicy.fromApi(p[Keys.CONFLICT_POLICY] ?: "rename"),
        )
    }

    val appearanceFlow: Flow<AppearancePrefs> = safeData.map { p ->
        AppearancePrefs(
            uiMode = runCatching { DkUiMode.valueOf(p[Keys.UI_MODE] ?: "Miuix") }
                .getOrDefault(DkUiMode.Miuix),
            colorMode = runCatching { DkColorMode.valueOf(p[Keys.COLOR_MODE] ?: "SYSTEM") }
                .getOrDefault(DkColorMode.SYSTEM),
            keyColor = p[Keys.KEY_COLOR] ?: 0xFF4F46E5.toInt(),
            glass = p[Keys.GLASS] ?: true,
            pureBlack = p[Keys.PURE_BLACK] ?: false,
            reducedMotion = p[Keys.REDUCED_MOTION] ?: false,
        )
    }

    suspend fun getNodes(): List<ServerNode> = nodesFlow.first()

    suspend fun getTransferPrefs(): TransferPrefs = transferPrefsFlow.first()

    suspend fun upsertNode(node: ServerNode): ServerNode {
        val clean = node.copy(
            lanUrl = normalizeUrl(node.lanUrl),
            wanUrl = normalizeUrl(node.wanUrl),
            name = node.name.trim().ifEmpty { normalizeUrl(node.lanUrl).ifEmpty { normalizeUrl(node.wanUrl) } },
        )
        context.dropDockStore.edit { p ->
            val list = decodeNodesJson(p[Keys.NODES_JSON].orEmpty()).toMutableList()
            val idx = list.indexOfFirst { it.id == clean.id }
            if (idx >= 0) list[idx] = clean else list.add(clean)
            p[Keys.NODES_JSON] = encodeNodesJson(list)
            if (p[Keys.ACTIVE_NODE_ID].isNullOrEmpty()) {
                p[Keys.ACTIVE_NODE_ID] = clean.id
            }
        }
        return clean
    }

    suspend fun updateNode(nodeId: String, transform: (ServerNode) -> ServerNode): ServerNode? {
        var updated: ServerNode? = null
        context.dropDockStore.edit { p ->
            val list = decodeNodesJson(p[Keys.NODES_JSON].orEmpty()).toMutableList()
            val idx = list.indexOfFirst { it.id == nodeId }
            if (idx >= 0) {
                val next = transform(list[idx])
                list[idx] = next
                updated = next
                p[Keys.NODES_JSON] = encodeNodesJson(list)
            }
        }
        return updated
    }

    suspend fun deleteNode(nodeId: String) {
        context.dropDockStore.edit { p ->
            val list = decodeNodesJson(p[Keys.NODES_JSON].orEmpty()).filterNot { it.id == nodeId }
            p[Keys.NODES_JSON] = encodeNodesJson(list)
            if (p[Keys.ACTIVE_NODE_ID] == nodeId) {
                p[Keys.ACTIVE_NODE_ID] = list.firstOrNull()?.id.orEmpty()
            }
        }
    }

    suspend fun setActiveNodeId(nodeId: String) {
        context.dropDockStore.edit { p -> p[Keys.ACTIVE_NODE_ID] = nodeId }
    }

    suspend fun updateTransferPrefs(transform: (TransferPrefs) -> TransferPrefs) {
        context.dropDockStore.edit { p ->
            val cur = TransferPrefs(
                wifiOnly = p[Keys.WIFI_ONLY] ?: false,
                concurrency = (p[Keys.CONCURRENCY] ?: 3).coerceIn(1, 6),
                wanChunkMb = (p[Keys.WAN_CHUNK_MB] ?: 8).coerceIn(1, 64),
                lanChunkMb = (p[Keys.LAN_CHUNK_MB] ?: 16).coerceIn(2, 64),
                speedLimitMbps = (p[Keys.SPEED_LIMIT_MBPS] ?: 0).coerceAtLeast(0),
                conflictPolicy = ConflictPolicy.fromApi(p[Keys.CONFLICT_POLICY] ?: "rename"),
            )
            val next = transform(cur)
            p[Keys.WIFI_ONLY] = next.wifiOnly
            p[Keys.CONCURRENCY] = next.concurrency.coerceIn(1, 6)
            p[Keys.WAN_CHUNK_MB] = next.wanChunkMb.coerceIn(1, 64)
            p[Keys.LAN_CHUNK_MB] = next.lanChunkMb.coerceIn(2, 64)
            p[Keys.SPEED_LIMIT_MBPS] = next.speedLimitMbps.coerceAtLeast(0)
            p[Keys.CONFLICT_POLICY] = next.conflictPolicy.apiValue
        }
    }

    suspend fun updateAppearance(transform: (AppearancePrefs) -> AppearancePrefs) {
        context.dropDockStore.edit { p ->
            val cur = AppearancePrefs(
                uiMode = runCatching { DkUiMode.valueOf(p[Keys.UI_MODE] ?: "Miuix") }.getOrDefault(DkUiMode.Miuix),
                colorMode = runCatching { DkColorMode.valueOf(p[Keys.COLOR_MODE] ?: "SYSTEM") }.getOrDefault(DkColorMode.SYSTEM),
                keyColor = p[Keys.KEY_COLOR] ?: 0xFF4F46E5.toInt(),
                glass = p[Keys.GLASS] ?: true,
                pureBlack = p[Keys.PURE_BLACK] ?: false,
                reducedMotion = p[Keys.REDUCED_MOTION] ?: false,
            )
            val next = transform(cur)
            p[Keys.UI_MODE] = next.uiMode.name
            p[Keys.COLOR_MODE] = next.colorMode.name
            p[Keys.KEY_COLOR] = next.keyColor
            p[Keys.GLASS] = next.glass
            p[Keys.PURE_BLACK] = next.pureBlack
            p[Keys.REDUCED_MOTION] = next.reducedMotion
        }
    }

    companion object {
        fun normalizeUrl(raw: String): String {
            val t = raw.trim().trimEnd('/')
            if (t.isEmpty()) return ""
            return if (t.startsWith("http://") || t.startsWith("https://")) t else "http://$t"
        }
    }
}
