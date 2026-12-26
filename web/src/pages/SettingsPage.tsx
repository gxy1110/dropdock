import React, { useEffect, useState } from 'react';
import {
  Bell,
  Check,
  Clock,
  CloudDownload,
  CloudUpload,
  Cookie,
  Copy,
  HardDrive,
  KeyRound,
  Lock,
  LogOut,
  Plus,
  RefreshCw,
  Save,
  Send,
  ShieldCheck,
  Trash2,
  Wrench,
} from 'lucide-react';
import { OpenListSettingsPanel } from '../components/OpenListSettingsPanel';
import { TgSettingsPanel } from '../components/TgSettingsPanel';
import {
  APIKeyItem,
  AdvancedSettings,
  RuntimeSettings,
  SettingsResponse,
  SiteCookieItem,
  ToolStatus,
  api,
  getActiveNodeId,
  setAdminToken,
} from '../lib/api';
import { copyText } from '../lib/clipboard';
import { desktopBridge, isTauriDesktop } from '../lib/desktop';
import { formatTime } from '../lib/format';

interface Props {
  sessionExpiresAt: number;
  onServerNameChanged: (name: string) => void;
  onLoggedOutAll: () => void;
  onSessionUpdated: (expiresAt: number) => void;
}

type SettingsTab = 'general' | 'openlist' | 'tg' | 'downloads' | 'notify';

const TTL_PRESETS = [
  { label: '1 小时', hours: 1 },
  { label: '6 小时', hours: 6 },
  { label: '12 小时', hours: 12 },
  { label: '24 小时', hours: 24 },
  { label: '7 天', hours: 168 },
  { label: '30 天', hours: 720 },
];

