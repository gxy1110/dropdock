import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  CheckCircle2,
  Clock,
  CloudUpload,
  FastForward,
  Pause,
  Play,
  RefreshCw,
  RotateCcw,
  Send,
  SlidersHorizontal,
  Trash2,
  Upload,
  X,
} from 'lucide-react';
import { TransferCard } from '../components/TransferCard';
import { OpenListJob, TGJob, UploadSessionStatus, api } from '../lib/api';
import { formatBytes, formatSpeed, formatTime } from '../lib/format';
import { ConflictPolicy } from '../lib/uploader';
import { useServerEvents } from '../lib/ws';
import { useTransfers } from '../store/transfers';

interface Props {
  initialSubTab?: 'uploads' | 'cloud' | 'tg';
}

export const TransfersPage: React.FC<Props> = ({ initialSubTab = 'uploads' }) => {
  const [subTab, setSubTab] = useState<'uploads' | 'cloud' | 'tg'>(initialSubTab);

  useEffect(() => {
    setSubTab(initialSubTab);
  }, [initialSubTab]);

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
  const [clearingCompleted, setClearingCompleted] = useState(false);
  const [resumeTargetSession, setResumeTargetSession] = useState<UploadSessionStatus | null>(null);
  const resumePickerRef = useRef<HTMLInputElement>(null);

  const [cloudJobs, setCloudJobs] = useState<OpenListJob[]>([]);
  const [loadingCloud, setLoadingCloud] = useState(false);

  const [tgJobs, setTgJobs] = useState<TGJob[]>([]);
  const [loadingTg, setLoadingTg] = useState(false);

  const loadServerSessions = useCallback(async () => {
    setLoadingSessions(true);
    try {
      const res = await api.listUploads(50);
      setServerSessions(res.sessions);
    } finally {
      setLoadingSessions(false);
    }
  }, []);

  const loadCloudJobs = useCallback(async () => {
    setLoadingCloud(true);
    try {
      const res = await api.listOpenListJobs('all', 200);
      setCloudJobs(res.jobs || []);
    } finally {
      setLoadingCloud(false);
    }
  }, []);

  const loadTgJobs = useCallback(async () => {
    setLoadingTg(true);
    try {
      const res = await api.listTGJobs('all', 200);
      setTgJobs(res.jobs || []);
    } finally {
      setLoadingTg(false);
    }
  }, []);

  useEffect(() => {
    loadServerSessions();
    loadCloudJobs();
    loadTgJobs();
  }, [loadServerSessions, loadCloudJobs, loadTgJobs, lastCompletedAt]);

  useServerEvents((evt) => {
    if (evt.type === 'cloud.created' || evt.type === 'cloud.update') {
      const updated = evt.payload as OpenListJob;
      setCloudJobs((prev) => {
        const idx = prev.findIndex((j) => j.id === updated.id);
        if (idx === -1) return [updated, ...prev];
        const next = [...prev];
        next[idx] = updated;
        return next;
      });
    } else if (evt.type === 'cloud.deleted') {
      const id = (evt.payload as { id?: string })?.id;
      if (id) setCloudJobs((prev) => prev.filter((j) => j.id !== id));
    } else if (
      evt.type === 'tg.job.created' ||
      evt.type === 'tg.job.updated' ||
      evt.type === 'tg.job.completed' ||
      evt.type === 'tg.job.failed'
    ) {
      const updated = evt.payload as TGJob;
      setTgJobs((prev) => {
        const idx = prev.findIndex((j) => j.id === updated.id);
        if (idx === -1) return [updated, ...prev];
        const next = [...prev];
        next[idx] = updated;
        return next;
      });
    } else if (evt.type === 'tg.job.deleted') {
      const id = (evt.payload as { id?: string })?.id;
      if (id) setTgJobs((prev) => prev.filter((j) => j.id !== id));
    }
  });

  const activeCloudCount = cloudJobs.filter((j) =>
    ['queued', 'checking', 'uploading', 'polling'].includes(j.status),
  ).length;
  const activeTgCount = tgJobs.filter((j) =>
    ['queued', 'probing', 'transcoding', 'splitting', 'uploading'].includes(j.status),
  ).length;

  const localUploadIds = new Set(tasks.map((t) => t.uploadId).filter(Boolean));
  const orphanActiveSessions = serverSessions.filter(
    (s) => s.status === 'active' && !localUploadIds.has(s.upload_id),
  );
  const recentCompleted = serverSessions.filter((s) => s.status === 'completed').slice(0, 15);

  const triggerResumePick = (session: UploadSessionStatus) => {
    setResumeTargetSession(session);
    resumePickerRef.current?.click();
  };

  const handleClearCompletedUploads = useCallback(async () => {
    clearCompleted();
    setClearingCompleted(true);
    try {
      await api.clearCompletedUploads();
      setServerSessions((prev) => prev.filter((s) => s.status === 'active'));
      await loadServerSessions();
    } finally {
      setClearingCompleted(false);
    }
  }, [clearCompleted, loadServerSessions]);

  const handleDeleteCompletedSession = useCallback(
    async (uploadId: string) => {
      await api.cancelUpload(uploadId);
      setServerSessions((prev) => prev.filter((s) => s.upload_id !== uploadId));
      await loadServerSessions();
    },
    [loadServerSessions],
  );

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

      {/* Top Header + Triple Tab Switcher */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-bold text-slate-900 dark:text-white">传输、云盘与 TG 推送</h1>
          <p className="mt-0.5 text-xs text-slate-500 tabular-nums dark:text-slate-400">
            {subTab === 'uploads'
              ? activeCount > 0
                ? `当前活跃上传 ${activeCount} 项 · 实时总速率 ${formatSpeed(totalSpeedBps)}`
                : '断网自动重连，关闭浏览器后重选同文件 50ms 抽样指纹秒续传'
              : subTab === 'cloud'
                ? `OpenList 云盘队列共 ${cloudJobs.length} 项 · 进行中 ${activeCloudCount} 项（自动源缓存刷新 + 同文件跳过 + 异步任务真实轮询）`
                : `Telegram 推送队列共 ${tgJobs.length} 项 · 进行中 ${activeTgCount} 项（3 级智能转码 + 真实时长/封面图 + VBR 安全分段 + 429 自动重试）`}
          </p>
        </div>

        <div className="inline-flex flex-wrap rounded-xl bg-slate-200/70 p-1 text-xs font-medium dark:bg-slate-800">
          <button
            type="button"
            onClick={() => setSubTab('uploads')}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 transition ${
              subTab === 'uploads'
                ? 'bg-white text-indigo-600 shadow-xs dark:bg-slate-900 dark:text-indigo-400'
                : 'text-slate-600 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white'
            }`}
          >
            <Upload className="h-3.5 w-3.5" />
            断点上传
            {activeCount > 0 && (
              <span className="rounded-full bg-indigo-600 px-1.5 text-[10px] font-bold text-white">{activeCount}</span>
            )}
          </button>
          <button
            type="button"
            onClick={() => setSubTab('cloud')}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 transition ${
              subTab === 'cloud'
                ? 'bg-white text-indigo-600 shadow-xs dark:bg-slate-900 dark:text-indigo-400'
                : 'text-slate-600 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white'
            }`}
          >
            <CloudUpload className="h-3.5 w-3.5" />
            OpenList 云盘
            {activeCloudCount > 0 && (
              <span className="rounded-full bg-indigo-600 px-1.5 text-[10px] font-bold text-white">
                {activeCloudCount}
              </span>
            )}
          </button>
          <button
            type="button"
            onClick={() => setSubTab('tg')}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 transition ${
              subTab === 'tg'
                ? 'bg-white text-sky-600 shadow-xs dark:bg-slate-900 dark:text-sky-400'
                : 'text-slate-600 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white'
            }`}
          >
            <Send className="h-3.5 w-3.5" />
            Telegram 推送
            {activeTgCount > 0 && (
              <span className="rounded-full bg-sky-600 px-1.5 text-[10px] font-bold text-white">{activeTgCount}</span>
            )}
          </button>
        </div>
      </div>

      {subTab === 'uploads' ? (
        <>
          <div className="flex flex-wrap items-center justify-end gap-2">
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
              disabled={clearingCompleted}
              onClick={handleClearCompletedUploads}
              title="清理本地已完成任务和服务端最近完成记录（不会删除已上传文件）"
              className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-600 hover:bg-slate-50 disabled:opacity-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
            >
              <Trash2 className="h-3.5 w-3.5" />
              清理已完成
            </button>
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
              <span className="text-xs font-medium text-slate-500">分片大小（公网 4-8MB，内网 16-32MB）</span>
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

          {recentCompleted.length > 0 && (
            <section className="space-y-3">
              <div className="flex items-center justify-between gap-2">
                <h2 className="flex items-center gap-2 text-sm font-semibold text-slate-700 dark:text-slate-200">
                  <CheckCircle2 className="h-4 w-4 text-emerald-500" />
                  最近完成记录 ({recentCompleted.length})
                </h2>
                <button
                  type="button"
                  disabled={clearingCompleted}
                  onClick={handleClearCompletedUploads}
                  title="仅清除上传历史记录，不会删除已上传的文件"
                  className="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-xs font-medium text-slate-500 transition hover:bg-rose-50 hover:text-rose-600 disabled:opacity-50 dark:text-slate-400 dark:hover:bg-rose-950/40 dark:hover:text-rose-400"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                  清空记录
                </button>
              </div>
              <div className="divide-y divide-slate-100 overflow-hidden rounded-2xl border border-slate-200 bg-white dark:divide-slate-800 dark:border-slate-800 dark:bg-slate-900">
                {recentCompleted.map((s) => (
                  <div key={s.upload_id} className="flex items-center justify-between gap-3 px-4 py-3 text-xs">
                    <div className="min-w-0 flex-1">
                      <p className="truncate font-medium text-slate-800 dark:text-slate-200">{s.filename}</p>
                      <p className="truncate font-mono text-slate-400">/{s.root_id}/{s.final_path || s.target_dir}</p>
                    </div>
                    <div className="flex shrink-0 items-center gap-3">
                      <div className="text-right text-slate-500 tabular-nums">
                        <div>{formatBytes(s.file_size)}</div>
                        <div className="text-[11px] text-slate-400">{formatTime(s.updated_at)}</div>
                      </div>
                      <button
                        type="button"
                        onClick={() => handleDeleteCompletedSession(s.upload_id)}
                        title="清除此记录（不影响已上传文件）"
                        aria-label={`清除 ${s.filename} 的完成记录`}
                        className="rounded-lg p-1.5 text-slate-400 transition hover:bg-rose-50 hover:text-rose-600 dark:hover:bg-rose-950/40 dark:hover:text-rose-400"
                      >
                        <X className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </section>
          )}
        </>
      ) : subTab === 'cloud' ? (
        /* OpenList Cloud Transfer Queue Tab */
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-xs text-slate-500">
              所有上传/离线下载自动触发以及手动转存至 OpenList 的任务均在此统一调度
            </span>
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={loadCloudJobs}
                className="inline-flex items-center gap-1 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
              >
                <RefreshCw className={`h-3.5 w-3.5 ${loadingCloud ? 'animate-spin' : ''}`} />
                刷新
              </button>
              <button
                type="button"
                onClick={async () => {
                  await api.clearOpenListJobs();
                  loadCloudJobs();
                }}
                className="inline-flex items-center gap-1 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
              >
                <Trash2 className="h-3.5 w-3.5" />
                清理已完成/跳过
              </button>
            </div>
          </div>

          {cloudJobs.length === 0 ? (
            <div className="rounded-2xl border border-dashed border-slate-200 bg-white px-6 py-14 text-center text-sm text-slate-400 dark:border-slate-800 dark:bg-slate-900">
              暂无 OpenList 云盘转存记录。可在「文件」页面选择文件一键转存，或在「设置 → OpenList 云盘」开启自动转存规则。
            </div>
          ) : (
            <div className="space-y-3">
              {cloudJobs.map((job) => {
                const pct = Math.min(100, Math.max(0, Math.round(job.progress * 10) / 10));
                const running = ['queued', 'checking', 'uploading', 'polling'].includes(job.status);
                return (
                  <div
                    key={job.id}
                    className="space-y-2 rounded-2xl border border-slate-200 bg-white p-4 dark:border-slate-800 dark:bg-slate-900"
                  >
                    <div className="flex flex-wrap items-start justify-between gap-3">
                      <div className="min-w-0 flex-1 space-y-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="truncate text-sm font-semibold text-slate-900 dark:text-white">
                            {job.remote_name}
                          </span>
                          <CloudJobBadge status={job.status} />
                          <span className="rounded-md bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] font-semibold uppercase text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                            {job.transfer_mode === 'copy'
                              ? 'COPY 复制上传'
                              : job.transfer_mode === 'put'
                                ? 'PUT 流式上传'
                                : 'AUTO'}
                          </span>
                          <span className="rounded-md bg-indigo-50 px-1.5 py-0.5 text-[10px] font-medium text-indigo-700 dark:bg-indigo-950/60 dark:text-indigo-300">
                            {job.source_type === 'upload'
                              ? '上传自动触发'
                              : job.source_type === 'download'
                                ? '下载自动触发'
                                : '手动转存'}
                          </span>
                        </div>
                        <p className="truncate font-mono text-xs text-slate-500 dark:text-slate-400">
                          本地 [{job.root_id}]/{job.local_rel_path} → {job.profile_name || job.profile_id}:{' '}
                          {job.remote_dir.replace(/\/+$/, '')}/{job.remote_name} · {formatBytes(job.file_size)}
                          {job.speed > 0 ? ` · ${formatSpeed(job.speed)}` : ''}
                        </p>
                        {job.skip_reason && (
                          <p className="flex items-center gap-1 text-xs text-teal-600 dark:text-teal-400">
                            <FastForward className="h-3.5 w-3.5 shrink-0" />
                            {job.skip_reason}
                          </p>
                        )}
                        {!job.skip_reason && job.status_message && job.status !== 'failed' && (
                          <p className="text-xs text-slate-500 dark:text-slate-400">{job.status_message}</p>
                        )}
                        {job.error_message && (
                          <p className="text-xs text-rose-600 dark:text-rose-400">{job.error_message}</p>
                        )}
                      </div>

                      <div className="flex shrink-0 items-center gap-1.5">
                        {running && (
                          <button
                            type="button"
                            onClick={() => api.cancelOpenListJob(job.id)}
                            title="取消"
                            className="rounded-xl border border-slate-200 p-2 text-slate-500 hover:bg-slate-50 dark:border-slate-700 dark:hover:bg-slate-800"
                          >
                            <X className="h-4 w-4" />
                          </button>
                        )}
                        {(job.status === 'failed' || job.status === 'canceled') && (
                          <button
                            type="button"
                            onClick={() => api.retryOpenListJob(job.id)}
                            title="重试转存"
                            className="rounded-xl border border-amber-200 bg-amber-50 p-2 text-amber-700 hover:bg-amber-100 dark:border-amber-900 dark:bg-amber-950/50 dark:text-amber-300"
                          >
                            <RotateCcw className="h-4 w-4" />
                          </button>
                        )}
                        <button
                          type="button"
                          onClick={() => api.deleteOpenListJob(job.id)}
                          title="删除记录"
                          className="rounded-xl border border-slate-200 p-2 text-slate-500 hover:border-rose-200 hover:bg-rose-50 hover:text-rose-600 dark:border-slate-700 dark:hover:border-rose-900 dark:hover:bg-rose-950/40"
                        >
                          <Trash2 className="h-4 w-4" />
                        </button>
                      </div>
                    </div>

                    <div className="flex items-center gap-2.5">
                      <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-slate-100 dark:bg-slate-800">
                        <div
                          className={`h-full rounded-full transition-all ${
                            job.status === 'completed'
                              ? 'bg-emerald-500'
                              : job.status === 'skipped'
                                ? 'bg-teal-500'
                                : job.status === 'failed'
                                  ? 'bg-rose-500'
                                  : 'bg-indigo-600'
                          }`}
                          style={{ width: `${pct}%` }}
                        />
                      </div>
                      <span className="w-11 text-right font-mono text-[11px] text-slate-500 tabular-nums">{pct}%</span>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      ) : (
        /* Telegram Push Queue Tab */
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="text-xs text-slate-500">
              手动及上传/下载自动触发的 Telegram 群组/频道/Topic 推送任务均在此统一调度
            </span>
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={loadTgJobs}
                className="inline-flex items-center gap-1 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
              >
                <RefreshCw className={`h-3.5 w-3.5 ${loadingTg ? 'animate-spin' : ''}`} />
                刷新
              </button>
              <button
                type="button"
                onClick={async () => {
                  await api.clearTGJobs();
                  loadTgJobs();
                }}
                className="inline-flex items-center gap-1 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
              >
                <Trash2 className="h-3.5 w-3.5" />
                清理已完成/跳过
              </button>
            </div>
          </div>

          {tgJobs.length === 0 ? (
            <div className="rounded-2xl border border-dashed border-slate-200 bg-white px-6 py-14 text-center text-sm text-slate-400 dark:border-slate-800 dark:bg-slate-900">
              暂无 Telegram 推送任务。可在「文件」或「离线下载」页面点击推送到 TG，或在「设置 → Telegram 推送」配置自动推送。
            </div>
          ) : (
            <div className="space-y-3">
              {tgJobs.map((job) => {
                const pct = Math.min(100, Math.max(0, Math.round(job.progress * 10) / 10));
                const running = ['queued', 'probing', 'transcoding', 'splitting', 'uploading'].includes(job.status);
                return (
                  <div
                    key={job.id}
                    className="space-y-2 rounded-2xl border border-slate-200 bg-white p-4 dark:border-slate-800 dark:bg-slate-900"
                  >
                    <div className="flex flex-wrap items-start justify-between gap-3">
                      <div className="min-w-0 flex-1 space-y-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="truncate text-sm font-semibold text-slate-900 dark:text-white">
                            {job.source_name}
                          </span>
                          <TgJobBadge status={job.status} />
                          {job.total_parts > 1 && (
                            <span className="rounded-md bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] font-semibold text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                              分段 {job.sent_parts}/{job.total_parts}
                            </span>
                          )}
                          <span className="rounded-md bg-sky-50 px-1.5 py-0.5 text-[10px] font-medium text-sky-700 dark:bg-sky-950/60 dark:text-sky-300">
                            {job.source_type === 'auto_upload'
                              ? '上传自动推'
                              : job.source_type === 'auto_download'
                                ? '下载自动推'
                                : '手动推送'}
                          </span>
                        </div>
                        <p className="truncate font-mono text-xs text-slate-500 dark:text-slate-400">
                          [{job.root_id}]/{job.local_rel_path} → {job.profile_name || job.profile_id} ({job.chat_id}
                          {job.message_thread_id ? ` #${job.message_thread_id}` : ''}) · {formatBytes(job.file_size)}
                          {job.speed_bps > 0 ? ` · ${formatSpeed(job.speed_bps)}` : ''}
                        </p>
                        {job.skip_reason && (
                          <p className="flex items-center gap-1 text-xs text-teal-600 dark:text-teal-400">
                            <FastForward className="h-3.5 w-3.5 shrink-0" />
                            {job.skip_reason}
                          </p>
                        )}
                        {!job.skip_reason && job.stage_message && job.status !== 'failed' && (
                          <p className="text-xs text-slate-500 dark:text-slate-400">{job.stage_message}</p>
                        )}
                        {job.error_message && (
                          <p className="text-xs text-rose-600 dark:text-rose-400">{job.error_message}</p>
                        )}
                      </div>

                      <div className="flex shrink-0 items-center gap-1.5">
                        {running && (
                          <button
                            type="button"
                            onClick={() => api.cancelTGJob(job.id)}
                            title="取消"
                            className="rounded-xl border border-slate-200 p-2 text-slate-500 hover:bg-slate-50 dark:border-slate-700 dark:hover:bg-slate-800"
                          >
                            <X className="h-4 w-4" />
                          </button>
                        )}
                        {(job.status === 'failed' || job.status === 'canceled') && (
                          <button
                            type="button"
                            onClick={() => api.retryTGJob(job.id)}
                            title="重试推送"
                            className="rounded-xl border border-amber-200 bg-amber-50 p-2 text-amber-700 hover:bg-amber-100 dark:border-amber-900 dark:bg-amber-950/50 dark:text-amber-300"
                          >
                            <RotateCcw className="h-4 w-4" />
                          </button>
                        )}
                        <button
                          type="button"
                          onClick={() => api.deleteTGJob(job.id)}
                          title="删除记录"
                          className="rounded-xl border border-slate-200 p-2 text-slate-500 hover:border-rose-200 hover:bg-rose-50 hover:text-rose-600 dark:border-slate-700 dark:hover:border-rose-900 dark:hover:bg-rose-950/40"
                        >
                          <Trash2 className="h-4 w-4" />
                        </button>
                      </div>
                    </div>

                    <div className="flex items-center gap-2.5">
                      <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-slate-100 dark:bg-slate-800">
                        <div
                          className={`h-full rounded-full transition-all ${
                            job.status === 'completed'
                              ? 'bg-emerald-500'
                              : job.status === 'skipped'
                                ? 'bg-teal-500'
                                : job.status === 'failed'
                                  ? 'bg-rose-500'
                                  : 'bg-sky-500'
                          }`}
                          style={{ width: `${pct}%` }}
                        />
                      </div>
                      <span className="w-11 text-right font-mono text-[11px] text-slate-500 tabular-nums">{pct}%</span>
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      )}
    </div>
  );
};

