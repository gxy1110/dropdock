import React, { useEffect, useState } from 'react';
import { Clock, HardDrive, Lock, LogOut, Save, ShieldCheck } from 'lucide-react';
import { RuntimeSettings, SettingsResponse, api, getActiveNodeId, setAdminToken } from '../lib/api';
import { desktopBridge, isTauriDesktop } from '../lib/desktop';
import { formatTime } from '../lib/format';

interface Props {
  sessionExpiresAt: number;
  onServerNameChanged: (name: string) => void;
  onLoggedOutAll: () => void;
  onSessionUpdated: (expiresAt: number) => void;
}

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
  const [data, setData] = useState<SettingsResponse | null>(null);
  const [form, setForm] = useState<RuntimeSettings | null>(null);
  const [saving, setSaving] = useState(false);
  const [notice, setNotice] = useState('');

  const [curPw, setCurPw] = useState('');
  const [newPw, setNewPw] = useState('');
  const [pwMsg, setPwMsg] = useState('');
  const [pwErr, setPwErr] = useState('');

  useEffect(() => {
    api.getSettings().then((res) => {
      setData(res);
      setForm(res.runtime);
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

  if (!data || !form) {
    return <div className="py-12 text-center text-sm text-slate-400">加载服务端配置...</div>;
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl font-bold text-slate-900 dark:text-white">服务端设置</h1>
        <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
          DropDock v{data.version} · 节点标识 <span className="font-mono">{form.server_id}</span>
        </p>
      </div>

      {/* Runtime Hot-Editable Settings */}
      <form
        onSubmit={handleSaveRuntime}
        className="space-y-5 rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900"
      >
        <h2 className="text-sm font-semibold text-slate-900 dark:text-white">运行与传输参数（热生效）</h2>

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
            <span className="text-xs font-medium text-slate-500">推荐公网分片大小 (MB，上限 {data.max_chunk_size_mb}MB)</span>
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

        {/* Session & Login TTL Policy */}
        <div className="space-y-3 rounded-xl border border-slate-200 p-4 dark:border-slate-800">
          <div className="flex items-center gap-2">
            <Clock className="h-4 w-4 text-indigo-500" />
            <h3 className="text-sm font-semibold text-slate-900 dark:text-white">登录有效期与重启安全策略</h3>
          </div>

          <div className="space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-xs font-medium text-slate-500">
                默认/最大登录有效期（小时，1–720，新登录生效）
              </span>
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
                      : 'bg-slate-100 text-slate-600 hover:bg-slate-200 dark:bg-slate-800 dark:text-slate-300 dark:hover:bg-slate-700'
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
              （默认开启：服务端重启后立即作废所有旧管理员会话，访问面板必须重新输入密码）
            </span>
          </label>

          <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-100 pt-3 text-xs text-slate-500 dark:border-slate-800">
            <span className="tabular-nums">
              当前浏览器会话过期时间：{sessionExpiresAt ? formatTime(sessionExpiresAt) : '--'}
            </span>
            <button
              type="button"
              onClick={handleLogoutAll}
              className="inline-flex items-center gap-1 rounded-lg border border-rose-200 px-2.5 py-1 font-medium text-rose-600 hover:bg-rose-50 dark:border-rose-900 dark:text-rose-400 dark:hover:bg-rose-950/40"
            >
              <LogOut className="h-3.5 w-3.5" />
              注销所有已登录设备
            </button>
          </div>
        </div>

        <div className="flex items-center justify-between pt-1">
          <span className="text-xs text-emerald-600 dark:text-emerald-400">{notice}</span>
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
        <p className="text-xs text-slate-500 dark:text-slate-400">
          为防止公网凭证泄露后被越权挂载宿主机敏感路径，存储根目录仅允许通过服务端 <code className="font-mono">config.yaml</code> 或环境变量 <code className="font-mono">DROPDOCK_ROOTS</code> 修改。
        </p>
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
            className="rounded-xl bg-slate-900 px-4 py-2 text-sm font-medium text-white hover:bg-slate-800 disabled:opacity-40 dark:bg-indigo-600 dark:hover:bg-indigo-500"
          >
            更新密码
          </button>
        </div>
      </form>
    </div>
  );
};