export const SettingsPage: React.FC<Props> = ({
  sessionExpiresAt,
  onServerNameChanged,
  onLoggedOutAll,
  onSessionUpdated,
}) => {
  const [tab, setTab] = useState<SettingsTab>('general');
  const [data, setData] = useState<SettingsResponse | null>(null);
  const [form, setForm] = useState<RuntimeSettings | null>(null);
  const [adv, setAdv] = useState<AdvancedSettings | null>(null);
  const [tools, setTools] = useState<ToolStatus[]>([]);
  const [cookies, setCookies] = useState<SiteCookieItem[]>([]);
  const [apiKeys, setApiKeys] = useState<APIKeyItem[]>([]);

  const [saving, setSaving] = useState(false);
  const [notice, setNotice] = useState('');
  const [errMsg, setErrMsg] = useState('');

  // Password change
  const [curPw, setCurPw] = useState('');
  const [newPw, setNewPw] = useState('');
  const [pwMsg, setPwMsg] = useState('');
  const [pwErr, setPwErr] = useState('');

  // yt-dlp update
  const [updatingYt, setUpdatingYt] = useState(false);

  // Cookie form
  const [ckName, setCkName] = useState('');
  const [ckDomain, setCkDomain] = useState('');
  const [ckContent, setCkContent] = useState('');

  // API Key form
  const [newKeyName, setNewKeyName] = useState('');
  const [createdKey, setCreatedKey] = useState('');
  const [copiedKey, setCopiedKey] = useState(false);

  // Notify test
  const [testingNotify, setTestingNotify] = useState(false);

  useEffect(() => {
    Promise.all([
      api.getSettings(),
      api.getAdvancedSettings(),
      api.downloadToolsStatus().catch(() => ({ tools: [] as ToolStatus[] })),
      api.listCookies().catch(() => ({ cookies: [] as SiteCookieItem[] })),
      api.listAPIKeys().catch(() => ({ keys: [] as APIKeyItem[] })),
    ]).then(([sRes, aRes, tRes, cRes, kRes]) => {
      setData(sRes);
      setForm(sRes.runtime);
      setAdv(aRes.settings);
      setTools(tRes.tools || []);
      setCookies(cRes.cookies || []);
      setApiKeys(kRes.keys || []);
    });
  }, []);

  const handleSaveRuntime = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!form) return;
    setSaving(true);
    setNotice('');
    try {
      const res = await api.updateSettings({
        server_name: form.server_name,
        trash_enabled: form.trash_enabled,
        trash_ttl_days: form.trash_ttl_days,
        upload_ttl_days: form.upload_ttl_days,
        default_wan_chunk_mb: form.default_wan_chunk_mb,
        default_lan_chunk_mb: form.default_lan_chunk_mb,
        session_ttl_hours: form.session_ttl_hours,
        invalidate_on_restart: form.invalidate_on_restart,
      });
      setForm(res.runtime);
      onServerNameChanged(res.runtime.server_name);
      setNotice('运行参数与登录策略已保存并实时生效');
    } finally {
      setSaving(false);
    }
  };

  const handleSaveAdv = async (next: AdvancedSettings) => {
    setSaving(true);
    setNotice('');
    setErrMsg('');
    try {
      const res = await api.updateAdvancedSettings(next);
      setAdv(res.settings);
      setNotice('设置已保存并实时生效');
    } catch (err) {
      const msg = err instanceof Error ? err.message : '保存失败';
      setErrMsg(msg);
      throw err;
    } finally {
      setSaving(false);
    }
  };

  const handleChangePw = async (e: React.FormEvent) => {
    e.preventDefault();
    setPwMsg('');
    setPwErr('');
    try {
      const res = await api.changePassword(curPw, newPw);
      if (res.token) {
        setAdminToken(res.token);
        if (isTauriDesktop() && getActiveNodeId()) {
          await desktopBridge.nodesUpdateToken(getActiveNodeId(), res.token).catch(() => {});
        }
        if (res.expires_at) onSessionUpdated(res.expires_at);
      }
      setCurPw('');
      setNewPw('');
      setPwMsg('管理员密码已更新，其他已登录设备已强制下线');
    } catch (err) {
      setPwErr(err instanceof Error ? err.message : '修改密码失败');
    }
  };

  const handleLogoutAll = async () => {
    if (!window.confirm('确定注销所有已登录设备（包括当前浏览器）吗？')) return;
    await api.logoutAll();
    onLoggedOutAll();
  };

  const handleUpdateYtdlp = async () => {
    setUpdatingYt(true);
    setNotice('');
    setErrMsg('');
    try {
      const res = await api.updateYtdlp();
      const tRes = await api.downloadToolsStatus();
      setTools(tRes.tools || []);
      setNotice(`yt-dlp 已更新至 ${res.version}`);
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : '更新 yt-dlp 失败');
    } finally {
      setUpdatingYt(false);
    }
  };

  const handleAddCookie = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!ckContent.trim()) return;
    setErrMsg('');
    try {
      await api.saveCookie({
        name: ckName.trim() || ckDomain.trim() || 'cookies',
        domain: ckDomain.trim() || '*',
        content: ckContent,
      });
      setCkName('');
      setCkDomain('');
      setCkContent('');
      const res = await api.listCookies();
      setCookies(res.cookies || []);
      setNotice('域名 Cookie 已保存');
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : '保存 Cookie 失败');
    }
  };

  const handleCreateAPIKey = async (e: React.FormEvent) => {
    e.preventDefault();
    setErrMsg('');
    try {
      const res = await api.createAPIKey(newKeyName.trim() || '自动化密钥');
      setCreatedKey(res.api_key);
      setNewKeyName('');
      const list = await api.listAPIKeys();
      setApiKeys(list.keys || []);
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : '创建 API Key 失败');
    }
  };

  const handleTestNotify = async () => {
    setTestingNotify(true);
    setNotice('');
    setErrMsg('');
    try {
      await api.testNotify();
      setNotice('测试通知已发送，请检查 Bark / Telegram / Webhook');
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : '测试通知失败');
    } finally {
      setTestingNotify(false);
    }
  };

  if (!data || !form || !adv) {
    return <div className="py-12 text-center text-sm text-slate-400">加载服务端配置...</div>;
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-bold text-slate-900 dark:text-white">系统设置</h1>
          <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
            DropDock v{data.version} · 节点标识 <span className="font-mono">{form.server_id}</span>
          </p>
        </div>

        <div className="flex flex-wrap rounded-xl bg-slate-200/70 p-1 text-xs font-medium dark:bg-slate-800">
          {(
            [
              ['general', '常规与安全', ShieldCheck],
              ['openlist', 'OpenList 云盘', CloudUpload],
              ['tg', 'Telegram 推送', Send],
              ['downloads', '离线下载与工具', CloudDownload],
              ['notify', '通知与 API Key', Bell],
            ] as const
          ).map(([id, label, Icon]) => (
            <button
              key={id}
              type="button"
              onClick={() => {
                setTab(id);
                setNotice('');
                setErrMsg('');
              }}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 transition ${
                tab === id
                  ? 'bg-white text-indigo-600 shadow-xs dark:bg-slate-900 dark:text-indigo-400'
                  : 'text-slate-600 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white'
              }`}
            >
              <Icon className="h-3.5 w-3.5" />
              {label}
            </button>
          ))}
        </div>
      </div>

      {notice && (
        <div className="rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-2.5 text-xs text-emerald-700 dark:border-emerald-900 dark:bg-emerald-950/40 dark:text-emerald-300">
          {notice}
        </div>
      )}
      {errMsg && (
        <div className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-2.5 text-xs text-rose-700 dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-300">
          {errMsg}
        </div>
      )}

      {/* TAB 1: General & Security */}
      {tab === 'general' && (
        <div className="space-y-6">
          <form
            onSubmit={handleSaveRuntime}
            className="space-y-5 rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900"
          >
            <h2 className="text-sm font-semibold text-slate-900 dark:text-white">运行与上传参数（热生效）</h2>
            <div className="grid gap-4 sm:grid-cols-2">
              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">服务端展示名称</span>
                <input
                  value={form.server_name}
                  onChange={(e) => setForm({ ...form, server_name: e.target.value })}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-800"
                />
              </label>

              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">未完成 `.part` 断点保留天数</span>
                <input
                  type="number"
                  min={1}
                  max={90}
                  value={form.upload_ttl_days}
                  onChange={(e) => setForm({ ...form, upload_ttl_days: Number(e.target.value) })}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-800"
                />
              </label>

              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">
                  推荐公网分片大小 (MB，上限 {data.max_chunk_size_mb}MB)
                </span>
                <input
                  type="number"
                  min={1}
                  max={data.max_chunk_size_mb}
                  value={form.default_wan_chunk_mb}
                  onChange={(e) => setForm({ ...form, default_wan_chunk_mb: Number(e.target.value) })}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-800"
                />
              </label>

              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">推荐局域网分片大小 (MB)</span>
                <input
                  type="number"
                  min={2}
                  max={data.max_chunk_size_mb}
                  value={form.default_lan_chunk_mb}
                  onChange={(e) => setForm({ ...form, default_lan_chunk_mb: Number(e.target.value) })}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-800"
                />
              </label>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-4 rounded-xl border border-slate-200 p-3.5 dark:border-slate-800">
              <label className="flex cursor-pointer items-center gap-2.5">
                <input
                  type="checkbox"
                  checked={form.trash_enabled}
                  onChange={(e) => setForm({ ...form, trash_enabled: e.target.checked })}
                  className="h-4 w-4 rounded text-indigo-600"
                />
                <span className="text-sm font-medium text-slate-800 dark:text-slate-200">
                  启用同盘 `.trash` 回收站保护
                </span>
              </label>
              {form.trash_enabled && (
                <label className="flex items-center gap-2 text-xs text-slate-500">
                  <span>自动清理天数</span>
                  <input
                    type="number"
                    min={1}
                    max={365}
                    value={form.trash_ttl_days}
                    onChange={(e) => setForm({ ...form, trash_ttl_days: Number(e.target.value) })}
                    className="w-20 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 text-sm dark:border-slate-700 dark:bg-slate-800"
                  />
                </label>
              )}
            </div>

            <div className="space-y-3 rounded-xl border border-slate-200 p-4 dark:border-slate-800">
              <div className="flex items-center gap-2">
                <Clock className="h-4 w-4 text-indigo-500" />
                <h3 className="text-sm font-semibold text-slate-900 dark:text-white">登录有效期与重启安全策略</h3>
              </div>
              <div className="space-y-2">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="text-xs font-medium text-slate-500">默认/最大登录有效期（小时，1–720）</span>
                  <input
                    type="number"
                    min={1}
                    max={720}
                    value={form.session_ttl_hours}
                    onChange={(e) => setForm({ ...form, session_ttl_hours: Number(e.target.value) })}
                    className="w-24 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 text-sm tabular-nums dark:border-slate-700 dark:bg-slate-800"
                  />
                </div>
                <div className="flex flex-wrap gap-1.5">
                  {TTL_PRESETS.map((p) => (
                    <button
                      key={p.hours}
                      type="button"
                      onClick={() => setForm({ ...form, session_ttl_hours: p.hours })}
                      className={`rounded-lg px-2.5 py-1 text-xs font-medium transition ${
                        form.session_ttl_hours === p.hours
                          ? 'bg-indigo-600 text-white'
                          : 'bg-slate-100 text-slate-600 hover:bg-slate-200 dark:bg-slate-800 dark:text-slate-300'
                      }`}
                    >
                      {p.label}
                    </button>
                  ))}
                </div>
              </div>
              <label className="flex cursor-pointer items-start gap-2.5 pt-1">
                <input
                  type="checkbox"
                  checked={form.invalidate_on_restart}
                  onChange={(e) => setForm({ ...form, invalidate_on_restart: e.target.checked })}
                  className="mt-0.5 h-4 w-4 rounded text-indigo-600"
                />
                <span className="text-xs leading-relaxed text-slate-600 dark:text-slate-300">
                  <strong className="font-medium text-slate-800 dark:text-slate-100">重启容器/服务端后强制重新登录</strong>
                  （服务端重启后立即作废旧管理员会话）
                </span>
              </label>
              <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-3 text-xs text-slate-500 dark:border-slate-800">
                <span className="tabular-nums">
                  当前会话过期时间：{sessionExpiresAt ? formatTime(sessionExpiresAt) : '--'}
                </span>
                <button
                  type="button"
                  onClick={handleLogoutAll}
                  className="inline-flex items-center gap-1 rounded-lg border border-rose-200 px-2.5 py-1 font-medium text-rose-600 hover:bg-rose-50 dark:border-rose-900 dark:text-rose-400"
                >
                  <LogOut className="h-3.5 w-3.5" />
                  注销所有设备
                </button>
              </div>
            </div>

            <div className="flex justify-end">
              <button
                type="submit"
                disabled={saving}
                className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-500 disabled:opacity-50"
              >
                <Save className="h-4 w-4" />
                {saving ? '保存中...' : '保存设置'}
              </button>
            </div>
          </form>

          {/* Locked Storage Roots */}
          <div className="space-y-3 rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
            <div className="flex items-center gap-2">
              <ShieldCheck className="h-4 w-4 text-emerald-600" />
              <h2 className="text-sm font-semibold text-slate-900 dark:text-white">存储根目录白名单（只读锁定）</h2>
            </div>
            <div className="divide-y divide-slate-100 rounded-xl border border-slate-200 dark:divide-slate-800 dark:border-slate-800">
              {data.locked_roots.map((r) => (
                <div key={r.id} className="flex flex-wrap items-center justify-between gap-2 px-4 py-3 text-xs">
                  <span className="flex items-center gap-2 font-medium text-slate-800 dark:text-slate-200">
                    <HardDrive className="h-4 w-4 text-indigo-500" />
                    {r.name} <span className="font-mono text-slate-400">({r.id})</span>
                  </span>
                  <span className="font-mono text-slate-500 dark:text-slate-400">{r.path}</span>
                </div>
              ))}
            </div>
          </div>

          {/* Password Change */}
          <form
            onSubmit={handleChangePw}
            className="space-y-4 rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900"
          >
            <div className="flex items-center gap-2">
              <Lock className="h-4 w-4 text-indigo-500" />
              <h2 className="text-sm font-semibold text-slate-900 dark:text-white">修改管理员密码</h2>
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              <input
                type="password"
                value={curPw}
                onChange={(e) => setCurPw(e.target.value)}
                placeholder="当前密码"
                className="rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2 text-sm outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-800"
              />
              <input
                type="password"
                value={newPw}
                onChange={(e) => setNewPw(e.target.value)}
                placeholder="新密码（至少 6 位）"
                className="rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2 text-sm outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-800"
              />
            </div>
            {pwErr && <p className="text-xs text-rose-600">{pwErr}</p>}
            {pwMsg && <p className="text-xs text-emerald-600">{pwMsg}</p>}
            <div className="flex justify-end">
              <button
                type="submit"
                disabled={!curPw || newPw.length < 6}
                className="rounded-xl bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-800 disabled:opacity-40 dark:bg-indigo-600"
              >
                更新密码
              </button>
            </div>
          </form>
        </div>
      )}

      {/* TAB 2: OpenList Multi-Instance & Auto-Transfer Rules */}
      {tab === 'openlist' && (
        <OpenListSettingsPanel lockedRoots={data.locked_roots} adv={adv} onSaveAdv={handleSaveAdv} />
      )}

      {/* TAB 2.5: Telegram Push Targets & Auto-Push Rules */}
      {tab === 'tg' && <TgSettingsPanel adv={adv} onSaveAdv={handleSaveAdv} />}

      {/* TAB 3: Offline Downloads, External Tools & Site Cookies */}
      {tab === 'downloads' && (
        <div className="space-y-6">
          {/* External Tools Status */}
          <div className="space-y-3 rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h2 className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-white">
                <Wrench className="h-4 w-4 text-indigo-500" />
                流媒体混流与下载组件状态（ffmpeg / yt-dlp）
              </h2>
              <button
                type="button"
                disabled={updatingYt}
                onClick={handleUpdateYtdlp}
                className="inline-flex items-center gap-1.5 rounded-xl border border-indigo-200 bg-indigo-50 px-3 py-1.5 text-xs font-medium text-indigo-700 hover:bg-indigo-100 disabled:opacity-50 dark:border-indigo-900 dark:bg-indigo-950/50 dark:text-indigo-300"
              >
                <RefreshCw className={`h-3.5 w-3.5 ${updatingYt ? 'animate-spin' : ''}`} />
                {updatingYt ? '正在更新 yt-dlp...' : '在线更新 yt-dlp'}
              </button>
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              {tools.map((t) => (
                <div
                  key={t.name}
                  className="flex items-center justify-between rounded-xl border border-slate-200 px-4 py-3 dark:border-slate-800"
                >
                  <div className="min-w-0">
                    <div className="font-mono text-sm font-semibold text-slate-900 dark:text-white">{t.name}</div>
                    <div className="truncate font-mono text-[11px] text-slate-500">{t.version || t.path || '未检测到'}</div>
                  </div>
                  <span
                    className={`shrink-0 rounded-full px-2.5 py-0.5 text-[11px] font-medium ${
                      t.available
                        ? 'bg-emerald-100 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300'
                        : 'bg-rose-100 text-rose-700 dark:bg-rose-950 dark:text-rose-300'
                    }`}
                  >
                    {t.available ? '可用' : '未安装'}
                  </span>
                </div>
              ))}
            </div>
          </div>

          {/* Download Engine Settings */}
          <form
            onSubmit={(e) => {
              e.preventDefault();
              handleSaveAdv(adv);
            }}
            className="space-y-4 rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900"
          >
            <h2 className="text-sm font-semibold text-slate-900 dark:text-white">离线下载引擎默认参数</h2>
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">默认下载根目录</span>
                <select
                  value={adv.default_download_root}
                  onChange={(e) => setAdv({ ...adv, default_download_root: e.target.value })}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
                >
                  {data.locked_roots.map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.name} ({r.id})
                    </option>
                  ))}
                </select>
              </label>

              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">最大同时下载任务数 (1–20)</span>
                <input
                  type="number"
                  min={1}
                  max={20}
                  value={adv.max_concurrent_tasks}
                  onChange={(e) => setAdv({ ...adv, max_concurrent_tasks: Number(e.target.value) })}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
                />
              </label>

              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">单任务默认线程数 (1–32)</span>
                <input
                  type="number"
                  min={1}
                  max={32}
                  value={adv.default_threads}
                  onChange={(e) => setAdv({ ...adv, default_threads: Number(e.target.value) })}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
                />
              </label>

              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">全局下载限速 (MB/s，0 不限)</span>
                <input
                  type="number"
                  min={0}
                  value={Math.round((adv.global_speed_limit || 0) / (1024 * 1024))}
                  onChange={(e) =>
                    setAdv({ ...adv, global_speed_limit: Math.max(0, Number(e.target.value)) * 1024 * 1024 })
                  }
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
                />
              </label>

              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">全局代理 URL（HTTP/SOCKS5）</span>
                <input
                  value={adv.proxy_url}
                  onChange={(e) => setAdv({ ...adv, proxy_url: e.target.value })}
                  placeholder="http://127.0.0.1:7890"
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-sm dark:border-slate-700 dark:bg-slate-800"
                />
              </label>

              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">默认流媒体混流容器</span>
                <select
                  value={adv.default_stream_format}
                  onChange={(e) => setAdv({ ...adv, default_stream_format: e.target.value as 'mp4' | 'mkv' | 'ts' })}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
                >
                  <option value="mp4">MP4</option>
                  <option value="mkv">MKV</option>
                  <option value="ts">TS</option>
                </select>
              </label>
            </div>

            <div className="flex flex-wrap gap-5 pt-1 text-xs text-slate-600 dark:text-slate-300">
              <label className="flex cursor-pointer items-center gap-2">
                <input
                  type="checkbox"
                  checked={adv.smart_categorize}
                  onChange={(e) => setAdv({ ...adv, smart_categorize: e.target.checked })}
                  className="h-4 w-4 rounded text-indigo-600"
                />
                按文件类型自动分类（Videos/Images/Audio/Archives）
              </label>
              <label className="flex cursor-pointer items-center gap-2">
                <input
                  type="checkbox"
                  checked={adv.allow_skip_bad_segs}
                  onChange={(e) => setAdv({ ...adv, allow_skip_bad_segs: e.target.checked })}
                  className="h-4 w-4 rounded text-indigo-600"
                />
                允许跳过少量坏切片（提升 HLS 容错）
              </label>
            </div>

            <div className="flex justify-end">
              <button
                type="submit"
                disabled={saving}
                className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-500 disabled:opacity-50"
              >
                <Save className="h-4 w-4" />
                保存下载参数
              </button>
            </div>
          </form>

          {/* Site Cookies Manager */}
          <div className="space-y-4 rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
            <h2 className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-white">
              <Cookie className="h-4 w-4 text-amber-500" />
              站点 Cookies 管理（Netscape cookies.txt，供 yt-dlp 自动按域名匹配）
            </h2>

            <form onSubmit={handleAddCookie} className="space-y-3">
              <div className="grid gap-3 sm:grid-cols-2">
                <input
                  value={ckName}
                  onChange={(e) => setCkName(e.target.value)}
                  placeholder="名称（如 B站大会员）"
                  className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
                />
                <input
                  value={ckDomain}
                  onChange={(e) => setCkDomain(e.target.value)}
                  placeholder="匹配域名（如 bilibili.com / youtube.com / *）"
                  className="rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-sm dark:border-slate-700 dark:bg-slate-800"
                />
              </div>
              <textarea
                rows={3}
                value={ckContent}
                onChange={(e) => setCkContent(e.target.value)}
                placeholder="粘贴导出的 Netscape HTTP Cookie File 内容..."
                className="w-full rounded-xl border border-slate-200 bg-slate-50 p-3 font-mono text-xs dark:border-slate-700 dark:bg-slate-800"
              />
              <div className="flex justify-end">
                <button
                  type="submit"
                  disabled={!ckContent.trim()}
                  className="inline-flex items-center gap-1.5 rounded-xl bg-slate-900 px-3.5 py-2 text-xs font-medium text-white hover:bg-slate-800 disabled:opacity-40 dark:bg-indigo-600"
                >
                  <Plus className="h-3.5 w-3.5" />
                  保存 Cookie
                </button>
              </div>
            </form>

            {cookies.length > 0 && (
              <div className="divide-y divide-slate-100 rounded-xl border border-slate-200 dark:divide-slate-800 dark:border-slate-800">
                {cookies.map((c) => (
                  <div key={c.id} className="flex items-center justify-between gap-2 px-4 py-2.5 text-xs">
                    <div>
                      <span className="font-medium text-slate-800 dark:text-slate-200">{c.name}</span>
                      <span className="ml-2 font-mono text-slate-400">
                        {c.domain} · {c.line_count} 条
                      </span>
                    </div>
                    <button
                      type="button"
                      onClick={async () => {
                        await api.deleteCookie(c.id);
                        const res = await api.listCookies();
                        setCookies(res.cookies || []);
                      }}
                      className="rounded-lg p-1.5 text-rose-500 hover:bg-rose-50 dark:hover:bg-rose-950/40"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}

      {/* TAB 4: Notifications & API Keys */}
      {tab === 'notify' && (
        <div className="space-y-6">
          <form
            onSubmit={(e) => {
              e.preventDefault();
              handleSaveAdv(adv);
            }}
            className="space-y-4 rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h2 className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-white">
                <Bell className="h-4 w-4 text-indigo-500" />
                多渠道推送通知（支持离线下载、OpenList 转存与令牌失效告警）
              </h2>
              <button
                type="button"
                disabled={testingNotify}
                onClick={handleTestNotify}
                className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-200 dark:hover:bg-slate-800"
              >
                <Send className="h-3.5 w-3.5 text-indigo-500" />
                {testingNotify ? '发送中...' : '发送测试通知'}
              </button>
            </div>

            <div className="grid gap-3 sm:grid-cols-2">
              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">Bark 推送地址</span>
                <input
                  value={adv.bark_url}
                  onChange={(e) => setAdv({ ...adv, bark_url: e.target.value })}
                  placeholder="https://api.day.app/<your-key>"
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-xs dark:border-slate-700 dark:bg-slate-800"
                />
              </label>

              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">自定义 Webhook URL (JSON POST)</span>
                <input
                  value={adv.webhook_url}
                  onChange={(e) => setAdv({ ...adv, webhook_url: e.target.value })}
                  placeholder="https://example.com/webhook"
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-xs dark:border-slate-700 dark:bg-slate-800"
                />
              </label>

              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">
                  Telegram Bot Token {adv.telegram_has_token ? '（已加密保存，留空不变）' : ''}
                </span>
                <input
                  type="password"
                  value={adv.telegram_bot_token}
                  onChange={(e) => setAdv({ ...adv, telegram_bot_token: e.target.value })}
                  placeholder="123456:ABC-DEF..."
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-xs dark:border-slate-700 dark:bg-slate-800"
                />
              </label>

              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">Telegram Chat ID</span>
                <input
                  value={adv.telegram_chat_id}
                  onChange={(e) => setAdv({ ...adv, telegram_chat_id: e.target.value })}
                  placeholder="123456789"
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-xs dark:border-slate-700 dark:bg-slate-800"
                />
              </label>
            </div>

            <div className="flex flex-wrap gap-4 pt-1 text-xs text-slate-600 dark:text-slate-300">
              <label className="flex cursor-pointer items-center gap-2">
                <input
                  type="checkbox"
                  checked={adv.notify_on_complete}
                  onChange={(e) => setAdv({ ...adv, notify_on_complete: e.target.checked })}
                  className="h-4 w-4 rounded text-indigo-600"
                />
                离线下载完成时通知
              </label>
              <label className="flex cursor-pointer items-center gap-2">
                <input
                  type="checkbox"
                  checked={adv.notify_on_fail}
                  onChange={(e) => setAdv({ ...adv, notify_on_fail: e.target.checked })}
                  className="h-4 w-4 rounded text-indigo-600"
                />
                离线下载失败时通知
              </label>
              <label className="flex cursor-pointer items-center gap-2">
                <input
                  type="checkbox"
                  checked={adv.notify_on_cloud_complete}
                  onChange={(e) => setAdv({ ...adv, notify_on_cloud_complete: e.target.checked })}
                  className="h-4 w-4 rounded text-indigo-600"
                />
                OpenList 转存完成/跳过时通知
              </label>
              <label className="flex cursor-pointer items-center gap-2">
                <input
                  type="checkbox"
                  checked={adv.notify_on_cloud_fail}
                  onChange={(e) => setAdv({ ...adv, notify_on_cloud_fail: e.target.checked })}
                  className="h-4 w-4 rounded text-indigo-600"
                />
                OpenList 转存失败 / 令牌失效时告警
              </label>
            </div>

            <div className="flex justify-end">
              <button
                type="submit"
                disabled={saving}
                className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-500 disabled:opacity-50"
              >
                <Save className="h-4 w-4" />
                保存通知配置
              </button>
            </div>
          </form>

          {/* API Keys Manager */}
          <div className="space-y-4 rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
            <div>
              <h2 className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-white">
                <KeyRound className="h-4 w-4 text-indigo-500" />
                API Key 管理（用于快捷指令 / 浏览器插件 / 外部脚本）
              </h2>
              <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
                请求头携带 <code className="font-mono">X-API-Key: ddk_...</code> 或{' '}
                <code className="font-mono">Authorization: Bearer ddk_...</code> 即可免登录调用全部接口。
              </p>
            </div>

            <form onSubmit={handleCreateAPIKey} className="flex gap-2">
              <input
                value={newKeyName}
                onChange={(e) => setNewKeyName(e.target.value)}
                placeholder="输入备注名称（如 iOS 快捷指令）"
                className="flex-1 rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
              />
              <button
                type="submit"
                className="inline-flex shrink-0 items-center gap-1.5 rounded-xl bg-indigo-600 px-4 py-2 text-xs font-medium text-white hover:bg-indigo-500"
              >
                <Plus className="h-3.5 w-3.5" />
                生成 API Key
              </button>
            </form>

            {createdKey && (
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-emerald-300 bg-emerald-50 px-4 py-3 text-xs dark:border-emerald-800 dark:bg-emerald-950/40">
                <div className="min-w-0 flex-1">
                  <div className="font-semibold text-emerald-800 dark:text-emerald-200">
                    请立即复制保存（仅显示一次）：
                  </div>
                  <code className="mt-0.5 block break-all font-mono text-emerald-700 dark:text-emerald-300">
                    {createdKey}
                  </code>
                </div>
                <button
                  type="button"
                  onClick={async () => {
                    await copyText(createdKey);
                    setCopiedKey(true);
                    setTimeout(() => setCopiedKey(false), 2000);
                  }}
                  className="inline-flex items-center gap-1 rounded-lg bg-emerald-600 px-3 py-1.5 font-medium text-white hover:bg-emerald-500"
                >
                  {copiedKey ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                  {copiedKey ? '已复制' : '复制'}
                </button>
              </div>
            )}

            {apiKeys.length > 0 && (
              <div className="divide-y divide-slate-100 rounded-xl border border-slate-200 dark:divide-slate-800 dark:border-slate-800">
                {apiKeys.map((k) => (
                  <div key={k.id} className="flex items-center justify-between gap-2 px-4 py-2.5 text-xs">
                    <div>
                      <span className="font-medium text-slate-800 dark:text-slate-200">{k.name}</span>
                      <span className="ml-2 font-mono text-slate-400">{k.prefix}••••••••</span>
                    </div>
                    <button
                      type="button"
                      onClick={async () => {
                        await api.deleteAPIKey(k.id);
                        const res = await api.listAPIKeys();
                        setApiKeys(res.keys || []);
                      }}
                      className="rounded-lg p-1.5 text-rose-500 hover:bg-rose-50 dark:hover:bg-rose-950/40"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
};
