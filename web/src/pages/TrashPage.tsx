import React, { useCallback, useEffect, useState } from 'react';
import { File as FileIcon, Folder, RefreshCw, RotateCcw, Trash2 } from 'lucide-react';
import { TrashItem, api } from '../lib/api';
import { formatBytes, formatTime } from '../lib/format';

export const TrashPage: React.FC = () => {
  const [items, setItems] = useState<TrashItem[]>([]);
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.listTrash();
      setItems(res.items);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const handleRestore = async (id: string) => {
    await api.restoreTrash([id]);
    load();
  };

  const handlePurge = async (id: string) => {
    if (!window.confirm('确定彻底删除该条目吗？此操作不可恢复。')) return;
    await api.purgeTrash([id], false);
    load();
  };

  const handleEmptyAll = async () => {
    if (!items.length) return;
    if (!window.confirm(`确定彻底清空回收站全部 ${items.length} 项吗？此操作不可恢复。`)) return;
    await api.purgeTrash(undefined, true);
    load();
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-bold text-slate-900 dark:text-white">回收站</h1>
          <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
            文件删除后同盘原子移入 `.trash`，超过保留期限后自动彻底清理
          </p>
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={load}
            className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            刷新
          </button>
          <button
            type="button"
            disabled={!items.length}
            onClick={handleEmptyAll}
            className="inline-flex items-center gap-1.5 rounded-xl bg-rose-600 px-3.5 py-1.5 text-xs font-medium text-white hover:bg-rose-500 disabled:opacity-40"
          >
            <Trash2 className="h-3.5 w-3.5" />
            清空回收站
          </button>
        </div>
      </div>

      <div className="divide-y divide-slate-100 overflow-hidden rounded-2xl border border-slate-200 bg-white dark:divide-slate-800 dark:border-slate-800 dark:bg-slate-900">
        {items.length === 0 ? (
          <div className="px-6 py-16 text-center text-sm text-slate-400">回收站是空的</div>
        ) : (
          items.map((it) => (
            <div key={it.id} className="flex flex-wrap items-center justify-between gap-3 px-4 py-3.5">
              <div className="flex min-w-0 items-center gap-3">
                {it.is_dir ? (
                  <Folder className="h-5 w-5 shrink-0 text-amber-500" />
                ) : (
                  <FileIcon className="h-5 w-5 shrink-0 text-slate-400" />
                )}
                <div className="min-w-0">
                  <p className="truncate text-sm font-medium text-slate-900 dark:text-slate-100">{it.name}</p>
                  <p className="truncate font-mono text-xs text-slate-500 dark:text-slate-400">
                    原位置：/{it.root_id}/{it.original_path} · {formatBytes(it.size)} · 自动清理 {formatTime(it.expires_at)}
                  </p>
                </div>
              </div>
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  onClick={() => handleRestore(it.id)}
                  className="inline-flex items-center gap-1 rounded-xl border border-slate-200 px-3 py-1.5 text-xs font-medium text-indigo-600 hover:bg-indigo-50 dark:border-slate-700 dark:text-indigo-400 dark:hover:bg-indigo-950/50"
                >
                  <RotateCcw className="h-3.5 w-3.5" />
                  还原
                </button>
                <button
                  type="button"
                  onClick={() => handlePurge(it.id)}
                  className="rounded-xl border border-rose-200 px-3 py-1.5 text-xs font-medium text-rose-600 hover:bg-rose-50 dark:border-rose-900 dark:text-rose-400 dark:hover:bg-rose-950/40"
                >
                  彻底删除
                </button>
              </div>
            </div>
          ))
        )}
      </div>
    </div>
  );
};
