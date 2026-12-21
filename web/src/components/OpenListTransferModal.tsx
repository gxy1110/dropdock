import React, { useEffect, useMemo, useState } from 'react';
import { CloudUpload, FolderSearch, Info } from 'lucide-react';
import { OpenListProfile, api } from '../lib/api';
import { Modal } from './Modal';
import { OpenListBrowserModal } from './OpenListBrowserModal';

interface Props {
  open: boolean;
  onClose: () => void;
  rootId: string;
  paths: string[];
  onSubmitted?: (count: number) => void;
}

export const OpenListTransferModal: React.FC<Props> = ({ open, onClose, rootId, paths, onSubmitted }) => {
  const [profiles, setProfiles] = useState<OpenListProfile[]>([]);
  const [loadingProfiles, setLoadingProfiles] = useState(false);
  const [profileId, setProfileId] = useState('');
  const [remoteDir, setRemoteDir] = useState('/');
  const [preserveSubdir, setPreserveSubdir] = useState(false);
  const [transferMode, setTransferMode] = useState<'auto' | 'copy' | 'put'>('auto');
  const [conflictPolicy, setConflictPolicy] = useState<'skip' | 'overwrite' | 'rename'>('skip');
  const [localAction, setLocalAction] = useState<'keep' | 'trash' | 'delete'>('keep');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const [browserOpen, setBrowserOpen] = useState(false);

  useEffect(() => {
    if (!open) return;
    setError('');
    setLoadingProfiles(true);
    api
      .listOpenListProfiles()
      .then((res) => {
        const list = (res.profiles || []).filter((p) => p.enabled);
        setProfiles(list);
        if (list.length > 0) {
          const first = list[0];
          setProfileId(first.id);
          setRemoteDir(first.default_target_dir || '/');
          setTransferMode(first.default_transfer_mode || 'auto');
          setConflictPolicy(first.default_conflict_policy || 'skip');
          setLocalAction(first.default_local_action || 'keep');
        }
      })
      .catch((err) => setError(err instanceof Error ? err.message : '加载 OpenList 实例失败'))
      .finally(() => setLoadingProfiles(false));
  }, [open]);

  const activeProfile = useMemo(() => profiles.find((p) => p.id === profileId) || null, [profiles, profileId]);
  const matchedMapping = useMemo(
    () => activeProfile?.path_mappings?.find((m) => m.root_id === rootId && m.openlist_mount_path),
    [activeProfile, rootId],
  );

  const handleProfileChange = (id: string) => {
    setProfileId(id);
    const p = profiles.find((x) => x.id === id);
    if (p) {
      setRemoteDir(p.default_target_dir || '/');
      setTransferMode(p.default_transfer_mode || 'auto');
      setConflictPolicy(p.default_conflict_policy || 'skip');
      setLocalAction(p.default_local_action || 'keep');
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!profileId || !paths.length) return;
    setSubmitting(true);
    setError('');
    try {
      const res = await api.createOpenListJobs({
        profile_id: profileId,
        root_id: rootId,
        paths,
        remote_dir: remoteDir.trim() || '/',
        preserve_subdir: preserveSubdir,
        transfer_mode: transferMode,
        conflict_policy: conflictPolicy,
        local_action: localAction,
      });
      onClose();
      onSubmitted?.(res.count);
    } catch (err) {
      setError(err instanceof Error ? err.message : '提交转存任务失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <>
      <Modal open={open} onClose={onClose} title={`转存到 OpenList 云盘（已选 ${paths.length} 项）`}>
        {loadingProfiles ? (
          <div className="py-8 text-center text-xs text-slate-400">正在加载 OpenList 实例...</div>
        ) : profiles.length === 0 ? (
          <div className="space-y-3 py-4 text-center">
            <p className="text-sm text-slate-600 dark:text-slate-300">尚未配置已启用的 OpenList 实例</p>
            <p className="text-xs text-slate-400">请先前往「设置 → OpenList 云盘」添加实例并测试连接。</p>
          </div>
        ) : (
          <form onSubmit={handleSubmit} className="space-y-4">
            <label className="block space-y-1">
              <span className="text-xs font-medium text-slate-500">选择 OpenList 实例</span>
              <select
                value={profileId}
                onChange={(e) => handleProfileChange(e.target.value)}
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
              >
                {profiles.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name} ({p.base_url})
                  </option>
                ))}
              </select>
            </label>

            {activeProfile && (
              <div className="flex items-start gap-2 rounded-xl border border-indigo-200/70 bg-indigo-50/50 px-3 py-2 text-xs text-indigo-800 dark:border-indigo-900/60 dark:bg-indigo-950/30 dark:text-indigo-200">
                <Info className="mt-0.5 h-3.5 w-3.5 shrink-0" />
                <span>
                  {matchedMapping
                    ? `根目录 [${rootId}] 已映射到 OpenList「${matchedMapping.openlist_mount_path}」，自动模式将优先走 /api/fs/copy 零流量复制上传，并自动执行源缓存刷新与同文件跳过。`
                    : `根目录 [${rootId}] 未配置本地挂载映射，自动模式将走 PUT /api/fs/put 流式 API 上传，并自动执行同文件判重跳过。`}
                </span>
              </div>
            )}

            <div className="space-y-1.5">
              <span className="text-xs font-medium text-slate-500">云盘目标目录</span>
              <div className="flex gap-2">
                <input
                  value={remoteDir}
                  onChange={(e) => setRemoteDir(e.target.value)}
                  placeholder="/阿里云盘/中转"
                  className="flex-1 rounded-xl border border-slate-200 bg-white px-3 py-2 font-mono text-sm outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-800"
                />
                <button
                  type="button"
                  onClick={() => setBrowserOpen(true)}
                  className="inline-flex shrink-0 items-center gap-1 rounded-xl border border-slate-200 px-3 py-2 text-xs font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-200 dark:hover:bg-slate-800"
                >
                  <FolderSearch className="h-3.5 w-3.5" />
                  浏览目录
                </button>
              </div>
              {activeProfile && activeProfile.target_presets.length > 0 && (
                <div className="flex flex-wrap gap-1.5 pt-1">
                  {activeProfile.target_presets.map((pr) => (
                    <button
                      key={`${pr.name}-${pr.path}`}
                      type="button"
                      onClick={() => setRemoteDir(pr.path)}
                      className={`rounded-lg px-2 py-0.5 text-[11px] font-medium transition ${
                        remoteDir === pr.path
                          ? 'bg-indigo-600 text-white'
                          : 'bg-slate-100 text-slate-600 hover:bg-slate-200 dark:bg-slate-800 dark:text-slate-300'
                      }`}
                    >
                      {pr.name || pr.path}
                    </button>
                  ))}
                </div>
              )}
            </div>

            <div className="grid gap-3 sm:grid-cols-3">
              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">传输方式</span>
                <select
                  value={transferMode}
                  onChange={(e) => setTransferMode(e.target.value as 'auto' | 'copy' | 'put')}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-2 text-xs dark:border-slate-700 dark:bg-slate-800"
                >
                  <option value="auto">智能自动（优先 Copy）</option>
                  <option value="copy">强制 /api/fs/copy 复制</option>
                  <option value="put">强制 PUT 流式上传</option>
                </select>
              </label>

              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">同名不同文件策略</span>
                <select
                  value={conflictPolicy}
                  onChange={(e) => setConflictPolicy(e.target.value as 'skip' | 'overwrite' | 'rename')}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-2 text-xs dark:border-slate-700 dark:bg-slate-800"
                >
                  <option value="skip">跳过（同文件默认必跳过）</option>
                  <option value="overwrite">覆盖云端旧文件</option>
                  <option value="rename">自动重命名保留两份</option>
                </select>
              </label>

              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">转存成功后本地文件</span>
                <select
                  value={localAction}
                  onChange={(e) => setLocalAction(e.target.value as 'keep' | 'trash' | 'delete')}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-2 text-xs dark:border-slate-700 dark:bg-slate-800"
                >
                  <option value="keep">保留本地源文件</option>
                  <option value="trash">移入回收站（安全）</option>
                  <option value="delete">彻底删除本地源文件</option>
                </select>
              </label>
            </div>

            <label className="flex cursor-pointer items-center gap-2 text-xs text-slate-600 dark:text-slate-300">
              <input
                type="checkbox"
                checked={preserveSubdir}
                onChange={(e) => setPreserveSubdir(e.target.checked)}
                className="h-4 w-4 rounded text-indigo-600"
              />
              保留本地相对子目录层级（文件夹转存时始终保留内部结构）
            </label>

            {error && (
              <div className="rounded-xl border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-700 dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-300">
                {error}
              </div>
            )}

            <div className="flex justify-end gap-2 pt-1">
              <button
                type="button"
                onClick={onClose}
                className="rounded-xl px-4 py-2 text-xs font-medium text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
              >
                取消
              </button>
              <button
                type="submit"
                disabled={submitting}
                className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-4 py-2 text-xs font-medium text-white hover:bg-indigo-500 disabled:opacity-50"
              >
                <CloudUpload className="h-3.5 w-3.5" />
                {submitting ? '加入转存队列...' : '开始转存到 OpenList'}
              </button>
            </div>
          </form>
        )}
      </Modal>

      {activeProfile && (
        <OpenListBrowserModal
          open={browserOpen}
          onClose={() => setBrowserOpen(false)}
          profileId={activeProfile.id}
          profileName={activeProfile.name}
          initialPath={remoteDir}
          onSelect={setRemoteDir}
        />
      )}
    </>
  );
};
