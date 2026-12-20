import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { apiFetch } from '../lib/api';
import {
  ConflictPolicy,
  TransferConfig,
  TransferTask,
  UploadTarget,
  getApiPrefix,
  getAuthTokenForTarget,
  runChunkedUpload,
} from '../lib/uploader';
import { DroppedFile } from '../lib/dnd';

const CONFIG_STORAGE_KEY = 'dropdock_transfer_cfg';

const DEFAULT_CFG: TransferConfig = {
  concurrency: 3,
  chunkSizeMB: 8,
  speedLimitMBps: 0,
  conflictPolicy: 'rename',
};

function loadConfig(): TransferConfig {
  try {
    const raw = localStorage.getItem(CONFIG_STORAGE_KEY);
    if (!raw) return DEFAULT_CFG;
    return { ...DEFAULT_CFG, ...JSON.parse(raw) };
  } catch {
    return DEFAULT_CFG;
  }
}

interface TransferContextValue {
  tasks: TransferTask[];
  config: TransferConfig;
  updateConfig: (patch: Partial<TransferConfig>) => void;
  enqueueFiles: (files: DroppedFile[], target: UploadTarget) => void;
  pauseTask: (localId: string) => void;
  resumeTask: (localId: string) => void;
  cancelTask: (localId: string, deleteServerSession?: boolean) => void;
  pauseAll: () => void;
  resumeAll: () => void;
  clearCompleted: () => void;
  activeCount: number;
  totalSpeedBps: number;
  lastCompletedAt: number;
}

const TransferContext = createContext<TransferContextValue | null>(null);

