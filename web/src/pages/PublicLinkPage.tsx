import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  Archive,
  ChevronRight,
  Download,
  EyeOff,
  File as FileIcon,
  Folder,
  FolderUp,
  HardDriveUpload,
  Lock,
  Upload,
} from 'lucide-react';
import { TransferCard } from '../components/TransferCard';
import { FileEntry, PublicLinkInfo, api } from '../lib/api';
import { extractDroppedFiles, extractInputFiles } from '../lib/dnd';
import { formatBytes, formatTime } from '../lib/format';
import { useTransfers } from '../store/transfers';

interface Props {
  code: string;
}

export const PublicLinkPage: React.FC<Props> = ({ code }) => {
  const { tasks, enqueueFiles, pauseTask, resumeTask, cancelTask, lastCompletedAt } = useTransfers();

  const [info, setInfo] = useState<PublicLinkInfo | null>(null);
  const [token, setToken] = useState(() => sessionStorage.getItem(`dropdock_link_${code}`) || '');
  const [password, setPassword] = useState('');
  const [err, setErr] = useState('');
  const [loading, setLoading] = useState(true);
  const [verifying, setVerifying] = useState(false);

  const [subPath, setSubPath] = useState('');
  const [entries, setEntries] = useState<FileEntry[]>([]);
  const fileRef = useRef<HTMLInputElement>(null);
  const folderRef = useRef<HTMLInputElement>(null);

  const loadInfo = useCallback(async () => {
    setLoading(true);
    setErr('');
    try {
      const meta = await api.publicLinkInfo(code);
      setInfo(meta);
      if (!meta.has_password && !sessionStorage.getItem(`dropdock_link_${code}`)) {
        const verified = await api.publicLinkVerify(code, '');
        sessionStorage.setItem(`dropdock_link_${code}`, verified.token);
        setToken(verified.token);
      }
    } catch (e) {
      setErr(e instanceof Error ? e.message : '链接无效或已过期');
    } finally {
      setLoading(false);
    }
  }, [code]);

  useEffect(() => {
    loadInfo();
  }, [loadInfo]);

  const loadFiles = useCallback(async () => {
    if (!info || !token) return;
    try {
      if (info.type === 'share') {
        const res = await api.publicShareFiles(code, token, subPath);
        setEntries(res.entries);
      } else if (info.type === 'collect' && info.allow_list) {
        const res = await api.publicCollectFiles(code, token);
        setEntries(res.entries);
      }
    } catch {
      // ignore listing errors if unauthorized/expired
    }
  }, [info, token, code, subPath]);

  useEffect(() => {
    loadFiles();
  }, [loadFiles, lastCompletedAt]);

  const handleVerify = async (e: React.FormEvent) => {
    e.preventDefault();
    setVerifying(true);
    setErr('');
    try {
      const res = await api.publicLinkVerify(code, password);
      sessionStorage.setItem(`dropdock_link_${code}`, res.token);
      setToken(res.token);
    } catch (e) {
      setErr(e instanceof Error ? e.message : '提取码错误');
    } finally {
      setVerifying(false);
    }
  };

  const handleEnqueue = (dropped: ReturnType<typeof extractInputFiles>) => {
    if (!dropped.length || !token) return;
    enqueueFiles(dropped, {
      mode: 'collect',
      targetDir: '',
      collectCode: code,
      collectToken: token,
    });
  };

  const guestTasks = tasks.filter((t) => t.target.mode === 'collect' && t.target.collectCode === code);

  if (loading) {
    return (
      <div className="flex min-h-screen items-center justify-center text-sm text-slate-400">正在验证临时链接...</div>
    );
  }

  if (!info) {
    return (
      <div className="flex min-h-screen items-center justify-center p-4">
        <div className="max-w-sm rounded-3xl border border-slate-200 bg-white p-8 text-center shadow-lg dark:border-slate-800 dark:bg-slate-900">
          <p className="text-base font-semibold text-rose-600">{err || '链接不存在或已失效'}</p>
        </div>
      </div>
    );
  }

  if (!token) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-slate-100 p-4 dark:bg-slate-950">
        <div className="w-full max-w-sm rounded-3xl border border-slate-200 bg-white p-7 shadow-xl dark:border-slate-800 dark:bg-slate-900">
          <div className="mb-5 text-center">
            <div className="mx-auto mb-3 flex h-12 w-12 items-center justify-center rounded-2xl bg-indigo-600 text-white">
              <Lock className="h-6 w-6" />
            </div>
            <h1 className="text-lg font-bold">{info.name}</h1>
            <p className="mt-1 text-xs text-slate-500">
              {info.server_name} · {info.type === 'collect' ? '文件收集链接' : '文件分享链接'}
            </p>
          </div>
          <form onSubmit={handleVerify} className="space-y-3">
            <input
              type="password"
              autoFocus
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="请输入提取码"
              className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5 text-sm outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-800"
            />
            {err && <p className="text-xs text-rose-600">{err}</p>}
            <button
              type="submit"
              disabled={verifying || !password}
              className="w-full rounded-xl bg-indigo-600 py-2.5 text-sm font-semibold text-white hover:bg-indigo-500 disabled:opacity-50"
            >
              {verifying ? '验证中...' : '确认访问'}
            </button>
          </form>
        </div>
      </div>
    );
  }

  return (
    <div className="min-h-screen bg-slate-50 px-4 py-8 dark:bg-slate-950">
      <div className="mx-auto max-w-3xl space-y-6">
        <header className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
          <div className="flex items-center gap-3">
            <div className="flex h-11 w-11 items-center justify-center rounded-2xl bg-indigo-600 text-white">
              <HardDriveUpload className="h-5 w-5" />
            </div>
            <div>
              <h1 className="text-lg font-bold text-slate-900 dark:text-white">{info.name}</h1>
              <p className="text-xs text-slate-500 dark:text-slate-400">
                {info.server_name} · {info.type === 'collect' ? '大文件断点续传收集箱' : '文件分享下载'}
                {info.expires_at > 0 ? ` · 有效期至 ${formatTime(info.expires_at)}` : ''}
              </p>
            </div>
          </div>

          {info.type === 'share' && info.is_dir && (
            <button
              type="button"
              onClick={() => api.publicShareDownloadZip(code, token, subPath ? [subPath] : [])}
              className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-3.5 py-2 text-xs font-medium text-white hover:bg-indigo-500"
            >
              <Archive className="h-4 w-4" />
              打包 ZIP 下载
            </button>
          )}
        </header>

        {info.type === 'collect' ? (
          <>
            <input
              ref={fileRef}
              type="file"
              multiple
              className="hidden"
              onChange={(e) => {
                handleEnqueue(extractInputFiles(e.target.files));
                e.target.value = '';
              }}
            />
            <input
              ref={folderRef}
              type="file"
              multiple
              webkitdirectory=""
              className="hidden"
              onChange={(e) => {
                handleEnqueue(extractInputFiles(e.target.files));
                e.target.value = '';
              }}
            />

            <div
              onDragOver={(e) => e.preventDefault()}
              onDrop={async (e) => {
                e.preventDefault();
                const dropped = await extractDroppedFiles(e.dataTransfer);
                handleEnqueue(dropped);
              }}
              className="rounded-3xl border-2 border-dashed border-indigo-300 bg-white p-8 text-center transition hover:border-indigo-500 dark:border-indigo-900 dark:bg-slate-900"
            >
              <Upload className="mx-auto mb-3 h-10 w-10 text-indigo-600" />
              <p className="text-base font-semibold text-slate-900 dark:text-white">
                拖拽文件或整个文件夹到此处，支持断网自动续传
              </p>
              <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">
                如果不慎关闭页面，重新选择同一个文件可秒速匹配断点继续上传
                {info.max_file_size > 0 ? ` · 单文件上限 ${formatBytes(info.max_file_size)}` : ''}
                {info.max_total_size > 0
                  ? ` · 剩余额度 ${formatBytes(Math.max(0, info.max_total_size - info.used_total_size))}`
                  : ''}
              </p>

              <div className="mt-5 flex flex-wrap justify-center gap-3">
                <button
                  type="button"
                  onClick={() => fileRef.current?.click()}
                  className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-5 py-2.5 text-sm font-medium text-white hover:bg-indigo-500"
                >
                  <Upload className="h-4 w-4" />
                  选择文件上传
                </button>
                <button
                  type="button"
                  onClick={() => folderRef.current?.click()}
                  className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-5 py-2.5 text-sm font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-200"
                >
                  <FolderUp className="h-4 w-4" />
                  选择文件夹
                </button>
              </div>

              {!info.allow_list && (
                <p className="mt-4 inline-flex items-center gap-1 text-[11px] text-slate-400">
                  <EyeOff className="h-3.5 w-3.5" />
                  当前为盲盒收集模式，访客不可查看目录内他人已上传的文件
                </p>
              )}
            </div>

            {guestTasks.length > 0 && (
              <div className="space-y-2.5">
                {guestTasks.map((t) => (
                  <TransferCard
                    key={t.localId}
                    task={t}
                    onPause={pauseTask}
                    onResume={resumeTask}
                    onCancel={(id) => cancelTask(id, true)}
                  />
                ))}
              </div>
            )}

            {info.allow_list && entries.length > 0 && (
              <div className="divide-y divide-slate-100 overflow-hidden rounded-2xl border border-slate-200 bg-white dark:divide-slate-800 dark:border-slate-800 dark:bg-slate-900">
                <div className="bg-slate-50 px-4 py-2.5 text-xs font-medium text-slate-500 dark:bg-slate-800/50">
                  目录已有文件 ({entries.length})
                </div>
                {entries.map((e) => (
                  <div key={e.path} className="flex items-center justify-between px-4 py-3 text-sm">
                    <span className="truncate">{e.name}</span>
                    <span className="text-xs text-slate-400 tabular-nums">{e.is_dir ? '文件夹' : formatBytes(e.size)}</span>
                  </div>
                ))}
              </div>
            )}
          </>
        ) : (
          <div className="space-y-3">
            {info.is_dir && subPath && (
              <div className="flex flex-wrap items-center gap-1 text-xs">
                <button
                  type="button"
                  onClick={() => setSubPath('')}
                  className="rounded-lg px-2 py-1 text-indigo-600 hover:bg-indigo-50"
                >
                  {info.name}
                </button>
                {subPath.split('/').map((seg, i, arr) => (
                  <React.Fragment key={i}>
                    <ChevronRight className="h-3.5 w-3.5 text-slate-400" />
                    <button
                      type="button"
                      onClick={() => setSubPath(arr.slice(0, i + 1).join('/'))}
                      className="rounded-lg px-2 py-1 text-slate-700 hover:bg-slate-200/70 dark:text-slate-200"
                    >
                      {seg}
                    </button>
                  </React.Fragment>
                ))}
              </div>
            )}

            <div className="divide-y divide-slate-100 overflow-hidden rounded-2xl border border-slate-200 bg-white dark:divide-slate-800 dark:border-slate-800 dark:bg-slate-900">
              {entries.length === 0 ? (
                <div className="px-6 py-12 text-center text-sm text-slate-400">暂无可下载文件</div>
              ) : (
                entries.map((entry) => (
                  <div key={entry.name + entry.path} className="flex items-center justify-between gap-3 px-4 py-3.5">
                    {entry.is_dir ? (
                      <button
                        type="button"
                        onClick={() => setSubPath(entry.path)}
                        className="flex min-w-0 items-center gap-2.5 text-left text-sm font-medium text-slate-900 hover:text-indigo-600 dark:text-slate-100"
                      >
                        <Folder className="h-4 w-4 shrink-0 text-amber-500" />
                        <span className="truncate">{entry.name}</span>
                      </button>
                    ) : (
                      <div className="flex min-w-0 items-center gap-2.5 text-sm">
                        <FileIcon className="h-4 w-4 shrink-0 text-slate-400" />
                        <span className="truncate">{entry.name}</span>
                      </div>
                    )}

                    <div className="flex shrink-0 items-center gap-3">
                      <span className="text-xs text-slate-400 tabular-nums">
                        {entry.is_dir ? '' : formatBytes(entry.size)}
                      </span>
                      {entry.is_dir ? (
                        <button
                          type="button"
                          onClick={() => api.publicShareDownloadZip(code, token, [entry.path])}
                          className="inline-flex items-center gap-1 rounded-xl border border-slate-200 px-3 py-1.5 text-xs font-medium hover:bg-slate-50 dark:border-slate-700 dark:hover:bg-slate-800"
                        >
                          <Archive className="h-3.5 w-3.5" />
                          打包下载
                        </button>
                      ) : (
                        <a
                          href={api.publicShareDownloadUrl(code, token, entry.path)}
                          download={entry.name}
                          className="inline-flex items-center gap-1 rounded-xl bg-indigo-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-indigo-500"
                        >
                          <Download className="h-3.5 w-3.5" />
                          下载
                        </a>
                      )}
                    </div>
                  </div>
                ))
              )}
            </div>
          </div>
        )}
      </div>
    </div>
  );
};