const TgJobBadge: React.FC<{ status: TGJob['status'] }> = ({ status }) => {
  const map: Record<TGJob['status'], { label: string; cls: string }> = {
    queued: { label: '排队中', cls: 'bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-300' },
    probing: { label: '探测元数据', cls: 'bg-sky-100 text-sky-700 dark:bg-sky-950 dark:text-sky-300' },
    transcoding: { label: '智能转码中', cls: 'bg-violet-100 text-violet-700 dark:bg-violet-950 dark:text-violet-300' },
    splitting: { label: '安全分段中', cls: 'bg-amber-100 text-amber-700 dark:bg-amber-950 dark:text-amber-300' },
    uploading: { label: '推送至 TG', cls: 'bg-sky-100 text-sky-700 dark:bg-sky-950 dark:text-sky-300' },
    completed: { label: '已推送成功', cls: 'bg-emerald-100 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300' },
    skipped: { label: '同群已跳过', cls: 'bg-teal-100 text-teal-700 dark:bg-teal-950 dark:text-teal-300' },
    failed: { label: '失败', cls: 'bg-rose-100 text-rose-700 dark:bg-rose-950 dark:text-rose-300' },
    canceled: { label: '已取消', cls: 'bg-slate-100 text-slate-500 dark:bg-slate-800 dark:text-slate-400' },
  };
  const item = map[status] || map.queued;
  return <span className={`rounded-full px-2 py-0.5 text-[11px] font-medium ${item.cls}`}>{item.label}</span>;
};

