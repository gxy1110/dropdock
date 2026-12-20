import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  CheckCircle2,
  Clock,
  Pause,
  Play,
  RefreshCw,
  SlidersHorizontal,
  Trash2,
  Upload,
} from 'lucide-react';
import { TransferCard } from '../components/TransferCard';
import { UploadSessionStatus, api } from '../lib/api';
import { formatBytes, formatSpeed, formatTime } from '../lib/format';
import { ConflictPolicy } from '../lib/uploader';
import { useTransfers } from '../store/transfers';

export const TransfersPage: React.FC = () => {
  const {
    tasks,
    config,
    updateConfig,
    enqueueFiles,
    pauseTask,
    resumeTask,
    cancelTask,
    pauseAll,
    resumeAll,
    clearCompleted,
    activeCount,
    totalSpeedBps,
    lastCompletedAt,
  } = useTransfers();

  const [serverSessions, setServerSessions] = useState<UploadSessionStatus[]>([]);
  const [loadingSessions, setLoadingSessions] = useState(false);
  const [resumeTargetSession, setResumeTargetSession] = useState<UploadSessionStatus | null>(null);
  const resumePickerRef = useRef<HTMLInputElement>(null);

  const loadServerSessions = useCallback(async () => {
    setLoadingSessions(true);
    try {
      const res = await api.listUploads(50);
      setServerSessions(res.sessions);
    } finally {
      setLoadingSessions(false);
    }
  }, []);

  useEffect(() => {
    loadServerSessions();
  }, [loadServerSessions, lastCompletedAt]);

  const localUploadIds = new Set(tasks.map((t) => t.uploadId).filter(Boolean));
  const orphanActiveSessions = serverSessions.filter(
    (s) => s.status === 'active' && !localUploadIds.has(s.upload_id),
  );
  const recentCompleted = serverSessions.filter((s) => s.status === 'completed').slice(0, 15);

  const triggerResumePick = (session: UploadSessionStatus) => {
    setResumeTargetSession(session);
    resumePickerRef.current?.click();
  };

  return (
    <div className="space-y-6">
      <input
        ref={resumePickerRef}
        type="file"
        className="hidden"
        onChange={(e) => {
          const f = e.target.files?.[0];
          if (f && resumeTargetSession) {
            enqueueFiles([{ file: f, relativeDir: '' }], {
              mode: 'admin',
              rootId: resumeTargetSession.root_id,
              targetDir: resumeTargetSession.target_dir,
            });
          }
          setResumeTargetSession(null);
          e.target.value = '';
        }}
      />

      {/* Header & Controls */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-bold text-slate-900 dark:text-white">传输中心</h1>
          <p className="mt-0.5 text-xs text-slate-500 tabular-nums dark:text-slate-400">
            {activeCount > 0
              ? `当前活跃 ${activeCount} 项 · 实时总速率 ${formatSpeed(totalSpeedBps)}`
              : '断网自动重连，关闭浏览器后重选同文件 50ms 抽样指纹秒续传'}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={pauseAll}
            className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-200"
          >
            <Pause className="h-3.5 w-3.5" />
            全部暂停
          </button>
          <button
            type="button"
            onClick={resumeAll}
            className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-indigo-600 hover:bg-indigo-50 dark:border-slate-700 dark:bg-slate-900 dark:text-indigo-400"
          >
            <Play className="h-3.5 w-3.5" />
            全部继续
          </button>
          <button
            type="button"
            onClick={clearCompleted}
            className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
          >
            <Trash2 className="h-3.5 w-3.5" />
            清理已完成
          </button>
        </div>
      </div>

      {/* Transfer Strategy Bar */}
      <div className="grid gap-3 rounded-2xl border border-slate-200 bg-white p-4 sm:grid-cols-2 lg:grid-cols-4 dark:border-slate-800 dark:bg-slate-900">
        <label className="space-y-1">
          <span className="flex items-center gap-1.5 text-xs font-medium text-slate-500">
            <SlidersHorizontal className="h-3.5 w-3.5" />
            并发分片数 ({config.concurrency})
          </span>
          <input
            type="range"
            min={1}
            max={6}
            value={config.concurrency}
            onChange={(e) => updateConfig({ concurrency: Number(e.target.value) })}
            className="w-full accent-indigo-600"
          />
        </label>

        <label className="space-y-1">
          <span className="text-xs font-medium text-slate-500">分片大小（公网建议 4-8MB，内网 16-32MB）</span>
          <select
            value={config.chunkSizeMB}
            onChange={(e) => updateConfig({ chunkSizeMB: Number(e.target.value) })}
            className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5 text-sm dark:border-slate-700 dark:bg-slate-800"
          >
            <option value={4}>4 MB（弱网 / 高丢包）</option>
            <option value={8}>8 MB（公网推荐 / 兼容 CF）</option>
            <option value={16}>16 MB（局域网推荐）</option>
            <option value={32}>32 MB（高速 2.5G 内网）</option>
          </select>
        </label>

        <label className="space-y-1">
          <span className="text-xs font-medium text-slate-500">上传限速（保护家宽上行）</span>
          <select
            value={config.speedLimitMBps}
            onChange={(e) => updateConfig({ speedLimitMBps: Number(e.target.value) })}
            className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5 text-sm dark:border-slate-700 dark:bg-slate-800"
          >
            <option value={0}>不限速</option>
            <option value={2}>2 MB/s</option>
            <option value={5}>5 MB/s</option>
            <option value={10}>10 MB/s</option>
            <option value={20}>20 MB/s</option>
            <option value={50}>50 MB/s</option>
          </select>
        </label>

        <label className="space-y-1">
          <span className="text-xs font-medium text-slate-500">同名文件冲突策略</span>
          <select
            value={config.conflictPolicy}
            onChange={(e) => updateConfig({ conflictPolicy: e.target.value as ConflictPolicy })}
            className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5 text-sm dark:border-slate-700 dark:bg-slate-800"
          >
            <option value="rename">自动重命名（默认）</option>
            <option value="overwrite">覆盖目标文件</option>
            <option value="skip">跳过同名文件</option>
          </select>
        </label>
      </div>

      {/* Local Active Queue */}
      <section className="space-y-3">
        <h2 className="text-sm font-semibold text-slate-700 dark:text-slate-200">当前会话队列 ({tasks.length})</h2>
        {tasks.length === 0 ? (
          <div className="rounded-2xl border border-dashed border-slate-200 bg-white px-6 py-10 text-center text-sm text-slate-400 dark:border-slate-800 dark:bg-slate-900">
            暂无本地传输任务，可在“文件”页面选择或拖入大文件开始上传
          </div>
        ) : (
          <div className="space-y-2.5">
            {tasks.map((task) => (
              <TransferCard
                key={task.localId}
                task={task}
                onPause={pauseTask}
                onResume={resumeTask}
                onCancel={(id) => cancelTask(id, true)}
              />
            ))}
          </div>
        )}
      </section>

      {/* Server-side Resumable Breakpoints (from closed browser / other tabs) */}
      <section className="space-y-3">
        <div className="flex items-center justify-between">
          <h2 className="flex items-center gap-2 text-sm font-semibold text-slate-700 dark:text-slate-200">
            <Clock className="h-4 w-4 text-amber-500" />
            服务端保留的可续传断点 ({orphanActiveSessions.length})
          </h2>
          <button
            type="button"
            onClick={loadServerSessions}
            className="inline-flex items-center gap-1 text-xs text-slate-500 hover:text-indigo-600"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loadingSessions ? 'animate-spin' : ''}`} />
            刷新
          </button>
        </div>

        {orphanActiveSessions.length === 0 ? (
          <div className="rounded-2xl border border-slate-200 bg-white px-5 py-6 text-center text-xs text-slate-400 dark:border-slate-800 dark:bg-slate-900">
            当前没有挂起在服务端的未完成 `.part` 断点会话
          </div>
        ) : (
          <div className="space-y-2.5">
            {orphanActiveSessions.map((s) => {
              const pct = s.file_size > 0 ? Math.round((s.uploaded_bytes / s.file_size) * 1000) / 10 : 0;
              return (
                <div
                  key={s.upload_id}
                  className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-amber-200/80 bg-amber-50/40 p-4 dark:border-amber-900/60 dark:bg-amber-950/20"
                >
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-medium text-slate-900 dark:text-slate-100">{s.filename}</p>
                    <p className="mt-0.5 truncate font-mono text-xs text-slate-500 dark:text-slate-400">
                      /{s.root_id}/{s.target_dir} · 已落盘 {formatBytes(s.uploaded_bytes)} / {formatBytes(s.file_size)} ({pct}%) · 过期 {formatTime(s.expires_at)}
                    </p>
                  </div>
                  <div className="flex items-center gap-2">
                    <button
                      type="button"
                      onClick={() => triggerResumePick(s)}
                      className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-indigo-500"
                    >
                      <Upload className="h-3.5 w-3.5" />
                      选原文件秒续传
                    </button>
                    <button
                      type="button"
                      onClick={async () => {
                        await api.cancelUpload(s.upload_id);
                        loadServerSessions();
                      }}
                      className="rounded-xl border border-rose-200 px-3 py-1.5 text-xs font-medium text-rose-600 hover:bg-rose-50 dark:border-rose-900 dark:text-rose-400 dark:hover:bg-rose-950/40"
                    >
                      删除断点
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </section>

      {/* Recent Server History */}
      {recentCompleted.length > 0 && (
        <section className="space-y-3">
          <h2 className="flex items-center gap-2 text-sm font-semibold text-slate-700 dark:text-slate-200">
            <CheckCircle2 className="h-4 w-4 text-emerald-500" />
            最近完成记录
          </h2>
          <div className="divide-y divide-slate-100 overflow-hidden rounded-2xl border border-slate-200 bg-white dark:divide-slate-800 dark:border-slate-800 dark:bg-slate-900">
            {recentCompleted.map((s) => (
              <div key={s.upload_id} className="flex items-center justify-between gap-3 px-4 py-3 text-xs">
                <div className="min-w-0">
                  <p className="truncate font-medium text-slate-800 dark:text-slate-200">{s.filename}</p>
                  <p className="truncate font-mono text-slate-400">/{s.root_id}/{s.final_path || s.target_dir}</p>
                </div>
                <div className="shrink-0 text-right text-slate-500 tabular-nums">
                  <div>{formatBytes(s.file_size)}</div>
                  <div className="text-[11px] text-slate-400">{formatTime(s.updated_at)}</div>
                </div>
              </div>
            ))}
          </div>
        </section>
      )}
    </div>
  );
};
