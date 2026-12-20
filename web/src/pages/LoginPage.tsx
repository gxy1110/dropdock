import React, { useEffect, useMemo, useState } from 'react';
import { Clock, HardDriveUpload, Lock } from 'lucide-react';
import { api, setAdminToken } from '../lib/api';

interface Props {
  serverName: string;
  version: string;
  maxSessionHours: number;
  invalidateOnRestart: boolean;
  sessionNotice?: string;
  onOpenNodes?: () => void;
  onSuccess: (token: string, expiresAt: number) => void;
}

const PRESET_HOURS = [
  { value: 1, label: '1 小时（临时/公用设备）' },
  { value: 6, label: '6 小时' },
  { value: 12, label: '12 小时' },
  { value: 24, label: '24 小时（1 天）' },
  { value: 72, label: '3 天' },
  { value: 168, label: '7 天' },
  { value: 720, label: '30 天' },
];

export const LoginPage: React.FC<Props> = ({
  serverName,
  version,
  maxSessionHours,
  invalidateOnRestart,
  sessionNotice,
  onOpenNodes,
  onSuccess,
}) => {
  const [password, setPassword] = useState('');
  const [ttlHours, setTtlHours] = useState<number>(maxSessionHours || 24);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (maxSessionHours > 0) {
      setTtlHours(maxSessionHours);
    }
  }, [maxSessionHours]);

  const ttlOptions = useMemo(() => {
    const cap = maxSessionHours > 0 ? maxSessionHours : 24;
    const filtered = PRESET_HOURS.filter((p) => p.value <= cap);
    if (!filtered.some((p) => p.value === cap)) {
      filtered.push({ value: cap, label: `${cap} 小时（服务端上限）` });
    }
    return filtered;
  }, [maxSessionHours]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!password) return;
    setLoading(true);
    setError('');
    try {
      const res = await api.login(password, ttlHours);
      setAdminToken(res.token);
      onSuccess(res.token, res.expires_at);
    } catch (err) {
      setError(err instanceof Error ? err.message : '登录失败');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="flex min-h-screen items-center justify-center bg-gradient-to-br from-slate-100 via-indigo-50/40 to-slate-100 p-4 dark:from-slate-950 dark:via-indigo-950/20 dark:to-slate-950">
      <div className="w-full max-w-sm rounded-3xl border border-slate-200/80 bg-white p-8 shadow-xl dark:border-slate-800 dark:bg-slate-900">
        <div className="mb-6 flex flex-col items-center text-center">
          <div className="mb-3 flex h-14 w-14 items-center justify-center rounded-2xl bg-indigo-600 text-white shadow-lg shadow-indigo-600/25">
            <HardDriveUpload className="h-7 w-7" />
          </div>
          <h1 className="text-xl font-bold tracking-tight text-slate-900 dark:text-white">DropDock</h1>
          <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">
            {serverName} {version ? `· v${version}` : ''}
          </p>
        </div>

        {sessionNotice && (
          <div className="mb-4 rounded-xl border border-amber-200 bg-amber-50 px-3.5 py-2.5 text-xs text-amber-800 dark:border-amber-900/60 dark:bg-amber-950/40 dark:text-amber-300">
            {sessionNotice}
          </div>
        )}

        <form onSubmit={handleSubmit} className="space-y-4">
          <label className="block space-y-1.5">
            <span className="text-xs font-medium text-slate-600 dark:text-slate-300">管理员密码</span>
            <div className="relative">
              <Lock className="pointer-events-none absolute top-1/2 left-3.5 h-4 w-4 -translate-y-1/2 text-slate-400" />
              <input
                type="password"
                autoFocus
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="输入管理员密码"
                className="w-full rounded-xl border border-slate-200 bg-slate-50 py-2.5 pr-4 pl-10 text-sm outline-none transition focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-800 dark:focus:bg-slate-800"
              />
            </div>
          </label>

          <label className="block space-y-1.5">
            <span className="flex items-center gap-1.5 text-xs font-medium text-slate-600 dark:text-slate-300">
              <Clock className="h-3.5 w-3.5 text-slate-400" />
              本次登录有效期
            </span>
            <select
              value={ttlHours}
              onChange={(e) => setTtlHours(Number(e.target.value))}
              className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5 text-sm outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-800"
            >
              {ttlOptions.map((opt) => (
                <option key={opt.value} value={opt.value}>
                  {opt.label}
                </option>
              ))}
            </select>
          </label>

          {error && (
            <div className="rounded-xl bg-rose-50 px-3.5 py-2 text-xs text-rose-600 dark:bg-rose-950/50 dark:text-rose-400">
              {error}
            </div>
          )}

          <button
            type="submit"
            disabled={loading || !password}
            className="w-full rounded-xl bg-indigo-600 py-2.5 text-sm font-semibold text-white shadow-sm transition hover:bg-indigo-500 disabled:opacity-50"
          >
            {loading ? '正在登录...' : '进入 DropDock'}
          </button>
        </form>

        {onOpenNodes && (
          <button
            type="button"
            onClick={onOpenNodes}
            className="mt-3 w-full rounded-xl border border-slate-200 py-2 text-xs font-medium text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
          >
            切换或管理服务端节点（LAN/WAN）
          </button>
        )}

        <p className="mt-5 text-center text-[11px] text-slate-400 dark:text-slate-500">
          {invalidateOnRestart
            ? '服务端已开启“重启后强制重新登录”保护；登录后可在设置页调整有效期'
            : '登录后可在设置页修改默认登录有效期或注销全部设备'}
        </p>
      </div>
    </div>
  );
};
