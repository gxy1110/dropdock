import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  Archive,
  ChevronRight,
  CloudUpload,
  Download,
  Edit3,
  Eye,
  File as FileIcon,
  FileCode,
  FileText,
  Film,
  Folder,
  FolderInput,
  FolderPlus,
  FolderUp,
  HardDrive,
  Home,
  Image as ImageIcon,
  Link2,
  Music,
  RefreshCw,
  Search,
  Send,
  Trash2,
  Upload,
} from 'lucide-react';
import { CreateLinkModal } from '../components/CreateLinkModal';
import { FilePreviewModal, PreviewItem } from '../components/FilePreviewModal';
import { Modal } from '../components/Modal';
import { OpenListTransferModal } from '../components/OpenListTransferModal';
import { TgPushModal } from '../components/TgPushModal';
import { FileEntry, StorageRoot, api } from '../lib/api';
import { desktopBridge, isTauriDesktop } from '../lib/desktop';
import { extractDroppedFiles, extractInputFiles } from '../lib/dnd';
import { formatBytes, formatTime } from '../lib/format';
import { useTransfers } from '../store/transfers';

function renderFileTypeIcon(name: string) {
  const dot = name.lastIndexOf('.');
  const ext = dot >= 0 ? name.slice(dot).toLowerCase() : '';
  if (['.jpg', '.jpeg', '.png', '.gif', '.webp', '.svg', '.bmp', '.avif'].includes(ext)) {
    return <ImageIcon className="h-4 w-4 shrink-0 text-emerald-500" />;
  }
  if (['.mp4', '.m4v', '.mkv', '.mov', '.webm', '.avi', '.ts', '.flv', '.wmv'].includes(ext)) {
    return <Film className="h-4 w-4 shrink-0 text-violet-500" />;
  }
  if (['.mp3', '.m4a', '.aac', '.flac', '.ogg', '.opus', '.wav'].includes(ext)) {
    return <Music className="h-4 w-4 shrink-0 text-pink-500" />;
  }
  if (['.pdf', '.md', '.txt', '.log', '.doc', '.docx'].includes(ext)) {
    return <FileText className="h-4 w-4 shrink-0 text-sky-500" />;
  }
  if (['.json', '.yaml', '.yml', '.toml', '.go', '.ts', '.tsx', '.js', '.py', '.kt', '.rs', '.sh', '.sql', '.html', '.css'].includes(ext)) {
    return <FileCode className="h-4 w-4 shrink-0 text-indigo-500" />;
  }
  if (['.zip', '.rar', '.7z', '.tar', '.gz', '.xz'].includes(ext)) {
    return <Archive className="h-4 w-4 shrink-0 text-amber-500" />;
  }
  return <FileIcon className="h-4 w-4 shrink-0 text-slate-400" />;
}

