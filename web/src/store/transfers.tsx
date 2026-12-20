import React, { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { apiFetch, getActiveNodeId } from '../lib/api';
import { desktopBridge, DesktopTaskDTO, isTauriDesktop } from '../lib/desktop';
import { DroppedFile } from '../lib/dnd';
import {
  ConflictPolicy,
  TransferConfig,
  TransferTask,
  UploadTarget,
  getApiPrefix,
  getAuthTokenForTarget,
  runChunkedUpload,
} from '../lib/uploader';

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

function dtoToTask(d: DesktopTaskDTO): TransferTask {
  return {
    localId: d.local_id,
    localPath: d.local_path,
    filename: d.filename,
    fileSize: d.file_size,
    target: {
      mode: 'admin',
      rootId: d.root_id,
      targetDir: d.target_dir,
    },
    conflictPolicy: d.conflict_policy,
    uploadId: d.upload_id || undefined,
    chunkSize: d.chunk_size,
    totalChunks: d.total_chunks,
    uploadedChunksCount: d.uploaded_chunks_count,
    uploadedBytes: d.uploaded_bytes,
    speedBps: d.speed_bps,
    etaSec: d.eta_sec,
    status: d.status,
    channel: d.channel || undefined,
    resumed: d.resumed,
    finalPath: d.final_path || undefined,
    skipped: d.skipped,
    error: d.error || undefined,
    createdAt: d.created_at,
  };
}

interface TransferContextValue {
  tasks: TransferTask[];
  config: TransferConfig;
  isDesktopEngine: boolean;
  updateConfig: (patch: Partial<TransferConfig>) => void;
  enqueueFiles: (files: DroppedFile[], target: UploadTarget) => void;
  enqueueDesktopPaths: (paths: string[], rootId: string, targetDir: string) => Promise<void>;
  pickAndUploadDesktopFiles: (rootId: string, targetDir: string) => Promise<boolean>;
  pickAndUploadDesktopFolder: (rootId: string, targetDir: string) => Promise<boolean>;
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
  const desktopMode = isTauriDesktop();
  const [tasks, setTasks] = useState<TransferTask[]>([]);
  const [config, setConfig] = useState<TransferConfig>(loadConfig);
  const [lastCompletedAt, setLastCompletedAt] = useState(0);

  const configRef = useRef(config);
  configRef.current = config;

  const tasksRef = useRef(tasks);
  tasksRef.current = tasks;

  const prevCompletedIdsRef = useRef<Set<string>>(new Set());
  const controllersRef = useRef<Map<string, AbortController>>(new Map());
  const runningIdsRef = useRef<Set<string>>(new Set());

  // Desktop mode: sync initial state & listen to Rust TransferEngine events
  useEffect(() => {
    if (!desktopMode) return;
    let active = true;
    let unlisten: (() => void) | null = null;

    const applyDesktopList = (list: DesktopTaskDTO[]) => {
      if (!active) return;
      const mapped = list.map(dtoToTask);
      let newlyCompleted = false;
      for (const t of mapped) {
        if (t.status === 'completed' && !prevCompletedIdsRef.current.has(t.localId)) {
          prevCompletedIdsRef.current.add(t.localId);
          newlyCompleted = true;
        }
      }
      setTasks(mapped);
      if (newlyCompleted) setLastCompletedAt(Date.now());
    };

    desktopBridge
      .tasksList()
      .then((list) => {
        for (const d of list) {
          if (d.status === 'completed') prevCompletedIdsRef.current.add(d.local_id);
        }
        if (active) setTasks(list.map(dtoToTask));
      })
      .catch(() => {});

    desktopBridge
      .getConfig()
      .then((c) => {
        if (!active) return;
        setConfig({
          concurrency: c.concurrency,
          chunkSizeMB: c.wan_chunk_mb,
          speedLimitMBps: c.speed_limit_mbps,
          conflictPolicy: c.conflict_policy,
        });
      })
      .catch(() => {});

    desktopBridge
      .onTransfersUpdated(applyDesktopList)
      .then((fn) => {
        if (active) unlisten = fn;
        else fn();
      })
      .catch(() => {});

    return () => {
      active = false;
      unlisten?.();
    };
  }, [desktopMode]);

  const updateConfig = useCallback(
    (patch: Partial<TransferConfig>) => {
      setConfig((prev) => {
        const next = { ...prev, ...patch };
        localStorage.setItem(CONFIG_STORAGE_KEY, JSON.stringify(next));
        if (desktopMode) {
          desktopBridge
            .updateConfig({
              concurrency: next.concurrency,
              wan_chunk_mb: next.chunkSizeMB,
              lan_chunk_mb: Math.max(next.chunkSizeMB, 16),
              speed_limit_mbps: next.speedLimitMBps,
              conflict_policy: next.conflictPolicy,
              auto_resume_on_start: true,
            })
            .catch(() => {});
        }
        return next;
      });
    },
    [desktopMode],
  );

  const patchTask = useCallback((localId: string, patch: Partial<TransferTask>) => {
    setTasks((prev) => prev.map((t) => (t.localId === localId ? { ...t, ...patch } : t)));
  }, []);

  const kickScheduler = useCallback(() => {
    if (desktopMode) return;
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
  }, [desktopMode, patchTask]);

  useEffect(() => {
    if (!desktopMode) kickScheduler();
  }, [tasks, desktopMode, kickScheduler]);

  // Browser tab warning while uploading (Desktop hides to tray safely)
  useEffect(() => {
    if (desktopMode) return;
    const hasRunning = tasks.some(
      (t) =>
        t.status === 'uploading' ||
        t.status === 'hashing' ||
        t.status === 'finalizing' ||
        t.status === 'waiting_network',
    );
    if (!hasRunning) return;
    const handler = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = '';
    };
    window.addEventListener('beforeunload', handler);
    return () => window.removeEventListener('beforeunload', handler);
  }, [tasks, desktopMode]);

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

  const enqueueDesktopPaths = useCallback(async (paths: string[], rootId: string, targetDir: string) => {
    if (!paths.length) return;
    const nodeId = getActiveNodeId();
    if (!nodeId) return;
    await desktopBridge.enqueuePaths(paths, nodeId, rootId, targetDir);
  }, []);

  const pickAndUploadDesktopFiles = useCallback(
    async (rootId: string, targetDir: string): Promise<boolean> => {
      const paths = await desktopBridge.pickFiles();
      if (!paths.length) return false;
      await enqueueDesktopPaths(paths, rootId, targetDir);
      return true;
    },
    [enqueueDesktopPaths],
  );

  const pickAndUploadDesktopFolder = useCallback(
    async (rootId: string, targetDir: string): Promise<boolean> => {
      const folder = await desktopBridge.pickFolder();
      if (!folder) return false;
      await enqueueDesktopPaths([folder], rootId, targetDir);
      return true;
    },
    [enqueueDesktopPaths],
  );

  const pauseTask = useCallback(
    (localId: string) => {
      if (desktopMode) {
        desktopBridge.pauseTask(localId).catch(() => {});
        return;
      }
      controllersRef.current.get(localId)?.abort();
      patchTask(localId, { status: 'paused', speedBps: 0, etaSec: 0 });
    },
    [desktopMode, patchTask],
  );

  const resumeTask = useCallback(
    (localId: string) => {
      if (desktopMode) {
        desktopBridge.resumeTask(localId).catch(() => {});
        return;
      }
      patchTask(localId, { status: 'queued', error: undefined });
    },
    [desktopMode, patchTask],
  );

  const cancelTask = useCallback(
    (localId: string, deleteServerSession = true) => {
      if (desktopMode) {
        desktopBridge.cancelTask(localId, deleteServerSession).catch(() => {});
        return;
      }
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
    },
    [desktopMode],
  );

  const pauseAll = useCallback(() => {
    if (desktopMode) {
      desktopBridge.pauseAll().catch(() => {});
      return;
    }
    controllersRef.current.forEach((c) => c.abort());
    setTasks((prev) =>
      prev.map((t) =>
        t.status === 'queued' ||
        t.status === 'uploading' ||
        t.status === 'hashing' ||
        t.status === 'waiting_network'
          ? { ...t, status: 'paused', speedBps: 0, etaSec: 0 }
          : t,
      ),
    );
  }, [desktopMode]);

  const resumeAll = useCallback(() => {
    if (desktopMode) {
      desktopBridge.resumeAll().catch(() => {});
      return;
    }
    setTasks((prev) =>
      prev.map((t) =>
        t.status === 'paused' || t.status === 'error' ? { ...t, status: 'queued', error: undefined } : t,
      ),
    );
  }, [desktopMode]);

  const clearCompleted = useCallback(() => {
    if (desktopMode) {
      desktopBridge.clearCompleted().catch(() => {});
      return;
    }
    setTasks((prev) => prev.filter((t) => t.status !== 'completed' && t.status !== 'canceled'));
  }, [desktopMode]);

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
    isDesktopEngine: desktopMode,
    updateConfig,
    enqueueFiles,
    enqueueDesktopPaths,
    pickAndUploadDesktopFiles,
    pickAndUploadDesktopFolder,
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