export const TransferProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const [tasks, setTasks] = useState<TransferTask[]>([]);
  const [config, setConfig] = useState<TransferConfig>(loadConfig);
  const [lastCompletedAt, setLastCompletedAt] = useState(0);

  const configRef = useRef(config);
  configRef.current = config;

  const tasksRef = useRef(tasks);
  tasksRef.current = tasks;

  const controllersRef = useRef<Map<string, AbortController>>(new Map());
  const runningIdsRef = useRef<Set<string>>(new Set());

  const updateConfig = useCallback((patch: Partial<TransferConfig>) => {
    setConfig((prev) => {
      const next = { ...prev, ...patch };
      localStorage.setItem(CONFIG_STORAGE_KEY, JSON.stringify(next));
      return next;
    });
  }, []);

  const patchTask = useCallback((localId: string, patch: Partial<TransferTask>) => {
    setTasks((prev) => prev.map((t) => (t.localId === localId ? { ...t, ...patch } : t)));
  }, []);

  const kickScheduler = useCallback(() => {
    const maxParallelFiles = 2;
    const currentTasks = tasksRef.current;

    for (const task of currentTasks) {
      if (runningIdsRef.current.size >= maxParallelFiles) break;
      if (task.status !== 'queued') continue;
      if (runningIdsRef.current.has(task.localId)) continue;

      runningIdsRef.current.add(task.localId);
      const controller = new AbortController();
      controllersRef.current.set(task.localId, controller);

      runChunkedUpload(
        task,
        () => configRef.current,
        controller.signal,
        (patch) => patchTask(task.localId, patch),
      )
        .then(() => {
          setLastCompletedAt(Date.now());
        })
        .catch((err) => {
          if (err instanceof DOMException && err.name === 'AbortError') {
            return;
          }
          patchTask(task.localId, {
            status: 'error',
            speedBps: 0,
            etaSec: 0,
            error: err instanceof Error ? err.message : '上传失败',
          });
        })
        .finally(() => {
          runningIdsRef.current.delete(task.localId);
          controllersRef.current.delete(task.localId);
          setTimeout(() => kickScheduler(), 30);
        });
    }
  }, [patchTask]);

  useEffect(() => {
    kickScheduler();
  }, [tasks, kickScheduler]);

  // Warn before closing browser tab while transfers are actively running.
  useEffect(() => {
    const hasRunning = tasks.some((t) =>
      t.status === 'uploading' || t.status === 'hashing' || t.status === 'finalizing' || t.status === 'waiting_network',
    );
    if (!hasRunning) return;
    const handler = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = '';
    };
    window.addEventListener('beforeunload', handler);
    return () => window.removeEventListener('beforeunload', handler);
  }, [tasks]);

  const enqueueFiles = useCallback((files: DroppedFile[], baseTarget: UploadTarget) => {
    const policy: ConflictPolicy = configRef.current.conflictPolicy;
    const chunkSize = configRef.current.chunkSizeMB * 1024 * 1024;
    const now = Date.now();

    const newTasks: TransferTask[] = files.map((item, idx) => {
      const targetDir = [baseTarget.targetDir, item.relativeDir].filter(Boolean).join('/');
      return {
        localId: `t_${now}_${idx}_${Math.random().toString(36).slice(2, 7)}`,
        file: item.file,
        filename: item.file.name,
        fileSize: item.file.size,
        target: { ...baseTarget, targetDir },
        conflictPolicy: policy,
        chunkSize,
        totalChunks: item.file.size === 0 ? 0 : Math.ceil(item.file.size / chunkSize),
        uploadedChunksCount: 0,
        uploadedBytes: 0,
        speedBps: 0,
        etaSec: 0,
        status: 'queued',
        resumed: false,
        createdAt: now + idx,
      };
    });

    setTasks((prev) => [...newTasks, ...prev]);
  }, []);

  const pauseTask = useCallback((localId: string) => {
    controllersRef.current.get(localId)?.abort();
    patchTask(localId, { status: 'paused', speedBps: 0, etaSec: 0 });
  }, [patchTask]);

  const resumeTask = useCallback((localId: string) => {
    patchTask(localId, { status: 'queued', error: undefined });
  }, [patchTask]);

  const cancelTask = useCallback((localId: string, deleteServerSession = true) => {
    controllersRef.current.get(localId)?.abort();
    const targetTask = tasksRef.current.find((t) => t.localId === localId);
    if (deleteServerSession && targetTask?.uploadId && targetTask.status !== 'completed') {
      const prefix = getApiPrefix(targetTask.target);
      const token = getAuthTokenForTarget(targetTask.target);
      apiFetch(`${prefix}/${encodeURIComponent(targetTask.uploadId)}`, {
        method: 'DELETE',
        token,
      }).catch(() => {});
    }
    setTasks((prev) => prev.filter((t) => t.localId !== localId));
  }, []);

  const pauseAll = useCallback(() => {
    controllersRef.current.forEach((c) => c.abort());
    setTasks((prev) =>
      prev.map((t) =>
        t.status === 'queued' || t.status === 'uploading' || t.status === 'hashing' || t.status === 'waiting_network'
          ? { ...t, status: 'paused', speedBps: 0, etaSec: 0 }
          : t,
      ),
    );
  }, []);

  const resumeAll = useCallback(() => {
    setTasks((prev) =>
      prev.map((t) => (t.status === 'paused' || t.status === 'error' ? { ...t, status: 'queued', error: undefined } : t)),
    );
  }, []);

  const clearCompleted = useCallback(() => {
    setTasks((prev) => prev.filter((t) => t.status !== 'completed' && t.status !== 'canceled'));
  }, []);

  const activeCount = useMemo(
    () =>
      tasks.filter(
        (t) =>
          t.status === 'queued' ||
          t.status === 'hashing' ||
          t.status === 'uploading' ||
          t.status === 'waiting_network' ||
          t.status === 'finalizing' ||
          t.status === 'paused',
      ).length,
    [tasks],
  );

  const totalSpeedBps = useMemo(
    () => tasks.reduce((sum, t) => sum + (t.status === 'uploading' ? t.speedBps : 0), 0),
    [tasks],
  );

  const value: TransferContextValue = {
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
  };

  return <TransferContext.Provider value={value}>{children}</TransferContext.Provider>;
};

export function useTransfers(): TransferContextValue {
  const ctx = useContext(TransferContext);
  if (!ctx) throw new Error('useTransfers must be used inside TransferProvider');
  return ctx;
}