const CloudJobBadge: React.FC<{ status: OpenListJob['status'] }> = ({ status }) => {
  const map: Record<OpenListJob['status'], { label: string; cls: string }> = {
    queued: { label: '排队中', cls: 'bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-300' },
    checking: { label: '判重检查中', cls: 'bg-sky-100 text-sky-700 dark:bg-sky-950 dark:text-sky-300' },
    uploading: { label: '传输中', cls: 'bg-indigo-100 text-indigo-700 dark:bg-indigo-950 dark:text-indigo-300' },
    polling: { label: 'OpenList 异步处理中', cls: 'bg-violet-100 text-violet-700 dark:bg-violet-950 dark:text-violet-300' },
    completed: { label: '已转存成功', cls: 'bg-emerald-100 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300' },
    skipped: { label: '同文件已跳过', cls: 'bg-teal-100 text-teal-700 dark:bg-teal-950 dark:text-teal-300' },
    failed: { label: '失败', cls: 'bg-rose-100 text-rose-700 dark:bg-rose-950 dark:text-rose-300' },
    canceled: { label: '已取消', cls: 'bg-slate-100 text-slate-500 dark:bg-slate-800 dark:text-slate-400' },
  };
  const item = map[status] || map.queued;
  return <span className={`rounded-full px-2 py-0.5 text-[11px] font-medium ${item.cls}`}>{item.label}</span>;
};