export const FilesPage: React.FC<{
  onOpenTransfers: () => void;
  onOpenCloudTransfers?: () => void;
  onOpenTGTransfers?: () => void;
}> = ({ onOpenTransfers, onOpenCloudTransfers, onOpenTGTransfers }) => {
  const {
    enqueueFiles,
    enqueueDesktopPaths,
    pickAndUploadDesktopFiles,
    pickAndUploadDesktopFolder,
    isDesktopEngine,
    lastCompletedAt,
  } = useTransfers();

  const [roots, setRoots] = useState<StorageRoot[]>([]);
  const [activeRoot, setActiveRoot] = useState('');
  const [curPath, setCurPath] = useState('');
  const [entries, setEntries] = useState<FileEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [query, setQuery] = useState('');
  const [sortBy, setSortBy] = useState<'name' | 'size' | 'mtime'>('name');
  const [order, setOrder] = useState<'asc' | 'desc'>('asc');
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [dragging, setDragging] = useState(false);

  // Modals
  const [mkdirOpen, setMkdirOpen] = useState(false);
  const [newFolderName, setNewFolderName] = useState('');
  const [renameTarget, setRenameTarget] = useState<FileEntry | null>(null);
  const [renameVal, setRenameVal] = useState('');
  const [moveOpen, setMoveOpen] = useState(false);
  const [movePaths, setMovePaths] = useState<string[]>([]);
  const [moveTargetDir, setMoveTargetDir] = useState('');
  const [linkModal, setLinkModal] = useState<{
    open: boolean;
    relPath: string;
    isDir: boolean;
    defaultType: 'collect' | 'share';
  }>({ open: false, relPath: '', isDir: true, defaultType: 'share' });
  const [cloudModal, setCloudModal] = useState<{ open: boolean; paths: string[] }>({ open: false, paths: [] });
  const [tgModal, setTgModal] = useState<{ open: boolean; paths: string[] }>({ open: false, paths: [] });
  const [previewItem, setPreviewItem] = useState<PreviewItem | null>(null);

  const fileInputRef = useRef<HTMLInputElement>(null);
  const folderInputRef = useRef<HTMLInputElement>(null);
  const dragDepthRef = useRef(0);

  const loadRoots = useCallback(async () => {
    try {
      const res = await api.listRoots();
      setRoots(res.roots);
      setActiveRoot((prev) => (prev && res.roots.some((r) => r.id === prev) ? prev : res.roots[0]?.id || ''));
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载存储目录失败');
    }
  }, []);

  const loadFiles = useCallback(async () => {
    if (!activeRoot) return;
    setLoading(true);
    setError('');
    try {
      const res = await api.listFiles(activeRoot, curPath, query, sortBy, order);
      setEntries(res.entries);
      setSelected(new Set());
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载目录失败');
    } finally {
      setLoading(false);
    }
  }, [activeRoot, curPath, query, sortBy, order]);

  useEffect(() => {
    loadRoots();
  }, [loadRoots]);

  useEffect(() => {
    loadFiles();
  }, [loadFiles, lastCompletedAt]);

  // Desktop native OS drag-and-drop -> stream straight from disk via Rust engine
  useEffect(() => {
    if (!isTauriDesktop()) return;
    let active = true;
    let unlisten: (() => void) | null = null;
    desktopBridge
      .onFilesDropped((paths) => {
        if (!active || !paths.length || !activeRoot) return;
        enqueueDesktopPaths(paths, activeRoot, curPath).then(() => onOpenTransfers());
      })
      .then((fn) => {
        if (active) unlisten = fn;
        else fn();
      })
      .catch(() => {});
    return () => {
      active = false;
      unlisten?.();
    };
  }, [activeRoot, curPath, enqueueDesktopPaths, onOpenTransfers]);

  const handleUploadFilesClick = async () => {
    if (isDesktopEngine) {
      if (!activeRoot) return;
      const picked = await pickAndUploadDesktopFiles(activeRoot, curPath);
      if (picked) onOpenTransfers();
      return;
    }
    fileInputRef.current?.click();
  };

  const handleUploadFolderClick = async () => {
    if (isDesktopEngine) {
      if (!activeRoot) return;
      const picked = await pickAndUploadDesktopFolder(activeRoot, curPath);
      if (picked) onOpenTransfers();
      return;
    }
    folderInputRef.current?.click();
  };

  const handleUploadPicked = (dropped: ReturnType<typeof extractInputFiles>) => {
    if (!dropped.length || !activeRoot) return;
    enqueueFiles(dropped, { mode: 'admin', rootId: activeRoot, targetDir: curPath });
    onOpenTransfers();
  };

  const handleDrop = async (e: React.DragEvent) => {
    e.preventDefault();
    dragDepthRef.current = 0;
    setDragging(false);
    if (!activeRoot) return;
    const files = await extractDroppedFiles(e.dataTransfer);
    if (files.length > 0) {
      enqueueFiles(files, { mode: 'admin', rootId: activeRoot, targetDir: curPath });
      onOpenTransfers();
    }
  };

  const toggleSelect = (p: string) => {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(p)) next.delete(p);
      else next.add(p);
      return next;
    });
  };

  const toggleSelectAll = () => {
    if (selected.size === entries.length && entries.length > 0) {
      setSelected(new Set());
    } else {
      setSelected(new Set(entries.map((e) => e.path)));
    }
  };

  const handleMkdir = async (e: React.FormEvent) => {
    e.preventDefault();
    const name = newFolderName.trim();
    if (!name || !activeRoot) return;
    const full = curPath ? `${curPath}/${name}` : name;
    await api.mkdir(activeRoot, full);
    setNewFolderName('');
    setMkdirOpen(false);
    loadFiles();
  };

  const handleRename = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!renameTarget || !renameVal.trim() || !activeRoot) return;
    await api.rename(activeRoot, renameTarget.path, renameVal.trim());
    setRenameTarget(null);
    loadFiles();
  };

  const handleMove = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!activeRoot || !movePaths.length) return;
    await api.move(activeRoot, movePaths, moveTargetDir.trim());
    setMoveOpen(false);
    setMovePaths([]);
    loadFiles();
  };

  const handleDelete = async (paths: string[]) => {
    if (!activeRoot || !paths.length) return;
    if (!window.confirm(`确定删除选中的 ${paths.length} 项吗？（若已开启回收站将移入回收站）`)) return;
    await api.deleteFiles(activeRoot, paths, false);
    loadFiles();
    loadRoots();
  };

  const breadcrumbs = curPath ? curPath.split('/') : [];

  return (
    <div
      className="relative space-y-5"
      onDragEnter={(e) => {
        e.preventDefault();
        dragDepthRef.current++;
        setDragging(true);
      }}
      onDragOver={(e) => e.preventDefault()}
      onDragLeave={(e) => {
        e.preventDefault();
        dragDepthRef.current--;
        if (dragDepthRef.current <= 0) {
          dragDepthRef.current = 0;
          setDragging(false);
        }
      }}
      onDrop={handleDrop}
    >
      {/* Drag overlay */}
      {dragging && (
        <div className="pointer-events-none fixed inset-0 z-50 flex items-center justify-center bg-indigo-600/15 backdrop-blur-xs">
          <div className="rounded-3xl border-2 border-dashed border-indigo-500 bg-white/95 px-10 py-8 text-center shadow-2xl dark:bg-slate-900/95">
            <Upload className="mx-auto mb-2 h-10 w-10 text-indigo-600" />
            <p className="text-base font-semibold text-slate-900 dark:text-white">松开鼠标，立即并发分片断点续传</p>
            <p className="mt-1 text-xs text-slate-500">支持单个/多个大文件及整个文件夹递归上传至当前目录</p>
          </div>
        </div>
      )}

      {/* Hidden inputs */}
      <input
        ref={fileInputRef}
        type="file"
        multiple
        className="hidden"
        onChange={(e) => {
          handleUploadPicked(extractInputFiles(e.target.files));
          e.target.value = '';
        }}
      />
      <input
        ref={folderInputRef}
        type="file"
        multiple
        webkitdirectory=""
        className="hidden"
        onChange={(e) => {
          handleUploadPicked(extractInputFiles(e.target.files));
          e.target.value = '';
        }}
      />

      {/* Storage Roots */}
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {roots.map((r) => {
          const used = r.total_bytes > r.free_bytes ? r.total_bytes - r.free_bytes : 0;
          const pct = r.total_bytes > 0 ? Math.round((used / r.total_bytes) * 100) : 0;
          const active = r.id === activeRoot;
          return (
            <button
              key={r.id}
              type="button"
              onClick={() => {
                setActiveRoot(r.id);
                setCurPath('');
              }}
              className={`rounded-2xl border p-4 text-left transition ${
                active
                  ? 'border-indigo-500 bg-indigo-50/50 ring-2 ring-indigo-500/20 dark:border-indigo-500 dark:bg-indigo-950/30'
                  : 'border-slate-200 bg-white hover:border-slate-300 dark:border-slate-800 dark:bg-slate-900 dark:hover:border-slate-700'
              }`}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-slate-100">
                  <HardDrive className={`h-4 w-4 ${active ? 'text-indigo-600 dark:text-indigo-400' : 'text-slate-400'}`} />
                  {r.name}
                </span>
                <span className="font-mono text-[11px] text-slate-400">{r.id}</span>
              </div>
              {r.total_bytes > 0 && (
                <>
                  <div className="mt-2.5 h-1.5 overflow-hidden rounded-full bg-slate-200/80 dark:bg-slate-800">
                    <div
                      className={`h-full rounded-full ${pct > 90 ? 'bg-rose-500' : 'bg-indigo-600'}`}
                      style={{ width: `${pct}%` }}
                    />
                  </div>
                  <div className="mt-1.5 flex justify-between text-[11px] text-slate-500 tabular-nums dark:text-slate-400">
                    <span>可用 {formatBytes(r.free_bytes)}</span>
                    <span>共 {formatBytes(r.total_bytes)} ({pct}%)</span>
                  </div>
                </>
              )}
            </button>
          );
        })}
      </div>

      {/* Action Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200 bg-white p-3.5 dark:border-slate-800 dark:bg-slate-900">
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={handleUploadFilesClick}
            className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-3.5 py-2 text-sm font-medium text-white shadow-xs transition hover:bg-indigo-500"
          >
            <Upload className="h-4 w-4" />
            上传文件
          </button>
          <button
            type="button"
            onClick={handleUploadFolderClick}
            className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-200 dark:hover:bg-slate-700"
          >
            <FolderUp className="h-4 w-4" />
            传文件夹
          </button>
          <button
            type="button"
            onClick={() => setMkdirOpen(true)}
            className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-200 dark:hover:bg-slate-700"
          >
            <FolderPlus className="h-4 w-4" />
            新建目录
          </button>
          <button
            type="button"
            onClick={() =>
              setLinkModal({ open: true, relPath: curPath, isDir: true, defaultType: 'collect' })
            }
            className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-200 dark:hover:bg-slate-700"
          >
            <Link2 className="h-4 w-4" />
            收集/分享此目录
          </button>
        </div>

        <div className="flex flex-1 items-center justify-end gap-2 sm:flex-initial">
          <div className="relative w-full sm:w-56">
            <Search className="pointer-events-none absolute top-1/2 left-3 h-4 w-4 -translate-y-1/2 text-slate-400" />
            <input
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="筛选当前目录..."
              className="w-full rounded-xl border border-slate-200 bg-slate-50 py-1.5 pr-3 pl-9 text-sm outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-800"
            />
          </div>
          <button
            type="button"
            onClick={() => {
              loadFiles();
              loadRoots();
            }}
            title="刷新"
            className="rounded-xl border border-slate-200 p-2 text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
          >
            <RefreshCw className={`h-4 w-4 ${loading ? 'animate-spin' : ''}`} />
          </button>
        </div>
      </div>

      {/* Breadcrumbs & Batch Actions */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-1 text-sm">
          <button
            type="button"
            onClick={() => setCurPath('')}
            className="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-slate-600 hover:bg-slate-200/70 dark:text-slate-300 dark:hover:bg-slate-800"
          >
            <Home className="h-4 w-4" />
            根目录
          </button>
          {breadcrumbs.map((seg, i) => {
            const target = breadcrumbs.slice(0, i + 1).join('/');
            return (
              <React.Fragment key={target}>
                <ChevronRight className="h-4 w-4 text-slate-400" />
                <button
                  type="button"
                  onClick={() => setCurPath(target)}
                  className="max-w-[180px] truncate rounded-lg px-2 py-1 font-medium text-slate-700 hover:bg-slate-200/70 dark:text-slate-200 dark:hover:bg-slate-800"
                >
                  {seg}
                </button>
              </React.Fragment>
            );
          })}
        </div>

        {selected.size > 0 && (
          <div className="flex flex-wrap items-center gap-2 rounded-xl bg-indigo-50 px-3 py-1.5 text-xs font-medium text-indigo-800 dark:bg-indigo-950/60 dark:text-indigo-200">
            <span>已选 {selected.size} 项</span>
            <button
              type="button"
              onClick={() => setTgModal({ open: true, paths: Array.from(selected) })}
              className="inline-flex items-center gap-1 rounded-lg bg-sky-600 px-2.5 py-1 text-white shadow-xs hover:bg-sky-500"
            >
              <Send className="h-3.5 w-3.5" />
              推送到 TG
            </button>
            <button
              type="button"
              onClick={() => setCloudModal({ open: true, paths: Array.from(selected) })}
              className="inline-flex items-center gap-1 rounded-lg bg-indigo-600 px-2.5 py-1 text-white shadow-xs hover:bg-indigo-500"
            >
              <CloudUpload className="h-3.5 w-3.5" />
              转存到 OpenList
            </button>
            <button
              type="button"
              onClick={() => api.downloadZip(activeRoot, Array.from(selected))}
              className="inline-flex items-center gap-1 rounded-lg bg-white px-2.5 py-1 text-slate-700 shadow-xs hover:bg-slate-50 dark:bg-slate-800 dark:text-slate-200"
            >
              <Archive className="h-3.5 w-3.5" />
              打包下载
            </button>
            <button
              type="button"
              onClick={() => {
                setMovePaths(Array.from(selected));
                setMoveTargetDir(curPath);
                setMoveOpen(true);
              }}
              className="inline-flex items-center gap-1 rounded-lg bg-white px-2.5 py-1 text-slate-700 shadow-xs hover:bg-slate-50 dark:bg-slate-800 dark:text-slate-200"
            >
              <FolderInput className="h-3.5 w-3.5" />
              移动
            </button>
            <button
              type="button"
              onClick={() => handleDelete(Array.from(selected))}
              className="inline-flex items-center gap-1 rounded-lg bg-rose-600 px-2.5 py-1 text-white hover:bg-rose-500"
            >
              <Trash2 className="h-3.5 w-3.5" />
              删除
            </button>
          </div>
        )}
      </div>

      {error && (
        <div className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-700 dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-300">
          {error}
        </div>
      )}

      {/* File Table */}
      <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900">
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-slate-200 bg-slate-50/80 text-xs font-medium text-slate-500 dark:border-slate-800 dark:bg-slate-800/50 dark:text-slate-400">
              <tr>
                <th className="w-10 px-4 py-3">
                  <input
                    type="checkbox"
                    checked={entries.length > 0 && selected.size === entries.length}
                    onChange={toggleSelectAll}
                    className="h-4 w-4 rounded border-slate-300"
                  />
                </th>
                <th className="px-3 py-3">
                  <button
                    type="button"
                    onClick={() => {
                      setSortBy('name');
                      setOrder((o) => (sortBy === 'name' && o === 'asc' ? 'desc' : 'asc'));
                    }}
                    className="hover:text-slate-900 dark:hover:text-white"
                  >
                    名称 {sortBy === 'name' ? (order === 'asc' ? '↑' : '↓') : ''}
                  </button>
                </th>
                <th className="hidden w-28 px-3 py-3 sm:table-cell">
                  <button
                    type="button"
                    onClick={() => {
                      setSortBy('size');
                      setOrder((o) => (sortBy === 'size' && o === 'desc' ? 'asc' : 'desc'));
                    }}
                    className="hover:text-slate-900 dark:hover:text-white"
                  >
                    大小 {sortBy === 'size' ? (order === 'asc' ? '↑' : '↓') : ''}
                  </button>
                </th>
                <th className="hidden w-40 px-3 py-3 md:table-cell">
                  <button
                    type="button"
                    onClick={() => {
                      setSortBy('mtime');
                      setOrder((o) => (sortBy === 'mtime' && o === 'desc' ? 'asc' : 'desc'));
                    }}
                    className="hover:text-slate-900 dark:hover:text-white"
                  >
                    修改时间 {sortBy === 'mtime' ? (order === 'asc' ? '↑' : '↓') : ''}
                  </button>
                </th>
                <th className="w-40 px-4 py-3 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100 dark:divide-slate-800/80">
              {entries.length === 0 ? (
                <tr>
                  <td colSpan={5} className="px-6 py-16 text-center text-sm text-slate-400">
                    {loading ? '正在加载...' : '当前目录为空，可直接拖拽大文件或整个文件夹到此处上传'}
                  </td>
                </tr>
              ) : (
                entries.map((entry) => (
                  <tr
                    key={entry.path}
                    className="group transition hover:bg-slate-50/80 dark:hover:bg-slate-800/40"
                  >
                    <td className="px-4 py-3">
                      <input
                        type="checkbox"
                        checked={selected.has(entry.path)}
                        onChange={() => toggleSelect(entry.path)}
                        className="h-4 w-4 rounded border-slate-300"
                      />
                    </td>
                    <td className="max-w-xs px-3 py-3 sm:max-w-md">
                      {entry.is_dir ? (
                        <button
                          type="button"
                          onClick={() => setCurPath(entry.path)}
                          className="flex items-center gap-2.5 text-left font-medium text-slate-900 hover:text-indigo-600 dark:text-slate-100 dark:hover:text-indigo-400"
                        >
                          <Folder className="h-4 w-4 shrink-0 text-amber-500" />
                          <span className="truncate">{entry.name}</span>
                        </button>
                      ) : (
                        <button
                          type="button"
                          onClick={() => setPreviewItem({ rootId: activeRoot, path: entry.path, name: entry.name })}
                          className="flex max-w-full items-center gap-2.5 text-left text-slate-800 hover:text-indigo-600 dark:text-slate-200 dark:hover:text-indigo-400"
                          title="点击在线预览"
                        >
                          {renderFileTypeIcon(entry.name)}
                          <span className="truncate">{entry.name}</span>
                        </button>
                      )}
                    </td>
                    <td className="hidden px-3 py-3 text-xs text-slate-500 tabular-nums sm:table-cell dark:text-slate-400">
                      {entry.is_dir ? '--' : formatBytes(entry.size)}
                    </td>
                    <td className="hidden px-3 py-3 text-xs text-slate-500 tabular-nums md:table-cell dark:text-slate-400">
                      {formatTime(entry.mtime)}
                    </td>
                    <td className="px-4 py-3 text-right">
                      <div className="inline-flex items-center gap-1">
                        {!entry.is_dir && (
                          <button
                            type="button"
                            onClick={() => setPreviewItem({ rootId: activeRoot, path: entry.path, name: entry.name })}
                            title="在线预览"
                            className="rounded-lg p-1.5 text-slate-500 hover:bg-indigo-50 hover:text-indigo-600 dark:hover:bg-indigo-950/50 dark:hover:text-indigo-400"
                          >
                            <Eye className="h-4 w-4" />
                          </button>
                        )}
                        {entry.is_dir ? (
                          <button
                            type="button"
                            onClick={() => api.downloadZip(activeRoot, [entry.path], `${entry.name}.zip`)}
                            title="流式 ZIP 下载文件夹"
                            className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-200/70 hover:text-slate-900 dark:hover:bg-slate-700 dark:hover:text-white"
                          >
                            <Archive className="h-4 w-4" />
                          </button>
                        ) : (
                          <a
                            href={api.downloadUrl(activeRoot, entry.path)}
                            download={entry.name}
                            title="断点下载"
                            className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-200/70 hover:text-slate-900 dark:hover:bg-slate-700 dark:hover:text-white"
                          >
                            <Download className="h-4 w-4" />
                          </a>
                        )}
                        <button
                          type="button"
                          onClick={() => setTgModal({ open: true, paths: [entry.path] })}
                          title="推送到 Telegram 群组"
                          className="rounded-lg p-1.5 text-slate-500 hover:bg-sky-50 hover:text-sky-600 dark:hover:bg-sky-950/50 dark:hover:text-sky-400"
                        >
                          <Send className="h-4 w-4" />
                        </button>
                        <button
                          type="button"
                          onClick={() => setCloudModal({ open: true, paths: [entry.path] })}
                          title="转存到 OpenList 云盘"
                          className="rounded-lg p-1.5 text-slate-500 hover:bg-indigo-50 hover:text-indigo-600 dark:hover:bg-indigo-950/50 dark:hover:text-indigo-400"
                        >
                          <CloudUpload className="h-4 w-4" />
                        </button>
                        <button
                          type="button"
                          onClick={() =>
                            setLinkModal({
                              open: true,
                              relPath: entry.path,
                              isDir: entry.is_dir,
                              defaultType: 'share',
                            })
                          }
                          title="分享/收集链接"
                          className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-200/70 hover:text-indigo-600 dark:hover:bg-slate-700 dark:hover:text-indigo-400"
                        >
                          <Link2 className="h-4 w-4" />
                        </button>
                        <button
                          type="button"
                          onClick={() => {
                            setRenameTarget(entry);
                            setRenameVal(entry.name);
                          }}
                          title="重命名"
                          className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-200/70 hover:text-slate-900 dark:hover:bg-slate-700 dark:hover:text-white"
                        >
                          <Edit3 className="h-4 w-4" />
                        </button>
                        <button
                          type="button"
                          onClick={() => handleDelete([entry.path])}
                          title="删除"
                          className="rounded-lg p-1.5 text-slate-500 hover:bg-rose-50 hover:text-rose-600 dark:hover:bg-rose-950/50 dark:hover:text-rose-400"
                        >
                          <Trash2 className="h-4 w-4" />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>

      {/* Mkdir Modal */}
      <Modal open={mkdirOpen} onClose={() => setMkdirOpen(false)} title="新建文件夹">
        <form onSubmit={handleMkdir} className="space-y-4">
          <input
            autoFocus
            value={newFolderName}
            onChange={(e) => setNewFolderName(e.target.value)}
            placeholder="输入文件夹名称（支持 a/b 多级路径）"
            className="w-full rounded-xl border border-slate-200 bg-white px-3.5 py-2.5 text-sm outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-800"
          />
          <div className="flex justify-end gap-2">
            <button
              type="button"
              onClick={() => setMkdirOpen(false)}
              className="rounded-xl px-4 py-2 text-sm text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
            >
              取消
            </button>
            <button
              type="submit"
              className="rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-500"
            >
              创建
            </button>
          </div>
        </form>
      </Modal>

      {/* Rename Modal */}
      <Modal open={Boolean(renameTarget)} onClose={() => setRenameTarget(null)} title="重命名">
        <form onSubmit={handleRename} className="space-y-4">
          <input
            autoFocus
            value={renameVal}
            onChange={(e) => setRenameVal(e.target.value)}
            className="w-full rounded-xl border border-slate-200 bg-white px-3.5 py-2.5 text-sm outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-800"
          />
          <div className="flex justify-end gap-2">
            <button
              type="button"
              onClick={() => setRenameTarget(null)}
              className="rounded-xl px-4 py-2 text-sm text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
            >
              取消
            </button>
            <button
              type="submit"
              className="rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-500"
            >
              保存
            </button>
          </div>
        </form>
      </Modal>

      {/* Move Modal */}
      <Modal open={moveOpen} onClose={() => setMoveOpen(false)} title={`移动 ${movePaths.length} 项`}>
        <form onSubmit={handleMove} className="space-y-4">
          <label className="block space-y-1.5">
            <span className="text-xs text-slate-500">目标目录相对路径（留空表示根目录）</span>
            <input
              autoFocus
              value={moveTargetDir}
              onChange={(e) => setMoveTargetDir(e.target.value)}
              placeholder="例如 Movies/2026"
              className="w-full rounded-xl border border-slate-200 bg-white px-3.5 py-2.5 font-mono text-sm outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-800"
            />
          </label>
          <div className="flex justify-end gap-2">
            <button
              type="button"
              onClick={() => setMoveOpen(false)}
              className="rounded-xl px-4 py-2 text-sm text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
            >
              取消
            </button>
            <button
              type="submit"
              className="rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-500"
            >
              确认移动
            </button>
          </div>
        </form>
      </Modal>

      {/* Create Share / Collect Link Modal */}
      <CreateLinkModal
        open={linkModal.open}
        onClose={() => setLinkModal((prev) => ({ ...prev, open: false }))}
        rootId={activeRoot}
        relPath={linkModal.relPath}
        isDir={linkModal.isDir}
        defaultType={linkModal.defaultType}
      />

      {/* Manual OpenList Cloud Transfer Modal */}
      <OpenListTransferModal
        open={cloudModal.open}
        onClose={() => setCloudModal({ open: false, paths: [] })}
        rootId={activeRoot}
        paths={cloudModal.paths}
        onSubmitted={() => {
          setSelected(new Set());
          onOpenCloudTransfers?.();
        }}
      />

      {/* Manual Telegram Group Push Modal */}
      <TgPushModal
        open={tgModal.open}
        onClose={() => setTgModal({ open: false, paths: [] })}
        rootId={activeRoot}
        paths={tgModal.paths}
        onSubmitted={() => {
          setSelected(new Set());
          onOpenTGTransfers?.();
        }}
      />

      {/* Online File Preview Modal */}
      <FilePreviewModal
        open={Boolean(previewItem)}
        item={previewItem}
        siblings={entries
          .filter((e) => !e.is_dir)
          .map((e) => ({ rootId: activeRoot, path: e.path, name: e.name }))}
        onSelectItem={setPreviewItem}
        onClose={() => setPreviewItem(null)}
        onPushTG={(rid, p) => {
          setPreviewItem(null);
          if (rid === activeRoot) setTgModal({ open: true, paths: [p] });
        }}
        onTransferCloud={(rid, p) => {
          setPreviewItem(null);
          if (rid === activeRoot) setCloudModal({ open: true, paths: [p] });
        }}
      />
    </div>
  );
};
