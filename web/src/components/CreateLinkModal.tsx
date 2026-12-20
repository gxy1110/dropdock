import React, { useRef, useState } from 'react';
import { Check, Copy, Link2 } from 'lucide-react';
import { api, getApiBaseUrl, ShareLinkItem } from '../lib/api';
import { copyText } from '../lib/clipboard';
import { Modal } from './Modal';

interface Props {
  open: boolean;
  onClose: () => void;
  rootId: string;
  relPath: string;
  isDir: boolean;
  defaultType: 'collect' | 'share';
  onCreated?: (link: ShareLinkItem) => void;
}

export const CreateLinkModal: React.FC<Props> = ({
  open,
  onClose,
  rootId,
  relPath,
  isDir,
  defaultType,
  onCreated,
}) => {
  const [type, setType] = useState<'collect' | 'share'>(isDir ? defaultType : 'share');
  const [password, setPassword] = useState('');
  const [allowList, setAllowList] = useState(false);
  const [expiresHours, setExpiresHours] = useState('168'); // 7 days
  const [maxFileMB, setMaxFileMB] = useState('');
  const [maxTotalGB, setMaxTotalGB] = useState('');
  const [maxDownloads, setMaxDownloads] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const [created, setCreated] = useState<ShareLinkItem | null>(null);
  const [copyState, setCopyState] = useState<'idle' | 'copied' | 'fallback'>('idle');
  const urlInputRef = useRef<HTMLInputElement>(null);

  const resetAndClose = () => {
    setCreated(null);
    setError('');
    setPassword('');
    setAllowList(false);
    setCopyState('idle');
    onClose();
  };

  const linkOrigin = getApiBaseUrl() || window.location.origin;
  const fullUrl = created
    ? `${linkOrigin}/${created.type === 'collect' ? 'c' : 's'}/${created.code}`
    : '';

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setSubmitting(true);
    setError('');
    try {
      const link = await api.createLink({
        type: isDir ? type : 'share',
        root_id: rootId,
        rel_path: relPath,
        password: password.trim() || undefined,
        allow_list: type === 'collect' ? allowList : false,
        max_file_size: maxFileMB ? Math.round(Number(maxFileMB) * 1024 * 1024) : 0,
        max_total_size: maxTotalGB ? Math.round(Number(maxTotalGB) * 1024 * 1024 * 1024) : 0,
        max_downloads: maxDownloads ? Math.round(Number(maxDownloads)) : 0,
        expires_in_hours: expiresHours ? Math.round(Number(expiresHours)) : 0,
      });
      setCreated(link);
      onCreated?.(link);
    } catch (err) {
      setError(err instanceof Error ? err.message : '创建链接失败');
    } finally {
      setSubmitting(false);
    }
  };

  const handleCopy = async () => {
    if (!fullUrl) return;
    const text = password.trim() ? `${fullUrl}\n提取码: ${password.trim()}` : fullUrl;
    const ok = await copyText(text);
    if (ok) {
      setCopyState('copied');
      setTimeout(() => setCopyState('idle'), 2000);
    } else {
      urlInputRef.current?.focus();
      urlInputRef.current?.select();
      setCopyState('fallback');
    }
  };

  return (
    <Modal open={open} onClose={resetAndClose} title={created ? '链接已生成' : '创建临时链接'}>
      {created ? (
        <div className="space-y-4">
          <div className="rounded-xl border border-emerald-200 bg-emerald-50 p-3.5 text-sm text-emerald-800 dark:border-emerald-900/60 dark:bg-emerald-950/40 dark:text-emerald-300">
            {created.type === 'collect'
              ? '访客可通过此链接进行断点续传大文件上传' + (created.allow_list ? '（允许查看目录内容）' : '（盲盒模式：不可见目录已有文件）')
              : '访客可通过此链接断点下载或打包下载'}
          </div>
          <div className="space-y-1.5">
            <label className="text-xs font-medium text-slate-500 dark:text-slate-400">访问地址</label>
            <div className="flex items-center gap-2">
              <input
                ref={urlInputRef}
                readOnly
                value={fullUrl}
                onFocus={(e) => e.currentTarget.select()}
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm font-mono text-slate-800 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-100"
              />
              <button
                type="button"
                onClick={handleCopy}
                className="inline-flex shrink-0 items-center gap-1.5 rounded-xl bg-indigo-600 px-3.5 py-2 text-sm font-medium text-white transition hover:bg-indigo-500"
              >
                {copyState === 'copied' ? <Check className="h-4 w-4" /> : <Copy className="h-4 w-4" />}
                {copyState === 'copied' ? '已复制' : '复制'}
              </button>
            </div>
            {copyState === 'fallback' && (
              <p className="text-xs text-amber-600 dark:text-amber-400">
                当前浏览器限制自动写入剪贴板，已为你全选链接，请按 Ctrl+C 复制
              </p>
            )}
          </div>
          {password.trim() && (
            <p className="text-xs text-slate-500 dark:text-slate-400">
              提取码：<span className="font-mono font-semibold text-slate-800 dark:text-slate-200">{password.trim()}</span>
            </p>
          )}
          <div className="flex justify-end pt-2">
            <button
              type="button"
              onClick={resetAndClose}
              className="rounded-xl bg-slate-100 px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-200 dark:bg-slate-800 dark:text-slate-200 dark:hover:bg-slate-700"
            >
              完成
            </button>
          </div>
        </div>
      ) : (
        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="rounded-xl bg-slate-50 px-3.5 py-2.5 text-xs text-slate-600 dark:bg-slate-800/70 dark:text-slate-300">
            目标路径：<span className="font-mono font-medium">/{rootId}/{relPath}</span>
          </div>

          {isDir && (
            <div className="grid grid-cols-2 gap-2 rounded-xl bg-slate-100 p-1 dark:bg-slate-800">
              <button
                type="button"
                onClick={() => setType('collect')}
                className={`rounded-lg py-1.5 text-sm font-medium transition ${
                  type === 'collect'
                    ? 'bg-white text-indigo-600 shadow-xs dark:bg-slate-700 dark:text-indigo-300'
                    : 'text-slate-600 dark:text-slate-400'
                }`}
              >
                文件收集（上传）
              </button>
              <button
                type="button"
                onClick={() => setType('share')}
                className={`rounded-lg py-1.5 text-sm font-medium transition ${
                  type === 'share'
                    ? 'bg-white text-indigo-600 shadow-xs dark:bg-slate-700 dark:text-indigo-300'
                    : 'text-slate-600 dark:text-slate-400'
                }`}
              >
                文件分享（下载）
              </button>
            </div>
          )}

          <div className="grid grid-cols-2 gap-3">
            <label className="block space-y-1">
              <span className="text-xs font-medium text-slate-600 dark:text-slate-300">提取码（可选）</span>
              <input
                type="text"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="留空免密访问"
                className="w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-800"
              />
            </label>
            <label className="block space-y-1">
              <span className="text-xs font-medium text-slate-600 dark:text-slate-300">有效期（小时，0=永久）</span>
              <input
                type="number"
                min={0}
                value={expiresHours}
                onChange={(e) => setExpiresHours(e.target.value)}
                className="w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-800"
              />
            </label>
          </div>

          {type === 'collect' ? (
            <>
              <div className="grid grid-cols-2 gap-3">
                <label className="block space-y-1">
                  <span className="text-xs font-medium text-slate-600 dark:text-slate-300">单文件上限 (MB，留空不限)</span>
                  <input
                    type="number"
                    min={0}
                    value={maxFileMB}
                    onChange={(e) => setMaxFileMB(e.target.value)}
                    placeholder="不限"
                    className="w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-800"
                  />
                </label>
                <label className="block space-y-1">
                  <span className="text-xs font-medium text-slate-600 dark:text-slate-300">总容量上限 (GB，留空不限)</span>
                  <input
                    type="number"
                    min={0}
                    step="0.5"
                    value={maxTotalGB}
                    onChange={(e) => setMaxTotalGB(e.target.value)}
                    placeholder="不限"
                    className="w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-800"
                  />
                </label>
              </div>
              <label className="flex cursor-pointer items-center gap-2.5 rounded-xl border border-slate-200 px-3.5 py-2.5 dark:border-slate-700">
                <input
                  type="checkbox"
                  checked={allowList}
                  onChange={(e) => setAllowList(e.target.checked)}
                  className="h-4 w-4 rounded border-slate-300 text-indigo-600"
                />
                <span className="text-xs text-slate-600 dark:text-slate-300">
                  允许访客查看目录内已有文件（默认关闭，盲盒只传不可看）
                </span>
              </label>
            </>
          ) : (
            <label className="block space-y-1">
              <span className="text-xs font-medium text-slate-600 dark:text-slate-300">最大下载次数（留空不限）</span>
              <input
                type="number"
                min={0}
                value={maxDownloads}
                onChange={(e) => setMaxDownloads(e.target.value)}
                placeholder="不限"
                className="w-full rounded-xl border border-slate-200 bg-white px-3 py-2 text-sm outline-none focus:border-indigo-500 dark:border-slate-700 dark:bg-slate-800"
              />
            </label>
          )}

          {error && <p className="text-xs text-rose-600 dark:text-rose-400">{error}</p>}

          <div className="flex justify-end gap-2 pt-2">
            <button
              type="button"
              onClick={resetAndClose}
              className="rounded-xl px-4 py-2 text-sm font-medium text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={submitting}
              className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white transition hover:bg-indigo-500 disabled:opacity-50"
            >
              <Link2 className="h-4 w-4" />
              {submitting ? '生成中...' : '生成链接'}
            </button>
          </div>
        </form>
      )}
    </Modal>
  );
};
