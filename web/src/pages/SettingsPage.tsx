import React, { useEffect, useState } from 'react';
import { HardDrive, Lock, Save, ShieldCheck } from 'lucide-react';
import { RuntimeSettings, SettingsResponse, api } from '../lib/api';

export const SettingsPage: React.FC<{ onServerNameChanged: (name: string) => void }> = ({
  onServerNameChanged,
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
      });
      setForm(res.runtime);
      onServerNameChanged(res.runtime.server_name);
      setNotice('运行参数已保存并实时生效');
    } finally {
      setSaving(false);
    }
  };

  const handleChangePw = async (e: React.FormEvent) => {
    e.preventDefault();
    setPwMsg('');
    setPwErr('');
    try {
      await api.changePassword(curPw, newPw);
      setCurPw('');
      setNewPw('');
      setPwMsg('管理员密码已更新');
    } catch (err) {
      setPwErr(err instanceof Error ? err.message : '修改密码失败');
    }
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
        className="space-y-4 rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900"
      >
        <h2 className="text-sm font-semibold text-slate-900 dark:text-white">运行参数（热生效）</h2>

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
