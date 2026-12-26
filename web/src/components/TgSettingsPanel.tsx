import React, { useCallback, useEffect, useState } from 'react';
import {
  CheckCircle2,
  Edit3,
  Plus,
  RefreshCw,
  Save,
  Send,
  ShieldAlert,
  Star,
  Trash2,
  Zap,
} from 'lucide-react';
import { AdvancedSettings, TGPathMapping, TGProfile, api } from '../lib/api';
import { Modal } from './Modal';

interface Props {
  adv: AdvancedSettings;
  onSaveAdv: (next: AdvancedSettings) => Promise<void>;
}

const emptyForm = (): Partial<TGProfile> => ({
  name: '',
  enabled: true,
  is_default: false,
  api_base: 'http://host.docker.internal:8081',
  bot_token: '',
  chat_id: '',
  message_thread_id: 0,
  local_path_enabled: true,
  local_path_maps: [
    { dropdock_prefix: '/data', botapi_prefix: '/data' },
    { dropdock_prefix: '/app/temp', botapi_prefix: '/app/temp' },
  ],
  max_segment_mb: 1800,
  transcode_mode: 'smart',
  image_dual_send: true,
  caption_template: '{name}',
  dedup_enabled: true,
  default_local_action: 'keep',
  silent_send: false,
});

