import React, { useCallback, useEffect, useState } from 'react';
import {
  CheckCircle2,
  CloudUpload,
  Edit3,
  FolderSearch,
  PlugZap,
  Plus,
  Save,
  ShieldAlert,
  Trash2,
} from 'lucide-react';
import {
  AdvancedSettings,
  OpenListPathMapping,
  OpenListProfile,
  OpenListTargetPreset,
  api,
} from '../lib/api';
import { Modal } from './Modal';
import { OpenListBrowserModal } from './OpenListBrowserModal';

interface Props {
  lockedRoots: Array<{ id: string; name: string; path: string }>;
  adv: AdvancedSettings;
  onSaveAdv: (next: AdvancedSettings) => Promise<void>;
}

const emptyDraft = (): Partial<OpenListProfile> => ({
  name: '',
  base_url: 'http://127.0.0.1:5244',
  auth_mode: 'password',
  username: 'admin',
  password: '',
  static_token: '',
  use_hash_login: false,
  default_target_dir: '/',
  default_transfer_mode: 'auto',
  default_conflict_policy: 'skip',
  default_local_action: 'keep',
  path_mappings: [],
  target_presets: [],
  enabled: true,
});

export const OpenListSettingsPanel: React.FC<Props> = ({ lockedRoots, adv, onSaveAdv }) => {
  const [profiles, setProfiles] = useState<OpenListProfile[]>([]);
  const [loading, setLoading] = useState(false);
  const [editorOpen, setEditorOpen] = useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [draft, setDraft] = useState<Partial<OpenListProfile>>(emptyDraft());
  const [savingProf, setSavingProf] = useState(false);
  const [testingId, setTestingId] = useState<string | null>(null);
  const [feedback, setFeedback] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);

  const [autoForm, setAutoForm] = useState<AdvancedSettings>(adv);
  const [savingAuto, setSavingAuto] = useState(false);
  const [browserTarget, setBrowserTarget] = useState<{
    open: boolean;
    profileId: string;
    profileName: string;
    initialPath: string;
    onPick: (p: string) => void;
  } | null>(null);

  useEffect(() => {
    setAutoForm(adv);
  }, [adv]);

  const loadProfiles = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.listOpenListProfiles();
      setProfiles(res.profiles || []);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadProfiles();
  }, [loadProfiles]);

  const openCreate = () => {
    setEditingId(null);
    setDraft(emptyDraft());
    setEditorOpen(true);
  };

  const openEdit = (p: OpenListProfile) => {
    setEditingId(p.id);
    setDraft({
      ...p,
      password: '',
      static_token: '',
      path_mappings: [...(p.path_mappings || [])],
      target_presets: [...(p.target_presets || [])],
    });
    setEditorOpen(true);
  };

  const handleSaveProfile = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingProf(true);
    setFeedback(null);
    try {
      if (editingId) {
        await api.updateOpenListProfile(editingId, draft);
      } else {
        await api.createOpenListProfile(draft);
      }
      setEditorOpen(false);
      await loadProfiles();
      setFeedback({ kind: 'ok', text: 'OpenList 实例配置已加密保存' });
    } catch (err) {
      setFeedback({ kind: 'err', text: err instanceof Error ? err.message : '保存失败' });
    } finally {
      setSavingProf(false);
    }
  };

  const handleTest = async (id: string) => {
    setTestingId(id);
    setFeedback(null);
    try {
      const res = await api.testOpenListProfile(id);
      await loadProfiles();
      setFeedback({ kind: 'ok', text: res.message || 'OpenList 连接与令牌认证测试通过' });
    } catch (err) {
      await loadProfiles();
      setFeedback({ kind: 'err', text: err instanceof Error ? err.message : '连接测试失败' });
    } finally {
      setTestingId(null);
    }
  };

  const handleDelete = async (p: OpenListProfile) => {
    if (!window.confirm(`确定删除 OpenList 实例「${p.name}」吗？`)) return;
    await api.deleteOpenListProfile(p.id);
    loadProfiles();
  };

  const updateMapping = (idx: number, patch: Partial<OpenListPathMapping>) => {
    const next = [...(draft.path_mappings || [])];
    next[idx] = { ...next[idx], ...patch };
    setDraft({ ...draft, path_mappings: next });
  };

  const updatePreset = (idx: number, patch: Partial<OpenListTargetPreset>) => {
    const next = [...(draft.target_presets || [])];
    next[idx] = { ...next[idx], ...patch };
    setDraft({ ...draft, target_presets: next });
  };

  const handleSaveAutoRules = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingAuto(true);
    setFeedback(null);
    try {
      await onSaveAdv(autoForm);
      setFeedback({ kind: 'ok', text: 'OpenList 自动转存规则已保存并生效' });
    } catch (err) {
      setFeedback({ kind: 'err', text: err instanceof Error ? err.message : '保存规则失败' });
    } finally {
      setSavingAuto(false);
    }
  };

  return (
    <div className="space-y-6">
      {feedback && (
        <div
          className={`rounded-xl border px-4 py-3 text-xs ${
            feedback.kind === 'ok'
              ? 'border-emerald-200 bg-emerald-50 text-emerald-700 dark:border-emerald-900 dark:bg-emerald-950/40 dark:text-emerald-300'
              : 'border-rose-200 bg-rose-50 text-rose-700 dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-300'
          }`}
        >
          {feedback.text}
        </div>
      )}

      {/* Multi-Instance Profiles Section */}
      <div className="space-y-4 rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="flex items-center gap-2 text-sm font-semibold text-slate-900 dark:text-white">
              <CloudUpload className="h-4 w-4 text-indigo-500" />
              OpenList 服务器实例（支持多实例 & 本地挂载复制上传）
            </h2>
            <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
              密码模式自动解析 JWT 过期时间并提前 5 分钟续签、拦截 HTTP 200 code=401 重登防抖；配置本地根目录映射后优先走 /api/fs/copy 零流量复制上传。
            </p>
          </div>
          <button
            type="button"
            onClick={openCreate}
            className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-3.5 py-2 text-xs font-medium text-white hover:bg-indigo-500"
          >
            <Plus className="h-3.5 w-3.5" />
            添加 OpenList 实例
          </button>
        </div>

        {loading ? (
          <div className="py-8 text-center text-xs text-slate-400">加载实例列表中...</div>
        ) : profiles.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-200 px-6 py-10 text-center text-xs text-slate-400 dark:border-slate-800">
            暂未添加 OpenList 实例。点击右上角添加一个本地（iStoreOS）或远程（VPS）OpenList 服务器。
          </div>
        ) : (
          <div className="space-y-3">
            {profiles.map((p) => (
              <div
                key={p.id}
                className="flex flex-wrap items-start justify-between gap-3 rounded-xl border border-slate-200 p-4 dark:border-slate-800"
              >
                <div className="min-w-0 flex-1 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-sm font-semibold text-slate-900 dark:text-white">{p.name}</span>
                    {!p.enabled && (
                      <span className="rounded-full bg-slate-100 px-2 py-0.5 text-[10px] text-slate-500 dark:bg-slate-800">
                        已禁用
                      </span>
                    )}
                    {p.last_status === 'ok' && (
                      <span className="inline-flex items-center gap-1 rounded-full bg-emerald-100 px-2 py-0.5 text-[10px] font-medium text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300">
                        <CheckCircle2 className="h-3 w-3" />
                        连接正常
                      </span>
                    )}
                    {(p.last_status === 'auth_error' || p.last_status === 'error') && (
                      <span className="inline-flex items-center gap-1 rounded-full bg-rose-100 px-2 py-0.5 text-[10px] font-medium text-rose-700 dark:bg-rose-950 dark:text-rose-300">
                        <ShieldAlert className="h-3 w-3" />
                        {p.last_status === 'auth_error' ? '令牌/认证异常' : '连接错误'}
                      </span>
                    )}
                    <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                      {p.auth_mode === 'static_token' ? '2FA 静态令牌' : `账号自动续签 (${p.username})`}
                    </span>
                  </div>
                  <p className="font-mono text-xs text-slate-500 dark:text-slate-400">
                    {p.base_url} · 默认目录 {p.default_target_dir} · 模式 {p.default_transfer_mode.toUpperCase()}
                  </p>
                  {p.path_mappings.length > 0 && (
                    <div className="flex flex-wrap gap-1.5 pt-1">
                      {p.path_mappings.map((m, idx) => (
                        <span
                          key={idx}
                          className="rounded-md bg-indigo-50 px-2 py-0.5 font-mono text-[11px] text-indigo-700 dark:bg-indigo-950/60 dark:text-indigo-300"
                        >
                          [{m.root_id}] ↔ {m.openlist_mount_path}
                        </span>
                      ))}
                    </div>
                  )}
                  {p.last_error && <p className="text-xs text-rose-600 dark:text-rose-400">{p.last_error}</p>}
                </div>

                <div className="flex shrink-0 items-center gap-1.5">
                  <button
                    type="button"
                    disabled={testingId === p.id}
                    onClick={() => handleTest(p.id)}
                    className="inline-flex items-center gap-1 rounded-xl border border-slate-200 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 disabled:opacity-50 dark:border-slate-700 dark:text-slate-200 dark:hover:bg-slate-800"
                  >
                    <PlugZap className="h-3.5 w-3.5 text-indigo-500" />
                    {testingId === p.id ? '测试中...' : '测试连接'}
                  </button>
                  <button
                    type="button"
                    onClick={() => openEdit(p)}
                    className="rounded-xl border border-slate-200 p-2 text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
                    title="编辑实例"
                  >
                    <Edit3 className="h-3.5 w-3.5" />
                  </button>
                  <button
                    type="button"
                    onClick={() => handleDelete(p)}
                    className="rounded-xl border border-slate-200 p-2 text-slate-500 hover:border-rose-200 hover:bg-rose-50 hover:text-rose-600 dark:border-slate-700 dark:hover:border-rose-900 dark:hover:bg-rose-950/40"
                    title="删除实例"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Global Auto-Transfer Rules */}
      <form
        onSubmit={handleSaveAutoRules}
        className="space-y-5 rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900"
      >
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-sm font-semibold text-slate-900 dark:text-white">全局自动转存 OpenList 规则</h2>
            <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
              可分别控制“分片上传完成”与“离线下载完成”后是否自动进入云盘转存队列，并严格等待 OpenList 异步任务 100% 完成后才执行本地清理。
            </p>
          </div>
          <label className="flex items-center gap-2 text-xs text-slate-600 dark:text-slate-300">
            <span>最大并发转存数</span>
            <input
              type="number"
              min={1}
              max={8}
              value={autoForm.openlist_max_concurrent}
              onChange={(e) => setAutoForm({ ...autoForm, openlist_max_concurrent: Number(e.target.value) })}
              className="w-16 rounded-lg border border-slate-200 bg-slate-50 px-2 py-1 text-center text-xs dark:border-slate-700 dark:bg-slate-800"
            />
          </label>
        </div>

        {/* Rule 1: Chunked Upload Auto Transfer */}
        <div className="space-y-3 rounded-xl border border-slate-200 p-4 dark:border-slate-800">
          <label className="flex cursor-pointer items-center gap-2.5">
            <input
              type="checkbox"
              checked={autoForm.auto_cloud_upload}
              onChange={(e) => setAutoForm({ ...autoForm, auto_cloud_upload: e.target.checked })}
              className="h-4 w-4 rounded text-indigo-600"
            />
            <span className="text-sm font-semibold text-slate-900 dark:text-white">
              分片上传完成后自动转存到 OpenList
            </span>
          </label>

          {autoForm.auto_cloud_upload && (
            <div className="grid gap-3 pt-1 sm:grid-cols-2">
              <label className="space-y-1">
                <span className="text-xs text-slate-500">目标实例</span>
                <select
                  value={autoForm.auto_cloud_upload_profile_id}
                  onChange={(e) => setAutoForm({ ...autoForm, auto_cloud_upload_profile_id: e.target.value })}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-800"
                >
                  <option value="">请选择 OpenList 实例...</option>
                  {profiles.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name}
                    </option>
                  ))}
                </select>
              </label>

              <div className="space-y-1">
                <span className="text-xs text-slate-500">目标云盘目录</span>
                <div className="flex gap-1.5">
                  <input
                    value={autoForm.auto_cloud_upload_dir}
                    onChange={(e) => setAutoForm({ ...autoForm, auto_cloud_upload_dir: e.target.value })}
                    placeholder="/阿里云盘/上传中转"
                    className="flex-1 rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5 font-mono text-xs dark:border-slate-700 dark:bg-slate-800"
                  />
                  {autoForm.auto_cloud_upload_profile_id && (
                    <button
                      type="button"
                      onClick={() => {
                        const p = profiles.find((x) => x.id === autoForm.auto_cloud_upload_profile_id);
                        if (p) {
                          setBrowserTarget({
                            open: true,
                            profileId: p.id,
                            profileName: p.name,
                            initialPath: autoForm.auto_cloud_upload_dir || '/',
                            onPick: (picked) => setAutoForm((prev) => ({ ...prev, auto_cloud_upload_dir: picked })),
                          });
                        }
                      }}
                      className="rounded-xl border border-slate-200 px-2.5 py-1.5 text-xs text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300"
                    >
                      <FolderSearch className="h-3.5 w-3.5" />
                    </button>
                  )}
                </div>
              </div>

              <label className="space-y-1">
                <span className="text-xs text-slate-500">冲突策略（同文件默认自动跳过）</span>
                <select
                  value={autoForm.auto_cloud_upload_conflict}
                  onChange={(e) =>
                    setAutoForm({
                      ...autoForm,
                      auto_cloud_upload_conflict: e.target.value as 'skip' | 'overwrite' | 'rename',
                    })
                  }
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-800"
                >
                  <option value="skip">跳过</option>
                  <option value="overwrite">覆盖旧文件</option>
                  <option value="rename">自动重命名</option>
                </select>
              </label>

              <label className="space-y-1">
                <span className="text-xs text-slate-500">确认转存 100% 成功后本地文件</span>
                <select
                  value={autoForm.auto_cloud_upload_local_action}
                  onChange={(e) =>
                    setAutoForm({
                      ...autoForm,
                      auto_cloud_upload_local_action: e.target.value as 'keep' | 'trash' | 'delete',
                    })
                  }
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-800"
                >
                  <option value="keep">保留本地源文件</option>
                  <option value="trash">移入回收站</option>
                  <option value="delete">彻底删除本地源文件</option>
                </select>
              </label>

              <label className="flex cursor-pointer items-center gap-2 text-xs text-slate-600 sm:col-span-2 dark:text-slate-300">
                <input
                  type="checkbox"
                  checked={autoForm.auto_cloud_upload_keep_subdir}
                  onChange={(e) => setAutoForm({ ...autoForm, auto_cloud_upload_keep_subdir: e.target.checked })}
                  className="h-4 w-4 rounded text-indigo-600"
                />
                保留上传时的相对子目录结构
              </label>
            </div>
          )}
        </div>

        {/* Rule 2: Offline Download Auto Transfer */}
        <div className="space-y-3 rounded-xl border border-slate-200 p-4 dark:border-slate-800">
          <label className="flex cursor-pointer items-center gap-2.5">
            <input
              type="checkbox"
              checked={autoForm.auto_cloud_download}
              onChange={(e) => setAutoForm({ ...autoForm, auto_cloud_download: e.target.checked })}
              className="h-4 w-4 rounded text-indigo-600"
            />
            <span className="text-sm font-semibold text-slate-900 dark:text-white">
              离线下载完成后自动转存到 OpenList
            </span>
          </label>

          {autoForm.auto_cloud_download && (
            <div className="grid gap-3 pt-1 sm:grid-cols-2">
              <label className="space-y-1">
                <span className="text-xs text-slate-500">目标实例</span>
                <select
                  value={autoForm.auto_cloud_download_profile_id}
                  onChange={(e) => setAutoForm({ ...autoForm, auto_cloud_download_profile_id: e.target.value })}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-800"
                >
                  <option value="">请选择 OpenList 实例...</option>
                  {profiles.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name}
                    </option>
                  ))}
                </select>
              </label>

              <div className="space-y-1">
                <span className="text-xs text-slate-500">目标云盘目录</span>
                <div className="flex gap-1.5">
                  <input
                    value={autoForm.auto_cloud_download_dir}
                    onChange={(e) => setAutoForm({ ...autoForm, auto_cloud_download_dir: e.target.value })}
                    placeholder="/阿里云盘/离线下载"
                    className="flex-1 rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5 font-mono text-xs dark:border-slate-700 dark:bg-slate-800"
                  />
                  {autoForm.auto_cloud_download_profile_id && (
                    <button
                      type="button"
                      onClick={() => {
                        const p = profiles.find((x) => x.id === autoForm.auto_cloud_download_profile_id);
                        if (p) {
                          setBrowserTarget({
                            open: true,
                            profileId: p.id,
                            profileName: p.name,
                            initialPath: autoForm.auto_cloud_download_dir || '/',
                            onPick: (picked) => setAutoForm((prev) => ({ ...prev, auto_cloud_download_dir: picked })),
                          });
                        }
                      }}
                      className="rounded-xl border border-slate-200 px-2.5 py-1.5 text-xs text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300"
                    >
                      <FolderSearch className="h-3.5 w-3.5" />
                    </button>
                  )}
                </div>
              </div>

              <label className="space-y-1">
                <span className="text-xs text-slate-500">冲突策略（同文件默认自动跳过）</span>
                <select
                  value={autoForm.auto_cloud_download_conflict}
                  onChange={(e) =>
                    setAutoForm({
                      ...autoForm,
                      auto_cloud_download_conflict: e.target.value as 'skip' | 'overwrite' | 'rename',
                    })
                  }
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-800"
                >
                  <option value="skip">跳过</option>
                  <option value="overwrite">覆盖旧文件</option>
                  <option value="rename">自动重命名</option>
                </select>
              </label>

              <label className="space-y-1">
                <span className="text-xs text-slate-500">确认转存 100% 成功后本地文件</span>
                <select
                  value={autoForm.auto_cloud_download_local_action}
                  onChange={(e) =>
                    setAutoForm({
                      ...autoForm,
                      auto_cloud_download_local_action: e.target.value as 'keep' | 'trash' | 'delete',
                    })
                  }
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-800"
                >
                  <option value="keep">保留本地源文件</option>
                  <option value="trash">移入回收站</option>
                  <option value="delete">彻底删除本地源文件</option>
                </select>
              </label>

              <label className="flex cursor-pointer items-center gap-2 text-xs text-slate-600 sm:col-span-2 dark:text-slate-300">
                <input
                  type="checkbox"
                  checked={autoForm.auto_cloud_download_keep_subdir}
                  onChange={(e) => setAutoForm({ ...autoForm, auto_cloud_download_keep_subdir: e.target.checked })}
                  className="h-4 w-4 rounded text-indigo-600"
                />
                保留离线下载的分类/子目录结构（如 Videos/）
              </label>
            </div>
          )}
        </div>

        <div className="flex justify-end">
          <button
            type="submit"
            disabled={savingAuto}
            className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-500 disabled:opacity-50"
          >
            <Save className="h-4 w-4" />
            {savingAuto ? '保存中...' : '保存自动转存规则'}
          </button>
        </div>
      </form>

      {/* Profile Create / Edit Modal */}
      <Modal
        open={editorOpen}
        onClose={() => setEditorOpen(false)}
        title={editingId ? '编辑 OpenList 实例' : '新增 OpenList 实例'}
      >
        <form onSubmit={handleSaveProfile} className="max-h-[75vh] space-y-4 overflow-y-auto pr-1">
          <div className="grid gap-3 sm:grid-cols-2">
            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">实例名称</span>
              <input
                required
                value={draft.name || ''}
                onChange={(e) => setDraft({ ...draft, name: e.target.value })}
                placeholder="例如 iStoreOS 本地 OpenList"
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
              />
            </label>

            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">OpenList 服务地址</span>
              <input
                required
                value={draft.base_url || ''}
                onChange={(e) => setDraft({ ...draft, base_url: e.target.value })}
                placeholder="http://192.168.31.62:5244"
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-sm dark:border-slate-700 dark:bg-slate-800"
              />
            </label>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">鉴权模式</span>
              <select
                value={draft.auth_mode || 'password'}
                onChange={(e) => setDraft({ ...draft, auth_mode: e.target.value as 'password' | 'static_token' })}
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
              >
                <option value="password">账号密码自动登录续签（推荐）</option>
                <option value="static_token">静态管理令牌（适用于 2FA 账号）</option>
              </select>
            </label>

            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">默认云盘目标目录</span>
              <input
                value={draft.default_target_dir || '/'}
                onChange={(e) => setDraft({ ...draft, default_target_dir: e.target.value })}
                placeholder="/阿里云盘/中转"
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-sm dark:border-slate-700 dark:bg-slate-800"
              />
            </label>
          </div>

          {draft.auth_mode === 'static_token' ? (
            <label className="block space-y-1">
              <span className="text-xs font-medium text-slate-500">
                OpenList 静态令牌 {draft.has_static_token ? '（已保存，留空保持不变）' : ''}
              </span>
              <input
                type="password"
                value={draft.static_token || ''}
                onChange={(e) => setDraft({ ...draft, static_token: e.target.value })}
                placeholder="从 OpenList 后台 → 设置 → 其他 → 令牌 复制"
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-sm dark:border-slate-700 dark:bg-slate-800"
              />
            </label>
          ) : (
            <div className="grid gap-3 sm:grid-cols-2">
              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">OpenList 用户名</span>
                <input
                  value={draft.username || ''}
                  onChange={(e) => setDraft({ ...draft, username: e.target.value })}
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
                />
              </label>
              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">
                  OpenList 密码 {draft.has_password ? '（已加密保存，留空不变）' : ''}
                </span>
                <input
                  type="password"
                  value={draft.password || ''}
                  onChange={(e) => setDraft({ ...draft, password: e.target.value })}
                  placeholder="输入密码（AES-256-GCM 加密落盘）"
                  className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm dark:border-slate-700 dark:bg-slate-800"
                />
              </label>
              <label className="flex cursor-pointer items-center gap-2 text-xs text-slate-600 sm:col-span-2 dark:text-slate-300">
                <input
                  type="checkbox"
                  checked={Boolean(draft.use_hash_login)}
                  onChange={(e) => setDraft({ ...draft, use_hash_login: e.target.checked })}
                  className="h-4 w-4 rounded text-indigo-600"
                />
                优先使用 SHA-256 加盐哈希登录（/api/auth/login/hash，登录失败会自动回退尝试常规登录）
              </label>
            </div>
          )}

          <div className="grid gap-3 sm:grid-cols-3">
            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">默认传输方式</span>
              <select
                value={draft.default_transfer_mode || 'auto'}
                onChange={(e) =>
                  setDraft({ ...draft, default_transfer_mode: e.target.value as 'auto' | 'copy' | 'put' })
                }
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-2 text-xs dark:border-slate-700 dark:bg-slate-800"
              >
                <option value="auto">智能自动（优先 Copy）</option>
                <option value="copy">强制 /api/fs/copy</option>
                <option value="put">强制 PUT 流式上传</option>
              </select>
            </label>
            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">默认冲突策略</span>
              <select
                value={draft.default_conflict_policy || 'skip'}
                onChange={(e) =>
                  setDraft({ ...draft, default_conflict_policy: e.target.value as 'skip' | 'overwrite' | 'rename' })
                }
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-2 text-xs dark:border-slate-700 dark:bg-slate-800"
              >
                <option value="skip">跳过</option>
                <option value="overwrite">覆盖</option>
                <option value="rename">自动重命名</option>
              </select>
            </label>
            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">默认传完本地清理</span>
              <select
                value={draft.default_local_action || 'keep'}
                onChange={(e) =>
                  setDraft({ ...draft, default_local_action: e.target.value as 'keep' | 'trash' | 'delete' })
                }
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-2 text-xs dark:border-slate-700 dark:bg-slate-800"
              >
                <option value="keep">保留本地</option>
                <option value="trash">移入回收站</option>
                <option value="delete">彻底删除</option>
              </select>
            </label>
          </div>

          {/* Local Root <-> OpenList Mount Path Mappings */}
          <div className="space-y-2 rounded-xl border border-slate-200 p-3 dark:border-slate-800">
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold text-slate-700 dark:text-slate-200">
                本机根目录 ↔ OpenList 本地挂载路径映射（开启 /api/fs/copy 复制上传）
              </span>
              <button
                type="button"
                onClick={() =>
                  setDraft({
                    ...draft,
                    path_mappings: [
                      ...(draft.path_mappings || []),
                      { root_id: lockedRoots[0]?.id || 'uploads', openlist_mount_path: '/local/uploads' },
                    ],
                  })
                }
                className="text-xs font-medium text-indigo-600 hover:underline"
              >
                + 添加映射
              </button>
            </div>
            {(draft.path_mappings || []).map((m, idx) => (
              <div key={idx} className="flex items-center gap-2">
                <select
                  value={m.root_id}
                  onChange={(e) => updateMapping(idx, { root_id: e.target.value })}
                  className="w-36 rounded-lg border border-slate-200 bg-slate-50 px-2 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-800"
                >
                  {lockedRoots.map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.name} ({r.id})
                    </option>
                  ))}
                </select>
                <span className="text-xs text-slate-400">↔</span>
                <input
                  value={m.openlist_mount_path}
                  onChange={(e) => updateMapping(idx, { openlist_mount_path: e.target.value })}
                  placeholder="/本地存储/dropdock"
                  className="flex-1 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1.5 font-mono text-xs dark:border-slate-700 dark:bg-slate-800"
                />
                <button
                  type="button"
                  onClick={() =>
                    setDraft({
                      ...draft,
                      path_mappings: (draft.path_mappings || []).filter((_, i) => i !== idx),
                    })
                  }
                  className="rounded-lg p-1.5 text-rose-500 hover:bg-rose-50 dark:hover:bg-rose-950/40"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                </button>
              </div>
            ))}
          </div>

          {/* Favorite Cloud Target Presets */}
          <div className="space-y-2 rounded-xl border border-slate-200 p-3 dark:border-slate-800">
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold text-slate-700 dark:text-slate-200">常用云盘目录预设</span>
              <button
                type="button"
                onClick={() =>
                  setDraft({
                    ...draft,
                    target_presets: [...(draft.target_presets || []), { name: '阿里云盘影视', path: '/阿里云盘/影视' }],
                  })
                }
                className="text-xs font-medium text-indigo-600 hover:underline"
              >
                + 添加预设
              </button>
            </div>
            {(draft.target_presets || []).map((pr, idx) => (
              <div key={idx} className="flex items-center gap-2">
                <input
                  value={pr.name}
                  onChange={(e) => updatePreset(idx, { name: e.target.value })}
                  placeholder="标签名"
                  className="w-32 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-800"
                />
                <input
                  value={pr.path}
                  onChange={(e) => updatePreset(idx, { path: e.target.value })}
                  placeholder="/115网盘/离线"
                  className="flex-1 rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1.5 font-mono text-xs dark:border-slate-700 dark:bg-slate-800"
                />
                <button
                  type="button"
                  onClick={() =>
                    setDraft({
                      ...draft,
                      target_presets: (draft.target_presets || []).filter((_, i) => i !== idx),
                    })
                  }
                  className="rounded-lg p-1.5 text-rose-500 hover:bg-rose-50 dark:hover:bg-rose-950/40"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                </button>
              </div>
            ))}
          </div>

          <label className="flex cursor-pointer items-center gap-2 text-xs text-slate-600 dark:text-slate-300">
            <input
              type="checkbox"
              checked={draft.enabled !== false}
              onChange={(e) => setDraft({ ...draft, enabled: e.target.checked })}
              className="h-4 w-4 rounded text-indigo-600"
            />
            启用此 OpenList 实例
          </label>

          <div className="flex justify-end gap-2 pt-2">
            <button
              type="button"
              onClick={() => setEditorOpen(false)}
              className="rounded-xl px-4 py-2 text-xs text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
            >
              取消
            </button>
            <button
              type="submit"
              disabled={savingProf}
              className="rounded-xl bg-indigo-600 px-4 py-2 text-xs font-medium text-white hover:bg-indigo-500 disabled:opacity-50"
            >
              {savingProf ? '保存中...' : '保存实例'}
            </button>
          </div>
        </form>
      </Modal>

      {browserTarget && (
        <OpenListBrowserModal
          open={browserTarget.open}
          onClose={() => setBrowserTarget(null)}
          profileId={browserTarget.profileId}
          profileName={browserTarget.profileName}
          initialPath={browserTarget.initialPath}
          onSelect={browserTarget.onPick}
        />
      )}
    </div>
  );
};
