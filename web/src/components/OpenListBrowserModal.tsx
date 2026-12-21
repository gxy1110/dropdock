import React, { useCallback, useEffect, useState } from 'react';
import { Check, ChevronRight, Folder, Home, RefreshCw } from 'lucide-react';
import { OpenListRemoteEntry, api } from '../lib/api';
import { Modal } from './Modal';

interface Props {
  open: boolean;
  onClose: () => void;
  profileId: string;
  profileName: string;
  initialPath?: string;
  onSelect: (remotePath: string) => void;
}

export const OpenListBrowserModal: React.FC<Props> = ({
  open,
  onClose,
  profileId,
  profileName,
  initialPath = '/',
  onSelect,
}) => {
  const [curPath, setCurPath] = useState(initialPath || '/');
  const [entries, setEntries] = useState<OpenListRemoteEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const load = useCallback(
    async (targetPath: string, refresh = false) => {
      if (!profileId) return;
      setLoading(true);
      setError('');
      try {
        const res = await api.browseOpenListRemote(profileId, targetPath, refresh);
        setEntries((res.entries || []).filter((e) => e.is_dir));
      } catch (err) {
        setError(err instanceof Error ? err.message : '读取 OpenList 目录失败');
      } finally {
        setLoading(false);
      }
    },
    [profileId],
  );

  useEffect(() => {
    if (open && profileId) {
      const start = initialPath && initialPath.startsWith('/') ? initialPath : '/';
      setCurPath(start);
      load(start, false);
    }
  }, [open, profileId, initialPath, load]);

  const segments = curPath.split('/').filter(Boolean);

  const goTo = (next: string) => {
    const clean = next.startsWith('/') ? next : `/${next}`;
    setCurPath(clean);
    load(clean, false);
  };

  return (
    <Modal open={open} onClose={onClose} title={`浏览 OpenList 目录 · ${profileName}`}>
      <div className="space-y-3">
        <div className="flex items-center justify-between gap-2 rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-xs dark:border-slate-700 dark:bg-slate-800">
          <div className="flex flex-wrap items-center gap-1 overflow-x-auto">
            <button
              type="button"
              onClick={() => goTo('/')}
              className="inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-slate-600 hover:bg-slate-200/70 dark:text-slate-300 dark:hover:bg-slate-700"
            >
              <Home className="h-3.5 w-3.5" />
              /
            </button>
            {segments.map((seg, i) => {
              const p = '/' + segments.slice(0, i + 1).join('/');
              return (
                <React.Fragment key={p}>
                  <ChevronRight className="h-3.5 w-3.5 shrink-0 text-slate-400" />
                  <button
                    type="button"
                    onClick={() => goTo(p)}
                    className="max-w-[140px] truncate rounded px-1.5 py-0.5 font-medium text-slate-700 hover:bg-slate-200/70 dark:text-slate-200 dark:hover:bg-slate-700"
                  >
                    {seg}
                  </button>
                </React.Fragment>
              );
            })}
          </div>
          <button
            type="button"
            onClick={() => load(curPath, true)}
            title="强制刷新远端缓存"
            className="shrink-0 rounded-lg p-1.5 text-slate-500 hover:bg-slate-200/70 dark:hover:bg-slate-700"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
          </button>
        </div>

        {error && (
          <div className="rounded-xl border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-700 dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-300">
            {error}
          </div>
        )}

        <div className="max-h-64 divide-y divide-slate-100 overflow-y-auto rounded-xl border border-slate-200 dark:divide-slate-800 dark:border-slate-700">
          {loading ? (
            <div className="py-10 text-center text-xs text-slate-400">正在读取云盘目录...</div>
          ) : entries.length === 0 ? (
            <div className="py-10 text-center text-xs text-slate-400">当前目录下没有子文件夹</div>
          ) : (
            entries.map((ent) => {
              const childPath = curPath === '/' ? `/${ent.name}` : `${curPath}/${ent.name}`;
              return (
                <button
                  key={ent.name}
                  type="button"
                  onClick={() => goTo(childPath)}
                  className="flex w-full items-center gap-2.5 px-3.5 py-2.5 text-left text-sm text-slate-800 hover:bg-slate-50 dark:text-slate-200 dark:hover:bg-slate-800/60"
                >
                  <Folder className="h-4 w-4 shrink-0 text-amber-500" />
                  <span className="truncate">{ent.name}</span>
                </button>
              );
            })
          )}
        </div>

        <div className="flex items-center justify-between gap-2 pt-1">
          <span className="truncate font-mono text-xs text-slate-500">当前选择：{curPath}</span>
          <div className="flex shrink-0 gap-2">
            <button
              type="button"
              onClick={onClose}
              className="rounded-xl px-3.5 py-2 text-xs font-medium text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
            >
              取消
            </button>
            <button
              type="button"
              onClick={() => {
                onSelect(curPath);
                onClose();
              }}
              className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-3.5 py-2 text-xs font-medium text-white hover:bg-indigo-500"
            >
              <Check className="h-3.5 w-3.5" />
              选择此目录
            </button>
          </div>
        </div>
      </div>
    </Modal>
  );
};