export const TgSettingsPanel: React.FC<Props> = ({ adv, onSaveAdv }) => {
  const [profiles, setProfiles] = useState<TGProfile[]>([]);
  const [loading, setLoading] = useState(false);
  const [testingId, setTestingId] = useState('');
  const [msg, setMsg] = useState('');
  const [err, setErr] = useState('');

  // Modal editor
  const [editorOpen, setEditorOpen] = useState(false);
  const [editingId, setEditingId] = useState('');
  const [form, setForm] = useState<Partial<TGProfile>>(emptyForm());
  const [savingProf, setSavingProf] = useState(false);

  // Auto-push form state
  const [autoForm, setAutoForm] = useState<AdvancedSettings>(adv);
  const [savingAuto, setSavingAuto] = useState(false);

  useEffect(() => {
    setAutoForm(adv);
  }, [adv]);

  const loadProfiles = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.listTGProfiles();
      setProfiles(res.profiles || []);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadProfiles();
  }, [loadProfiles]);

  const openCreate = () => {
    setEditingId('');
    setForm({ ...emptyForm(), is_default: profiles.length === 0 });
    setEditorOpen(true);
  };

  const openEdit = (p: TGProfile) => {
    setEditingId(p.id);
    setForm({
      ...p,
      bot_token: '',
      local_path_maps: p.local_path_maps?.length ? p.local_path_maps : [],
    });
    setEditorOpen(true);
  };

  const handleSaveProfile = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingProf(true);
    setErr('');
    setMsg('');
    try {
      const payload = {
        ...form,
        local_path_maps: (form.local_path_maps || []).filter(
          (m) => m.dropdock_prefix.trim() && m.botapi_prefix.trim(),
        ),
      };
      if (editingId) {
        await api.updateTGProfile(editingId, payload);
        setMsg('Telegram 推送目标已更新');
      } else {
        await api.createTGProfile(payload);
        setMsg('已添加新的 Telegram 推送目标');
      }
      setEditorOpen(false);
      await loadProfiles();
    } catch (e) {
      setErr(e instanceof Error ? e.message : '保存失败');
    } finally {
      setSavingProf(false);
    }
  };

  const handleTest = async (id: string) => {
    setTestingId(id);
    setErr('');
    setMsg('');
    try {
      const res = await api.testTGProfile(id);
      setMsg(res.message);
      await loadProfiles();
    } catch (e) {
      setErr(e instanceof Error ? e.message : '连通性测试失败');
      await loadProfiles();
    } finally {
      setTestingId('');
    }
  };

  const handleDelete = async (p: TGProfile) => {
    if (!window.confirm(`确定删除 Telegram 推送目标「${p.name}」吗？`)) return;
    await api.deleteTGProfile(p.id);
    await loadProfiles();
  };

  const handleSaveAutoRules = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingAuto(true);
    setErr('');
    setMsg('');
    try {
      await onSaveAdv(autoForm);
      setMsg('Telegram 自动推送规则与并发转码设置已保存');
    } catch (e) {
      setErr(e instanceof Error ? e.message : '保存失败');
    } finally {
      setSavingAuto(false);
    }
  };

  const updateMapRow = (idx: number, patch: Partial<TGPathMapping>) => {
    const list = [...(form.local_path_maps || [])];
    list[idx] = { ...list[idx], ...patch };
    setForm({ ...form, local_path_maps: list });
  };

  return (
    <div className="space-y-6">
      {msg && (
        <div className="rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-2.5 text-xs text-emerald-700 dark:border-emerald-900 dark:bg-emerald-950/40 dark:text-emerald-300">
          {msg}
        </div>
      )}
      {err && (
        <div className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-2.5 text-xs text-rose-700 dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-300">
          {err}
        </div>
      )}

      {/* Profiles List */}
      <div className="space-y-4 rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-white">
              <Send className="h-4 w-4 text-sky-500" />
              Telegram 群组 / 频道 / Topic 推送目标（多配置）
            </h2>
            <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
              原生支持 Local Bot API (`--local` 2GB 零拷贝) 与官方 Bot API (≤50MB)，自动补齐视频封面/时长/旋转宽高并支持 3 级智能转码与 VBR 安全分段。
            </p>
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={loadProfiles}
              className="rounded-xl border border-slate-200 p-2 text-slate-500 hover:bg-slate-50 dark:border-slate-700 dark:hover:bg-slate-800"
            >
              <RefreshCw className={`h-4 w-4 ${loading ? 'animate-spin' : ''}`} />
            </button>
            <button
              type="button"
              onClick={openCreate}
              className="inline-flex items-center gap-1.5 rounded-xl bg-sky-600 px-3.5 py-2 text-xs font-medium text-white hover:bg-sky-500"
            >
              <Plus className="h-4 w-4" />
              添加 TG 推送目标
            </button>
          </div>
        </div>

        {profiles.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-200 py-10 text-center text-xs text-slate-400 dark:border-slate-800">
            暂未配置 Telegram 推送目标，点击右上角添加 Bot Token 与群组 Chat ID
          </div>
        ) : (
          <div className="space-y-3">
            {profiles.map((p) => (
              <div
                key={p.id}
                className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-200 p-4 dark:border-slate-800"
              >
                <div className="min-w-0 flex-1 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-sm font-semibold text-slate-900 dark:text-white">{p.name}</span>
                    {p.is_default && (
                      <span className="inline-flex items-center gap-0.5 rounded-full bg-amber-100 px-2 py-0.5 text-[10px] font-medium text-amber-700 dark:bg-amber-950 dark:text-amber-300">
                        <Star className="h-3 w-3" />
                        默认
                      </span>
                    )}
                    {!p.enabled && (
                      <span className="rounded-full bg-slate-100 px-2 py-0.5 text-[10px] text-slate-500 dark:bg-slate-800">
                        已禁用
                      </span>
                    )}
                    {p.last_status === 'ok' && (
                      <span className="inline-flex items-center gap-1 rounded-full bg-emerald-100 px-2 py-0.5 text-[10px] font-medium text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300">
                        <CheckCircle2 className="h-3 w-3" />
                        连通正常
                      </span>
                    )}
                    {p.last_status === 'error' && (
                      <span className="inline-flex items-center gap-1 rounded-full bg-rose-100 px-2 py-0.5 text-[10px] font-medium text-rose-700 dark:bg-rose-950 dark:text-rose-300">
                        <ShieldAlert className="h-3 w-3" />
                        连接异常
                      </span>
                    )}
                  </div>
                  <p className="truncate font-mono text-xs text-slate-500 dark:text-slate-400">
                    Chat: {p.chat_id}
                    {p.message_thread_id ? ` · Topic #${p.message_thread_id}` : ''} · API: {p.api_base} · Token:{' '}
                    {p.bot_token_mask || (p.has_bot_token ? '已保存' : '未配置')}
                  </p>
                  <p className="text-[11px] text-slate-400">
                    {p.local_path_enabled ? '--local 零拷贝' : '流式 Multipart'} · 单段上限 {p.max_segment_mb} MB · 转码：
                    {p.transcode_mode === 'smart'
                      ? '智能 3 级'
                      : p.transcode_mode === 'remux_only'
                        ? '仅无损换壳'
                        : '原样直传'}
                    {p.dedup_enabled ? ' · 同群去重' : ''}
                    {p.image_dual_send ? ' · 大图双发' : ''}
                  </p>
                  {p.last_error && <p className="text-xs text-rose-500">{p.last_error}</p>}
                </div>

                <div className="flex shrink-0 items-center gap-1.5">
                  <button
                    type="button"
                    disabled={testingId === p.id}
                    onClick={() => handleTest(p.id)}
                    className="inline-flex items-center gap-1 rounded-xl border border-sky-200 bg-sky-50 px-3 py-1.5 text-xs font-medium text-sky-700 hover:bg-sky-100 disabled:opacity-50 dark:border-sky-900 dark:bg-sky-950/50 dark:text-sky-300"
                  >
                    <Zap className="h-3.5 w-3.5" />
                    {testingId === p.id ? '测试中...' : '测试连通'}
                  </button>
                  <button
                    type="button"
                    onClick={() => openEdit(p)}
                    className="rounded-xl border border-slate-200 p-2 text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
                    title="编辑"
                  >
                    <Edit3 className="h-4 w-4" />
                  </button>
                  <button
                    type="button"
                    onClick={() => handleDelete(p)}
                    className="rounded-xl border border-slate-200 p-2 text-slate-500 hover:border-rose-200 hover:bg-rose-50 hover:text-rose-600 dark:border-slate-700"
                    title="删除"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Global Auto-Push & Transcode Concurrency */}
      <form
        onSubmit={handleSaveAutoRules}
        className="space-y-4 rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900"
      >
        <h2 className="text-sm font-semibold text-slate-900 dark:text-white">全局自动推送与转码并发控制</h2>

        <div className="grid gap-4 sm:grid-cols-2">
          {/* Upload Auto Push */}
          <div className="space-y-3 rounded-xl border border-slate-200 p-4 dark:border-slate-800">
            <label className="flex cursor-pointer items-center gap-2 text-sm font-medium text-slate-800 dark:text-slate-200">
              <input
                type="checkbox"
                checked={autoForm.auto_tg_upload}
                onChange={(e) => setAutoForm({ ...autoForm, auto_tg_upload: e.target.checked })}
                className="h-4 w-4 rounded text-sky-600"
              />
              分片上传完成后自动推送到 Telegram
            </label>
            <div className="grid gap-2.5 sm:grid-cols-2">
              <select
                value={autoForm.auto_tg_upload_profile_id}
                onChange={(e) => setAutoForm({ ...autoForm, auto_tg_upload_profile_id: e.target.value })}
                className="rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-800"
              >
                <option value="">使用默认 TG 目标</option>
                {profiles.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
              <select
                value={autoForm.auto_tg_upload_local_action}
                onChange={(e) =>
                  setAutoForm({
                    ...autoForm,
                    auto_tg_upload_local_action: e.target.value as 'keep' | 'trash' | 'delete',
                  })
                }
                className="rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-800"
              >
                <option value="keep">推完保留源文件</option>
                <option value="trash">推完移入回收站</option>
                <option value="delete">推完删除源文件</option>
              </select>
            </div>
          </div>

          {/* Download Auto Push */}
          <div className="space-y-3 rounded-xl border border-slate-200 p-4 dark:border-slate-800">
            <label className="flex cursor-pointer items-center gap-2 text-sm font-medium text-slate-800 dark:text-slate-200">
              <input
                type="checkbox"
                checked={autoForm.auto_tg_download}
                onChange={(e) => setAutoForm({ ...autoForm, auto_tg_download: e.target.checked })}
                className="h-4 w-4 rounded text-sky-600"
              />
              离线下载完成后自动推送到 Telegram
            </label>
            <div className="grid gap-2.5 sm:grid-cols-2">
              <select
                value={autoForm.auto_tg_download_profile_id}
                onChange={(e) => setAutoForm({ ...autoForm, auto_tg_download_profile_id: e.target.value })}
                className="rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-800"
              >
                <option value="">使用默认 TG 目标</option>
                {profiles.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
              <select
                value={autoForm.auto_tg_download_local_action}
                onChange={(e) =>
                  setAutoForm({
                    ...autoForm,
                    auto_tg_download_local_action: e.target.value as 'keep' | 'trash' | 'delete',
                  })
                }
                className="rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-800"
              >
                <option value="keep">推完保留源文件</option>
                <option value="trash">推完移入回收站</option>
                <option value="delete">推完删除源文件</option>
              </select>
            </div>
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-3 pt-1">
          <label className="flex items-center gap-2 text-xs text-slate-600 dark:text-slate-300">
            <span>最大同时视频转码数（1–4，VPS 建议 1）：</span>
            <input
              type="number"
              min={1}
              max={4}
              value={autoForm.tg_max_transcode || 1}
              onChange={(e) => setAutoForm({ ...autoForm, tg_max_transcode: Number(e.target.value) })}
              className="w-16 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 text-sm dark:border-slate-700 dark:bg-slate-800"
            />
          </label>
          <button
            type="submit"
            disabled={savingAuto}
            className="inline-flex items-center gap-1.5 rounded-xl bg-sky-600 px-4 py-2 text-sm font-medium text-white hover:bg-sky-500 disabled:opacity-50"
          >
            <Save className="h-4 w-4" />
            {savingAuto ? '保存中...' : '保存自动推送规则'}
          </button>
        </div>
      </form>

      {/* Profile Editor Modal */}
      <Modal
        open={editorOpen}
        onClose={() => setEditorOpen(false)}
        title={editingId ? '编辑 Telegram 推送目标' : '添加 Telegram 推送目标'}
        maxWidthClass="max-w-2xl"
      >
        <form onSubmit={handleSaveProfile} className="max-h-[75vh] space-y-4 overflow-y-auto pr-1">
          <div className="grid gap-3 sm:grid-cols-2">
            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">配置名称 *</span>
              <input
                required
                value={form.name || ''}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
                placeholder="例如：主资源群 / 备份频道"
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
              />
            </label>
            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">
                Bot Token {editingId ? '（留空保持不变）' : '*'}
              </span>
              <input
                type="password"
                required={!editingId}
                value={form.bot_token || ''}
                onChange={(e) => setForm({ ...form, bot_token: e.target.value })}
                placeholder="123456789:AAH..."
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-sm dark:border-slate-700 dark:bg-slate-800"
              />
            </label>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">群组 / 频道 Chat ID *</span>
              <input
                required
                value={form.chat_id || ''}
                onChange={(e) => setForm({ ...form, chat_id: e.target.value })}
                placeholder="-1003906757195 或 @channel"
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-sm dark:border-slate-700 dark:bg-slate-800"
              />
            </label>
            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">超级群 Topic 话题 ID（可选，0 为主群）</span>
              <input
                type="number"
                min={0}
                value={form.message_thread_id || 0}
                onChange={(e) => setForm({ ...form, message_thread_id: Number(e.target.value) })}
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-sm dark:border-slate-700 dark:bg-slate-800"
              />
            </label>
          </div>

          <div className="space-y-1.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-xs font-medium text-slate-500">Bot API 地址</span>
              <div className="flex gap-1.5 text-[11px]">
                <button
                  type="button"
                  onClick={() =>
                    setForm({
                      ...form,
                      api_base: 'http://host.docker.internal:8081',
                      local_path_enabled: true,
                      max_segment_mb: 1800,
                    })
                  }
                  className="rounded-md bg-slate-100 px-2 py-0.5 text-slate-600 hover:bg-slate-200 dark:bg-slate-800 dark:text-slate-300"
                >
                  Docker 本地 API (:8081)
                </button>
                <button
                  type="button"
                  onClick={() =>
                    setForm({
                      ...form,
                      api_base: 'https://api.telegram.org',
                      local_path_enabled: false,
                      max_segment_mb: 45,
                    })
                  }
                  className="rounded-md bg-slate-100 px-2 py-0.5 text-slate-600 hover:bg-slate-200 dark:bg-slate-800 dark:text-slate-300"
                >
                  官方 API (≤50MB)
                </button>
              </div>
            </div>
            <input
              value={form.api_base || ''}
              onChange={(e) => setForm({ ...form, api_base: e.target.value })}
              placeholder="http://host.docker.internal:8081"
              className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-sm dark:border-slate-700 dark:bg-slate-800"
            />
          </div>

          <div className="grid gap-3 sm:grid-cols-3">
            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">单段上限 (MB)</span>
              <input
                type="number"
                min={10}
                max={1950}
                value={form.max_segment_mb || 1800}
                onChange={(e) => setForm({ ...form, max_segment_mb: Number(e.target.value) })}
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
              />
            </label>
            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">视频转码策略</span>
              <select
                value={form.transcode_mode || 'smart'}
                onChange={(e) =>
                  setForm({ ...form, transcode_mode: e.target.value as 'smart' | 'remux_only' | 'none' })
                }
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
              >
                <option value="smart">智能 3 级转码 (推荐)</option>
                <option value="remux_only">仅无损换壳</option>
                <option value="none">原样直传</option>
              </select>
            </label>
            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">默认传完本地处置</span>
              <select
                value={form.default_local_action || 'keep'}
                onChange={(e) =>
                  setForm({ ...form, default_local_action: e.target.value as 'keep' | 'trash' | 'delete' })
                }
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
              >
                <option value="keep">保留源文件</option>
                <option value="trash">移入回收站</option>
                <option value="delete">直接删除</option>
              </select>
            </label>
          </div>

          <label className="block space-y-1">
            <span className="text-xs font-medium text-slate-500">
              Caption 标题模板（可用变量：{'{name}'} {'{stem}'} {'{rel_path}'} {'{size}'} {'{part}'}）
            </span>
            <input
              value={form.caption_template || '{name}'}
              onChange={(e) => setForm({ ...form, caption_template: e.target.value })}
              className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-sm dark:border-slate-700 dark:bg-slate-800"
            />
          </label>

          {/* Local Bot API Path Mapping */}
          <div className="space-y-2 rounded-xl border border-slate-200 p-3 dark:border-slate-800">
            <div className="flex items-center justify-between">
              <label className="flex cursor-pointer items-center gap-2 text-xs font-medium text-slate-700 dark:text-slate-200">
                <input
                  type="checkbox"
                  checked={Boolean(form.local_path_enabled)}
                  onChange={(e) => setForm({ ...form, local_path_enabled: e.target.checked })}
                  className="h-4 w-4 rounded text-sky-600"
                />
                启用 Local Bot API `--local` 零拷贝路径模式（失败时自动回退流式上传）
              </label>
              {form.local_path_enabled && (
                <button
                  type="button"
                  onClick={() =>
                    setForm({
                      ...form,
                      local_path_maps: [...(form.local_path_maps || []), { dropdock_prefix: '', botapi_prefix: '' }],
                    })
                  }
                  className="text-xs text-sky-600 hover:underline"
                >
                  + 添加路径映射
                </button>
              )}
            </div>
            {form.local_path_enabled &&
              (form.local_path_maps || []).map((m, idx) => (
                <div key={idx} className="flex items-center gap-2">
                  <input
                    value={m.dropdock_prefix}
                    onChange={(e) => updateMapRow(idx, { dropdock_prefix: e.target.value })}
                    placeholder="DropDock 路径前缀 (/data)"
                    className="flex-1 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1.5 font-mono text-xs dark:border-slate-700 dark:bg-slate-800"
                  />
                  <span className="text-xs text-slate-400">→</span>
                  <input
                    value={m.botapi_prefix}
                    onChange={(e) => updateMapRow(idx, { botapi_prefix: e.target.value })}
                    placeholder="tg-botapi 容器内前缀 (/data)"
                    className="flex-1 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1.5 font-mono text-xs dark:border-slate-700 dark:bg-slate-800"
                  />
                  <button
                    type="button"
                    onClick={() =>
                      setForm({
                        ...form,
                        local_path_maps: (form.local_path_maps || []).filter((_, i) => i !== idx),
                      })
                    }
                    className="p-1 text-rose-500 hover:bg-rose-50"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
              ))}
          </div>

          <div className="flex flex-wrap gap-4 text-xs text-slate-600 dark:text-slate-300">
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                checked={Boolean(form.enabled)}
                onChange={(e) => setForm({ ...form, enabled: e.target.checked })}
                className="h-4 w-4 rounded text-sky-600"
              />
              启用此目标
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                checked={Boolean(form.is_default)}
                onChange={(e) => setForm({ ...form, is_default: e.target.checked })}
                className="h-4 w-4 rounded text-sky-600"
              />
              设为默认推送目标
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                checked={Boolean(form.image_dual_send)}
                onChange={(e) => setForm({ ...form, image_dual_send: e.target.checked })}
                className="h-4 w-4 rounded text-sky-600"
              />
              大图发预览 + 原图文档
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                checked={Boolean(form.dedup_enabled)}
                onChange={(e) => setForm({ ...form, dedup_enabled: e.target.checked })}
                className="h-4 w-4 rounded text-sky-600"
              />
              同群同文件去重跳过
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                checked={Boolean(form.silent_send)}
                onChange={(e) => setForm({ ...form, silent_send: e.target.checked })}
                className="h-4 w-4 rounded text-sky-600"
              />
              静默推送（无通知声）
            </label>
          </div>

          <div className="flex justify-end gap-2 border-t border-slate-100 pt-3 dark:border-slate-800">
            <button
              type="button"
              onClick={() => setEditorOpen(false)}
              className="rounded-xl px-4 py-2 text-sm text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={savingProf}
              className="rounded-xl bg-sky-600 px-4 py-2 text-sm font-medium text-white hover:bg-sky-500 disabled:opacity-50"
            >
              {savingProf ? '保存中...' : '保存配置'}
            </button>
          </div>
        </form>
      </Modal>
    </div>
  );
};
