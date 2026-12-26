import React, { useEffect, useState } from 'react';
import { Send } from 'lucide-react';
import { TGProfile, api } from '../lib/api';
import { Modal } from './Modal';

interface Props {
  open: boolean;
  onClose: () => void;
  rootId: string;
  paths: string[];
  onSubmitted?: (count: number) => void;
}

export const TgPushModal: React.FC<Props> = ({ open, onClose, rootId, paths, onSubmitted }) => {
  const [profiles, setProfiles] = useState<TGProfile[]>([]);
  const [profileId, setProfileId] = useState('');
  const [threadId, setThreadId] = useState('');
  const [caption, setCaption] = useState('');
  const [localAction, setLocalAction] = useState<'keep' | 'trash' | 'delete'>('keep');
  const [forcePush, setForcePush] = useState(false);
  const [loading, setLoading] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open) return;
    setError('');
    setCaption('');
    setForcePush(false);
    setLoading(true);
    api
      .listTGProfiles()
      .then((res) => {
        const list = (res.profiles || []).filter((p) => p.enabled);
        setProfiles(list);
        const def = list.find((p) => p.is_default) || list[0];
        if (def) {
          setProfileId(def.id);
          setThreadId(def.message_thread_id ? String(def.message_thread_id) : '');
          setLocalAction(def.default_local_action || 'keep');
        }
      })
      .catch((e) => setError(e instanceof Error ? e.message : '加载 Telegram 配置失败'))
      .finally(() => setLoading(false));
  }, [open]);

  const activeProf = profiles.find((p) => p.id === profileId) || null;

  const handleProfileChange = (nextId: string) => {
    setProfileId(nextId);
    const p = profiles.find((x) => x.id === nextId);
    if (p) {
      setThreadId(p.message_thread_id ? String(p.message_thread_id) : '');
      setLocalAction(p.default_local_action || 'keep');
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!profileId || !paths.length) return;
    setSubmitting(true);
    setError('');
    try {
      const tidNum = threadId.trim() ? Number(threadId.trim()) : 0;
      const res = await api.createTGJobs({
        profile_id: profileId,
        root_id: rootId,
        paths,
        message_thread_id: Number.isFinite(tidNum) ? tidNum : undefined,
        caption: caption.trim() || undefined,
        local_action: localAction,
        force_push: forcePush,
      });
      onClose();
      onSubmitted?.(res.count);
    } catch (err) {
      setError(err instanceof Error ? err.message : '创建 Telegram 推送任务失败');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal open={open} onClose={onClose} title={`推送 ${paths.length} 项到 Telegram 群组`}>
      {loading ? (
        <div className="py-8 text-center text-sm text-slate-400">正在加载 Telegram 推送目标...</div>
      ) : profiles.length === 0 ? (
        <div className="space-y-3 py-4 text-sm text-slate-500">
          <p>尚未配置可用的 Telegram 推送目标。</p>
          <p className="text-xs text-slate-400">
            请先前往「设置 → Telegram 推送」添加 Bot Token、群组 Chat ID 与本地 Bot API 地址。
          </p>
        </div>
      ) : (
        <form onSubmit={handleSubmit} className="space-y-4">
          <label className="block space-y-1">
            <span className="text-xs font-medium text-slate-500">目标群组 / 频道配置</span>
            <select
              value={profileId}
              onChange={(e) => handleProfileChange(e.target.value)}
              className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
            >
              {profiles.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name} ({p.chat_id}
                  {p.message_thread_id ? ` · Topic #${p.message_thread_id}` : ''} ·{' '}
                  {p.local_path_enabled ? '--local 零拷贝' : `≤${p.max_segment_mb}MB`})
                </option>
              ))}
            </select>
          </label>

          {activeProf && (
            <div className="rounded-xl border border-sky-200/70 bg-sky-50/50 px-3 py-2 text-[11px] text-sky-800 dark:border-sky-900/60 dark:bg-sky-950/30 dark:text-sky-200">
              视频将自动按 <strong>{activeProf.transcode_mode === 'smart' ? '3 级智能转码' : activeProf.transcode_mode}</strong> 处理，每段强制补齐真实时长、旋转后宽高与封面图，单段上限{' '}
              <strong>{activeProf.max_segment_mb} MB</strong>。
            </div>
          )}

          <div className="grid gap-3 sm:grid-cols-2">
            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">Topic 话题 ID（可选覆盖，0 为主群）</span>
              <input
                value={threadId}
                onChange={(e) => setThreadId(e.target.value)}
                placeholder="例如 12"
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-sm dark:border-slate-700 dark:bg-slate-800"
              />
            </label>

            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">全部推送成功后的本地处置</span>
              <select
                value={localAction}
                onChange={(e) => setLocalAction(e.target.value as 'keep' | 'trash' | 'delete')}
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
              >
                <option value="keep">保留本地源文件</option>
                <option value="trash">移入同盘回收站 (.trash)</option>
                <option value="delete">彻底删除源文件</option>
              </select>
            </label>
          </div>

          <label className="block space-y-1">
            <span className="text-xs font-medium text-slate-500">
              自定义说明文案（留空使用模板，支持 {'{name}'} {'{stem}'} {'{rel_path}'} {'{size}'}）
            </span>
            <input
              value={caption}
              onChange={(e) => setCaption(e.target.value)}
              placeholder={activeProf?.caption_template || '{name}'}
              className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
            />
          </label>

          <label className="flex cursor-pointer items-center gap-2 text-xs text-slate-600 dark:text-slate-300">
            <input
              type="checkbox"
              checked={forcePush}
              onChange={(e) => setForcePush(e.target.checked)}
              className="h-4 w-4 rounded text-indigo-600"
            />
            忽略同群去重历史，强制重新推送
          </label>

          {error && <p className="text-xs text-rose-600">{error}</p>}

          <div className="flex justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={onClose}
              className="rounded-xl px-4 py-2 text-sm text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={submitting}
              className="inline-flex items-center gap-1.5 rounded-xl bg-sky-600 px-4 py-2 text-sm font-medium text-white hover:bg-sky-500 disabled:opacity-50"
            >
              <Send className="h-4 w-4" />
              {submitting ? '加入队列中...' : '立即推送到 TG'}
            </button>
          </div>
        </form>
      )}
    </Modal>
  );
};
