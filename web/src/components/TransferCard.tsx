import React from 'react';
import {
  AlertCircle,
  CheckCircle2,
  Globe,
  Pause,
  Play,
  RefreshCw,
  Wifi,
  WifiOff,
  X,
  Zap,
} from 'lucide-react';
import { formatBytes, formatEta, formatSpeed } from '../lib/format';
import { TransferTask } from '../lib/uploader';

interface Props {
  task: TransferTask;
  onPause: (id: string) => void;
  onResume: (id: string) => void;
  onCancel: (id: string) => void;
  compact?: boolean;
}

export const TransferCard: React.FC<Props> = ({ task, onPause, onResume, onCancel, compact }) => {
  const pct = task.fileSize > 0 ? Math.min(100, Math.round((task.uploadedBytes / task.fileSize) * 1000) / 10) : task.status === 'completed' ? 100 : 0;

  const statusMeta = (() => {
    switch (task.status) {
      case 'queued':
        return { text: '排队中', color: 'text-slate-500', bar: 'bg-slate-400' };
      case 'hashing':
        return { text: '计算抽样指纹...', color: 'text-indigo-600 dark:text-indigo-400', bar: 'bg-indigo-500 animate-pulse' };
      case 'uploading':
        return {
          text: `${formatSpeed(task.speedBps)} · 剩余 ${formatEta(task.etaSec)}`,
          color: 'text-indigo-600 dark:text-indigo-400',
          bar: 'bg-indigo-600 dark:bg-indigo-500',
        };
      case 'waiting_network':
        return { text: '网络已断开，恢复后自动续传...', color: 'text-amber-600 dark:text-amber-400', bar: 'bg-amber-500' };
      case 'paused':
        return { text: '已暂停（服务端保留断点）', color: 'text-slate-500', bar: 'bg-slate-400' };
      case 'finalizing':
        return { text: '原子落盘校验中...', color: 'text-emerald-600 dark:text-emerald-400', bar: 'bg-emerald-500 animate-pulse' };
      case 'completed':
        return {
          text: task.skipped ? '同名已跳过' : '上传完成（逐片 SHA-256 已验证）',
          color: 'text-emerald-600 dark:text-emerald-400',
          bar: 'bg-emerald-500',
        };
      case 'error':
        return { text: task.error || '上传失败', color: 'text-rose-600 dark:text-rose-400', bar: 'bg-rose-500' };
      default:
        return { text: '已取消', color: 'text-slate-400', bar: 'bg-slate-300' };
    }
  })();

  return (
    <div
      className={`rounded-xl border border-slate-200 bg-white transition dark:border-slate-800 dark:bg-slate-900 ${
        compact ? 'p-3' : 'p-4'
      }`}
    >
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <p className="truncate text-sm font-medium text-slate-900 dark:text-slate-100" title={task.filename}>
              {task.filename}
            </p>
            {task.resumed && (
              <span className="inline-flex items-center gap-1 rounded-full bg-emerald-100 px-2 py-0.5 text-[11px] font-medium text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300">
                <Zap className="h-3 w-3" />
                秒续传
              </span>
            )}
            {task.channel === 'lan' && (
              <span className="inline-flex items-center gap-1 rounded-full bg-emerald-100 px-2 py-0.5 text-[11px] font-medium text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300">
                <Wifi className="h-3 w-3" />
                LAN
              </span>
            )}
            {task.channel === 'wan' && (
              <span className="inline-flex items-center gap-1 rounded-full bg-amber-100 px-2 py-0.5 text-[11px] font-medium text-amber-700 dark:bg-amber-950 dark:text-amber-300">
                <Globe className="h-3 w-3" />
                WAN
              </span>
            )}
            {task.status === 'waiting_network' && <WifiOff className="h-3.5 w-3.5 text-amber-500" />}
            {task.status === 'completed' && <CheckCircle2 className="h-4 w-4 text-emerald-500" />}
            {task.status === 'error' && <AlertCircle className="h-4 w-4 text-rose-500" />}
          </div>
          {!compact && (
            <p className="mt-0.5 truncate font-mono text-xs text-slate-500 dark:text-slate-400">
              {task.target.mode === 'collect'
                ? `收集目录 /${task.target.targetDir}`
                : `/${task.target.rootId}/${task.target.targetDir}`}
            </p>
          )}
        </div>

        <div className="flex shrink-0 items-center gap-1">
          {(task.status === 'uploading' || task.status === 'queued' || task.status === 'waiting_network') && (
            <button
              type="button"
              onClick={() => onPause(task.localId)}
              title="暂停"
              className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100 hover:text-slate-800 dark:hover:bg-slate-800 dark:hover:text-slate-200"
            >
              <Pause className="h-4 w-4" />
            </button>
          )}
          {(task.status === 'paused' || task.status === 'error') && (
            <button
              type="button"
              onClick={() => onResume(task.localId)}
              title={task.status === 'error' ? '重试续传' : '继续上传'}
              className="rounded-lg p-1.5 text-indigo-600 hover:bg-indigo-50 dark:text-indigo-400 dark:hover:bg-indigo-950/50"
            >
              {task.status === 'error' ? <RefreshCw className="h-4 w-4" /> : <Play className="h-4 w-4" />}
            </button>
          )}
          <button
            type="button"
            onClick={() => onCancel(task.localId)}
            title={task.status === 'completed' ? '移出列表' : '取消并清理临时分片'}
            className="rounded-lg p-1.5 text-slate-400 hover:bg-rose-50 hover:text-rose-600 dark:hover:bg-rose-950/40 dark:hover:text-rose-400"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      </div>

      <div className="mt-2.5 h-1.5 w-full overflow-hidden rounded-full bg-slate-100 dark:bg-slate-800">
        <div
          className={`h-full rounded-full transition-all duration-300 ${statusMeta.bar}`}
          style={{ width: `${pct}%` }}
        />
      </div>

      <div className="mt-2 flex flex-wrap items-center justify-between gap-2 text-xs">
        <span className={`truncate font-medium tabular-nums ${statusMeta.color}`}>{statusMeta.text}</span>
        <span className="shrink-0 text-slate-500 tabular-nums dark:text-slate-400">
          {formatBytes(task.uploadedBytes)} / {formatBytes(task.fileSize)}
          {task.totalChunks > 0 && ` · 分片 ${task.uploadedChunksCount}/${task.totalChunks}`}
          {` (${pct.toFixed(1)}%)`}
        </span>
      </div>
    </div>
  );
};
