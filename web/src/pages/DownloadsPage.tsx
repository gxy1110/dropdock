import React, { useCallback, useEffect, useState } from 'react';
import {
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  CloudUpload,
  Download,
  Eye,
  Film,
  FolderSearch,
  Layers,
  Pause,
  Play,
  Plus,
  RefreshCw,
  RotateCcw,
  Search,
  Send,
  ShieldAlert,
  Sparkles,
  Terminal,
  Trash2,
} from 'lucide-react';
import { FilePreviewModal, PreviewItem } from '../components/FilePreviewModal';
import { OpenListBrowserModal } from '../components/OpenListBrowserModal';
import { OpenListTransferModal } from '../components/OpenListTransferModal';
import { TgPushModal } from '../components/TgPushModal';
import {
  DownloadEngine,
  DownloadTask,
  OpenListProfile,
  ProbeResult,
  StorageRoot,
  TGProfile,
  api,
} from '../lib/api';
import { formatBytes, formatDuration, formatSpeed } from '../lib/format';
import { useServerEvents } from '../lib/ws';

interface Props {
  onOpenCloudTransfers?: () => void;
  onOpenTGTransfers?: () => void;
}

export const DownloadsPage: React.FC<Props> = ({ onOpenCloudTransfers, onOpenTGTransfers }) => {
  const [tasks, setTasks] = useState<DownloadTask[]>([]);
  const [roots, setRoots] = useState<StorageRoot[]>([]);
  const [profiles, setProfiles] = useState<OpenListProfile[]>([]);
  const [tgProfiles, setTgProfiles] = useState<TGProfile[]>([]);
  const [filter, setFilter] = useState<'all' | 'active' | 'completed' | 'failed'>('all');
  const [loading, setLoading] = useState(false);

  // Composer state
  const [inputMode, setInputMode] = useState<'single' | 'batch' | 'curl'>('single');
  const [urlInput, setUrlInput] = useState('');
  const [batchInput, setBatchInput] = useState('');
  const [curlInput, setCurlInput] = useState('');
  const [probing, setProbing] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [probeRes, setProbeRes] = useState<ProbeResult | null>(null);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // Task creation options
  const [rootId, setRootId] = useState('');
  const [filename, setFilename] = useState('');
  const [saveSubdir, setSaveSubdir] = useState('');
  const [useSmartCategory, setUseSmartCategory] = useState(true);
  const [engine, setEngine] = useState<DownloadEngine>('auto');
  const [outputFormat, setOutputFormat] = useState('mp4');
  const [selectedVariant, setSelectedVariant] = useState('');
  const [selectedAudio, setSelectedAudio] = useState('');
  const [headers, setHeaders] = useState<Record<string, string>>({});
  const [proxyUrl, setProxyUrl] = useState('');
  const [insecureTls, setInsecureTls] = useState(false);
  const [threads, setThreads] = useState(8);
  const [showAdvanced, setShowAdvanced] = useState(false);

  // Per-task OpenList & Telegram auto-push override
  const [autoCloudMode, setAutoCloudMode] = useState<'default' | 'enabled' | 'disabled'>('default');
  const [cloudProfileId, setCloudProfileId] = useState('');
  const [cloudTargetDir, setCloudTargetDir] = useState('');
  const [autoTgMode, setAutoTgMode] = useState<'default' | 'enabled' | 'disabled'>('default');
  const [tgProfileId, setTgProfileId] = useState('');
  const [olBrowserOpen, setOlBrowserOpen] = useState(false);

  // Manual OpenList / TG / Preview modals for completed download tasks
  const [transferModal, setTransferModal] = useState<{ open: boolean; rootId: string; paths: string[] }>({
    open: false,
    rootId: '',
    paths: [],
  });
  const [tgModal, setTgModal] = useState<{ open: boolean; rootId: string; paths: string[] }>({
    open: false,
    rootId: '',
    paths: [],
  });
  const [previewItem, setPreviewItem] = useState<PreviewItem | null>(null);

  const loadAll = useCallback(async () => {
    setLoading(true);
    try {
      const [dlRes, rootsRes, olRes, tgRes] = await Promise.all([
        api.listDownloads('all'),
        api.listRoots(),
        api.listOpenListProfiles().catch(() => ({ profiles: [] as OpenListProfile[] })),
        api.listTGProfiles().catch(() => ({ profiles: [] as TGProfile[] })),
      ]);
      setTasks(dlRes.tasks || []);
      setRoots(rootsRes.roots || []);
      setRootId((prev) => {
        if (prev && rootsRes.roots.some((r) => r.id === prev)) return prev;
        const dl = rootsRes.roots.find((r) => r.id === 'downloads');
        return dl ? dl.id : rootsRes.roots[0]?.id || '';
      });
      const enabledProfiles = (olRes.profiles || []).filter((p) => p.enabled);
      setProfiles(enabledProfiles);
      setCloudProfileId((prev) => prev || enabledProfiles[0]?.id || '');
      const enabledTg = (tgRes.profiles || []).filter((p) => p.enabled);
      setTgProfiles(enabledTg);
      setTgProfileId((prev) => prev || enabledTg.find((p) => p.is_default)?.id || enabledTg[0]?.id || '');
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载离线下载列表失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadAll();
  }, [loadAll]);

  useServerEvents((evt) => {
    if (evt.type === 'download.created' || evt.type === 'download.update') {
      const updated = evt.payload as DownloadTask;
      setTasks((prev) => {
        const idx = prev.findIndex((t) => t.id === updated.id);
        if (idx === -1) return [updated, ...prev];
        const next = [...prev];
        next[idx] = updated;
        return next;
      });
    } else if (evt.type === 'download.deleted') {
      const id = (evt.payload as { id?: string })?.id;
      if (id) setTasks((prev) => prev.filter((t) => t.id !== id));
    }
  });

  const applyProbe = (res: ProbeResult) => {
    setProbeRes(res);
    setFilename(res.filename || '');
    setEngine(res.engine || 'auto');
    if (res.variants && res.variants.length > 0) {
      setSelectedVariant(res.engine === 'ytdlp' ? res.variants[0].id : res.variants[0].url || res.variants[0].id);
    } else {
      setSelectedVariant('');
    }
    if (res.audio_tracks && res.audio_tracks.length > 0) {
      setSelectedAudio(res.audio_tracks[0].url || res.audio_tracks[0].id);
    } else {
      setSelectedAudio('');
    }
  };

  const handleProbe = async (targetUrl?: string) => {
    const raw = (targetUrl ?? urlInput).trim();
    if (!raw) return;
    setProbing(true);
    setError('');
    setNotice('');
    try {
      if (raw.toLowerCase().startsWith('curl ')) {
        const parsed = await api.parseCurl(raw);
        setUrlInput(parsed.url);
        setHeaders(parsed.headers || {});
        if (parsed.proxy_url) setProxyUrl(parsed.proxy_url);
        if (parsed.insecure_tls) setInsecureTls(true);
        const res = await api.probeDownload({
          url: parsed.url,
          headers: parsed.headers,
          proxy_url: parsed.proxy_url || proxyUrl || undefined,
          insecure_tls: parsed.insecure_tls || insecureTls,
        });
        applyProbe(res);
      } else {
        const res = await api.probeDownload({
          url: raw,
          headers: Object.keys(headers).length ? headers : undefined,
          proxy_url: proxyUrl || undefined,
          insecure_tls: insecureTls,
          force_engine: engine === 'auto' ? undefined : engine,
        });
        applyProbe(res);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '嗅探链接失败');
    } finally {
      setProbing(false);
    }
  };

  const handleParseCurl = async () => {
    if (!curlInput.trim()) return;
    setError('');
    setProbing(true);
    try {
      const parsed = await api.parseCurl(curlInput.trim());
      setUrlInput(parsed.url);
      setHeaders(parsed.headers || {});
      if (parsed.proxy_url) setProxyUrl(parsed.proxy_url);
      if (parsed.insecure_tls) setInsecureTls(true);
      setInputMode('single');
      setNotice(`已解析 cURL：提取了 ${Object.keys(parsed.headers || {}).length} 个请求头`);
      const res = await api.probeDownload({
        url: parsed.url,
        headers: parsed.headers,
        proxy_url: parsed.proxy_url || proxyUrl || undefined,
        insecure_tls: parsed.insecure_tls || insecureTls,
      });
      applyProbe(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : '解析 cURL 失败');
    } finally {
      setProbing(false);
    }
  };

  const handleCreateSingle = async (e?: React.FormEvent) => {
    e?.preventDefault();
    const raw = urlInput.trim();
    if (!raw) return;
    setSubmitting(true);
    setError('');
    setNotice('');
    try {
      let targetUrl = raw;
      let reqHeaders = headers;
      if (raw.toLowerCase().startsWith('curl ')) {
        const parsed = await api.parseCurl(raw);
        targetUrl = parsed.url;
        reqHeaders = parsed.headers || {};
      }
      await api.createDownload({
        url: targetUrl,
        engine,
        root_id: rootId || undefined,
        filename: filename.trim() || undefined,
        save_subdir: saveSubdir.trim() || undefined,
        use_smart_category: useSmartCategory,
        threads,
        headers: Object.keys(reqHeaders).length ? reqHeaders : undefined,
        proxy_url: proxyUrl.trim() || undefined,
        insecure_tls: insecureTls,
        output_format: outputFormat,
        selected_variant: engine !== 'ytdlp' ? selectedVariant || undefined : undefined,
        selected_audio: selectedAudio || undefined,
        ytdlp_format: engine === 'ytdlp' ? selectedVariant || undefined : undefined,
        auto_cloud_mode: autoCloudMode,
        cloud_profile_id: autoCloudMode === 'enabled' ? cloudProfileId || undefined : undefined,
        cloud_target_dir: autoCloudMode === 'enabled' ? cloudTargetDir.trim() || undefined : undefined,
        auto_tg_mode: autoTgMode,
        tg_profile_id: autoTgMode === 'enabled' ? tgProfileId || undefined : undefined,
      });
      setUrlInput('');
      setFilename('');
      setProbeRes(null);
      setHeaders({});
      setNotice('已创建离线下载任务并开始调度');
    } catch (err) {
      setError(err instanceof Error ? err.message : '创建任务失败');
    } finally {
      setSubmitting(false);
    }
  };

  const handleCreateBatch = async () => {
    const urls = batchInput
      .split(/\r?\n/)
      .map((s) => s.trim())
      .filter((s) => s && !s.startsWith('#'));
    if (!urls.length) return;
    setSubmitting(true);
    setError('');
    setNotice('');
    try {
      const res = await api.batchCreateDownloads({
        urls,
        root_id: rootId || undefined,
        save_subdir: saveSubdir.trim() || undefined,
        use_smart_category: useSmartCategory,
        threads,
        output_format: outputFormat,
        auto_cloud_mode: autoCloudMode,
        cloud_profile_id: autoCloudMode === 'enabled' ? cloudProfileId || undefined : undefined,
        cloud_target_dir: autoCloudMode === 'enabled' ? cloudTargetDir.trim() || undefined : undefined,
        auto_tg_mode: autoTgMode,
        tg_profile_id: autoTgMode === 'enabled' ? tgProfileId || undefined : undefined,
      });
      setBatchInput('');
      setNotice(`已批量创建 ${res.created.length} 个离线下载任务${res.failed?.length ? `（${res.failed.length} 项失败）` : ''}`);
    } catch (err) {
      setError(err instanceof Error ? err.message : '批量创建失败');
    } finally {
      setSubmitting(false);
    }
  };

  const filteredTasks = tasks.filter((t) => {
    if (filter === 'active') {
      return ['queued', 'probing', 'downloading', 'merging', 'paused'].includes(t.status);
    }
    if (filter === 'completed') return t.status === 'completed';
    if (filter === 'failed') return t.status === 'failed' || t.status === 'canceled';
    return true;
  });

  const activeProfile = profiles.find((p) => p.id === cloudProfileId) || null;

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-bold text-slate-900 dark:text-white">离线下载</h1>
          <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
            1DM+ 级智能嗅探 · HTTP 多线程 / HLS (AES-128 & 伪装切片清洗) / DASH / yt-dlp + ffmpeg 无损混流 · 下载完自动转存 OpenList
          </p>
        </div>
        <button
          type="button"
          onClick={loadAll}
          className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
        >
          <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
          刷新
        </button>
      </div>

      {/* Composer Card */}
      <div className="space-y-4 rounded-2xl border border-slate-200 bg-white p-5 dark:border-slate-800 dark:bg-slate-900">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="inline-flex rounded-xl bg-slate-100 p-1 text-xs font-medium dark:bg-slate-800">
            {(
              [
                ['single', '单链接 / 智能嗅探', Search],
                ['batch', '批量链接', Layers],
                ['curl', '粘贴 cURL', Terminal],
              ] as const
            ).map(([id, label, Icon]) => (
              <button
                key={id}
                type="button"
                onClick={() => setInputMode(id)}
                className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 transition ${
                  inputMode === id
                    ? 'bg-white text-indigo-600 shadow-xs dark:bg-slate-900 dark:text-indigo-400'
                    : 'text-slate-600 hover:text-slate-900 dark:text-slate-400 dark:hover:text-white'
                }`}
              >
                <Icon className="h-3.5 w-3.5" />
                {label}
              </button>
            ))}
          </div>

          <button
            type="button"
            onClick={() => setShowAdvanced((v) => !v)}
            className="inline-flex items-center gap-1 text-xs font-medium text-slate-500 hover:text-indigo-600"
          >
            高级选项与云盘自动转存
            {showAdvanced ? <ChevronUp className="h-3.5 w-3.5" /> : <ChevronDown className="h-3.5 w-3.5" />}
          </button>
        </div>

        {inputMode === 'single' && (
          <form onSubmit={handleCreateSingle} className="space-y-3">
            <div className="flex flex-col gap-2 sm:flex-row">
              <input
                value={urlInput}
                onChange={(e) => setUrlInput(e.target.value)}
                placeholder="粘贴直链 / m3u8 / mpd / B站 / YouTube / 网页链接，或直接粘贴 Copy as cURL..."
                className="flex-1 rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5 text-sm outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-800"
              />
              <div className="flex shrink-0 gap-2">
                <button
                  type="button"
                  disabled={probing || !urlInput.trim()}
                  onClick={() => handleProbe()}
                  className="inline-flex items-center gap-1.5 rounded-xl border border-indigo-200 bg-indigo-50 px-3.5 py-2.5 text-sm font-medium text-indigo-700 hover:bg-indigo-100 disabled:opacity-50 dark:border-indigo-900 dark:bg-indigo-950/50 dark:text-indigo-300"
                >
                  <Sparkles className={`h-4 w-4 ${probing ? 'animate-pulse' : ''}`} />
                  {probing ? '嗅探中...' : '智能嗅探'}
                </button>
                <button
                  type="submit"
                  disabled={submitting || !urlInput.trim()}
                  className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-4 py-2.5 text-sm font-medium text-white shadow-xs hover:bg-indigo-500 disabled:opacity-50"
                >
                  <Plus className="h-4 w-4" />
                  {submitting ? '提交中...' : '开始下载'}
                </button>
              </div>
            </div>
          </form>
        )}

        {inputMode === 'batch' && (
          <div className="space-y-3">
            <textarea
              rows={4}
              value={batchInput}
              onChange={(e) => setBatchInput(e.target.value)}
              placeholder="每行粘贴一个下载地址（支持 # 开头注释行）..."
              className="w-full rounded-xl border border-slate-200 bg-slate-50 p-3 font-mono text-xs outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-800"
            />
            <div className="flex justify-end">
              <button
                type="button"
                disabled={submitting || !batchInput.trim()}
                onClick={handleCreateBatch}
                className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-500 disabled:opacity-50"
              >
                <Layers className="h-4 w-4" />
                批量加入离线队列
              </button>
            </div>
          </div>
        )}

        {inputMode === 'curl' && (
          <div className="space-y-3">
            <textarea
              rows={4}
              value={curlInput}
              onChange={(e) => setCurlInput(e.target.value)}
              placeholder="粘贴 Chrome/Edge 开发者工具 Network 中右键复制的 Copy as cURL (bash) 命令，自动提取 Cookie/Referer/Token 请求头..."
              className="w-full rounded-xl border border-slate-200 bg-slate-50 p-3 font-mono text-xs outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-800"
            />
            <div className="flex justify-end">
              <button
                type="button"
                disabled={probing || !curlInput.trim()}
                onClick={handleParseCurl}
                className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-500 disabled:opacity-50"
              >
                <Terminal className="h-4 w-4" />
                解析并智能嗅探
              </button>
            </div>
          </div>
        )}

        {/* Probe Preview Panel */}
        {probeRes && (
          <div className="space-y-3 rounded-xl border border-indigo-200/80 bg-indigo-50/40 p-4 dark:border-indigo-900/60 dark:bg-indigo-950/20">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2 text-xs">
                <span className="rounded-md bg-indigo-600 px-2 py-0.5 font-semibold uppercase text-white">
                  {probeRes.engine}
                </span>
                <span className="font-semibold text-slate-900 dark:text-white">{probeRes.title || probeRes.filename}</span>
                {probeRes.extension_fixed && (
                  <span className="rounded-md bg-emerald-100 px-2 py-0.5 font-medium text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300">
                    已按 Magic Bytes 自动纠正后缀 {probeRes.suggested_ext}
                  </span>
                )}
                {probeRes.encrypted && (
                  <span className="rounded-md bg-amber-100 px-2 py-0.5 font-medium text-amber-700 dark:bg-amber-950 dark:text-amber-300">
                    AES-128 加密流
                  </span>
                )}
              </div>
              <div className="flex items-center gap-3 text-xs text-slate-500 tabular-nums">
                {probeRes.total_size > 0 && <span>{formatBytes(probeRes.total_size)}</span>}
                {probeRes.duration ? <span>{formatDuration(probeRes.duration)}</span> : null}
                {probeRes.segment_count ? <span>{probeRes.segment_count} 切片</span> : null}
                <span>来源：{probeRes.detection_source}</span>
              </div>
            </div>

            {/* HTML sniffed media candidates */}
            {probeRes.media_candidates && probeRes.media_candidates.length > 0 && (
              <div className="space-y-1.5">
                <p className="text-xs font-medium text-slate-600 dark:text-slate-300">
                  从网页嗅探到 {probeRes.media_candidates.length} 个媒体资源（点击选中并再次嗅探）：
                </p>
                <div className="max-h-40 space-y-1 overflow-y-auto">
                  {probeRes.media_candidates.map((cand) => (
                    <button
                      key={cand.url}
                      type="button"
                      onClick={() => {
                        setUrlInput(cand.url);
                        handleProbe(cand.url);
                      }}
                      className="flex w-full items-center justify-between gap-2 rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-left text-xs hover:border-indigo-400 dark:border-slate-700 dark:bg-slate-900"
                    >
                      <span className="flex min-w-0 items-center gap-2">
                        <Film className="h-3.5 w-3.5 shrink-0 text-indigo-500" />
                        <span className="rounded bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] uppercase dark:bg-slate-800">
                          {cand.type}
                        </span>
                        <span className="truncate text-slate-700 dark:text-slate-200">{cand.label || cand.url}</span>
                      </span>
                      <span className="shrink-0 text-indigo-600">选用 →</span>
                    </button>
                  ))}
                </div>
              </div>
            )}

            {/* Variants & filename */}
            <div className="grid gap-3 sm:grid-cols-3">
              <label className="space-y-1">
                <span className="text-xs font-medium text-slate-500">保存文件名</span>
                <input
                  value={filename}
                  onChange={(e) => setFilename(e.target.value)}
                  className="w-full rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-900"
                />
              </label>

              {probeRes.variants && probeRes.variants.length > 0 && (
                <label className="space-y-1">
                  <span className="text-xs font-medium text-slate-500">清晰度 / 格式选择</span>
                  <select
                    value={selectedVariant}
                    onChange={(e) => setSelectedVariant(e.target.value)}
                    className="w-full rounded-xl border border-slate-200 bg-white px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-900"
                  >
                    {probeRes.variants.map((v) => (
                      <option key={v.id || v.url} value={probeRes.engine === 'ytdlp' ? v.id : v.url || v.id}>
                        {v.label} {v.file_size ? `(${formatBytes(v.file_size)})` : ''}
                      </option>
                    ))}
                  </select>
                </label>
              )}

              {(probeRes.engine === 'hls' || probeRes.engine === 'dash' || probeRes.engine === 'ytdlp') && (
                <label className="space-y-1">
                  <span className="text-xs font-medium text-slate-500">封装容器</span>
                  <select
                    value={outputFormat}
                    onChange={(e) => setOutputFormat(e.target.value)}
                    className="w-full rounded-xl border border-slate-200 bg-white px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-900"
                  >
                    <option value="mp4">MP4（推荐）</option>
                    <option value="mkv">MKV（兼容性强）</option>
                    <option value="ts">TS（原始流）</option>
                  </select>
                </label>
              )}
            </div>
          </div>
        )}

        {/* Quick Storage + Auto Cloud & Auto TG Bar */}
        <div className="grid gap-3 border-t border-slate-100 pt-3 sm:grid-cols-2 lg:grid-cols-5 dark:border-slate-800">
          <label className="space-y-1">
            <span className="text-xs font-medium text-slate-500">落盘根目录</span>
            <select
              value={rootId}
              onChange={(e) => setRootId(e.target.value)}
              className="w-full rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-800"
            >
              {roots.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name} ({r.id})
                </option>
              ))}
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-xs font-medium text-slate-500">子目录（留空自动分类）</span>
            <input
              value={saveSubdir}
              onChange={(e) => setSaveSubdir(e.target.value)}
              placeholder="例如 Movies/2026"
              className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-800"
            />
          </label>

          <label className="space-y-1">
            <span className="text-xs font-medium text-slate-500">下载完自动转存 OpenList</span>
            <select
              value={autoCloudMode}
              onChange={(e) => setAutoCloudMode(e.target.value as 'default' | 'enabled' | 'disabled')}
              className="w-full rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-800"
            >
              <option value="default">跟随全局规则</option>
              <option value="enabled">本次强制转存</option>
              <option value="disabled">本次不转存</option>
            </select>
          </label>

          <label className="space-y-1">
            <span className="text-xs font-medium text-slate-500">下载完自动推送 TG</span>
            <select
              value={autoTgMode}
              onChange={(e) => setAutoTgMode(e.target.value as 'default' | 'enabled' | 'disabled')}
              className="w-full rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-800"
            >
              <option value="default">跟随全局规则</option>
              <option value="enabled">本次强制推 TG</option>
              <option value="disabled">本次不推 TG</option>
            </select>
          </label>

          <label className="flex cursor-pointer items-center gap-2 self-end pb-1.5 text-xs text-slate-600 dark:text-slate-300">
            <input
              type="checkbox"
              checked={useSmartCategory}
              onChange={(e) => setUseSmartCategory(e.target.checked)}
              className="h-4 w-4 rounded text-indigo-600"
            />
            按类型自动建子目录
          </label>
        </div>

        {autoTgMode === 'enabled' && (
          <div className="rounded-xl border border-sky-200/70 bg-sky-50/40 p-3 dark:border-sky-900/50 dark:bg-sky-950/20">
            <label className="block space-y-1">
              <span className="text-xs font-medium text-slate-500">目标 Telegram 推送群组/频道</span>
              <select
                value={tgProfileId}
                onChange={(e) => setTgProfileId(e.target.value)}
                className="w-full rounded-xl border border-slate-200 bg-white px-2.5 py-1.5 text-xs sm:w-80 dark:border-slate-700 dark:bg-slate-900"
              >
                <option value="">使用默认 TG 推送目标</option>
                {tgProfiles.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name} ({p.chat_id})
                  </option>
                ))}
              </select>
            </label>
          </div>
        )}

        {/* Per-task OpenList Override */}
        {autoCloudMode === 'enabled' && (
          <div className="grid gap-3 rounded-xl border border-indigo-200/70 bg-indigo-50/40 p-3 sm:grid-cols-2 dark:border-indigo-900/50 dark:bg-indigo-950/20">
            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">目标 OpenList 实例</span>
              <select
                value={cloudProfileId}
                onChange={(e) => setCloudProfileId(e.target.value)}
                className="w-full rounded-xl border border-slate-200 bg-white px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-900"
              >
                <option value="">使用全局默认实例</option>
                {profiles.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
            </label>
            <div className="space-y-1">
              <span className="text-xs font-medium text-slate-500">目标云盘目录（留空用全局/实例默认）</span>
              <div className="flex gap-1.5">
                <input
                  value={cloudTargetDir}
                  onChange={(e) => setCloudTargetDir(e.target.value)}
                  placeholder="/阿里云盘/离线下载"
                  className="flex-1 rounded-xl border border-slate-200 bg-white px-3 py-1.5 font-mono text-xs dark:border-slate-700 dark:bg-slate-900"
                />
                {activeProfile && (
                  <button
                    type="button"
                    onClick={() => setOlBrowserOpen(true)}
                    className="inline-flex items-center gap-1 rounded-xl border border-slate-200 bg-white px-2.5 py-1.5 text-xs text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-200"
                  >
                    <FolderSearch className="h-3.5 w-3.5" />
                    浏览
                  </button>
                )}
              </div>
            </div>
          </div>
        )}

        {/* Advanced Options */}
        {showAdvanced && (
          <div className="grid gap-3 rounded-xl border border-slate-200 bg-slate-50/60 p-3 sm:grid-cols-4 dark:border-slate-800 dark:bg-slate-800/40">
            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">强制下载引擎</span>
              <select
                value={engine}
                onChange={(e) => setEngine(e.target.value as DownloadEngine)}
                className="w-full rounded-xl border border-slate-200 bg-white px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-900"
              >
                <option value="auto">自动识别 (推荐)</option>
                <option value="http">HTTP 多线程</option>
                <option value="hls">HLS (m3u8)</option>
                <option value="dash">DASH (mpd)</option>
                <option value="ytdlp">yt-dlp (视频站)</option>
              </select>
            </label>

            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">并发线程数 (1-32)</span>
              <input
                type="number"
                min={1}
                max={32}
                value={threads}
                onChange={(e) => setThreads(Number(e.target.value))}
                className="w-full rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-900"
              />
            </label>

            <label className="space-y-1">
              <span className="text-xs font-medium text-slate-500">单独代理 URL（可选）</span>
              <input
                value={proxyUrl}
                onChange={(e) => setProxyUrl(e.target.value)}
                placeholder="http://127.0.0.1:7890"
                className="w-full rounded-xl border border-slate-200 bg-white px-3 py-1.5 font-mono text-xs dark:border-slate-700 dark:bg-slate-900"
              />
            </label>

            <label className="flex cursor-pointer items-center gap-2 self-end pb-1.5 text-xs text-slate-600 dark:text-slate-300">
              <input
                type="checkbox"
                checked={insecureTls}
                onChange={(e) => setInsecureTls(e.target.checked)}
                className="h-4 w-4 rounded text-indigo-600"
              />
              跳过 TLS 证书校验
            </label>
          </div>
        )}

        {error && (
          <div className="rounded-xl border border-rose-200 bg-rose-50 px-3.5 py-2.5 text-xs text-rose-700 dark:border-rose-900 dark:bg-rose-950/40 dark:text-rose-300">
            {error}
          </div>
        )}
        {notice && (
          <div className="rounded-xl border border-emerald-200 bg-emerald-50 px-3.5 py-2.5 text-xs text-emerald-700 dark:border-emerald-900 dark:bg-emerald-950/40 dark:text-emerald-300">
            {notice}
          </div>
        )}
      </div>

      {/* Filter Pills */}
      <div className="flex flex-wrap items-center gap-2">
        {(
          [
            ['all', `全部 (${tasks.length})`],
            ['active', `进行中 (${tasks.filter((t) => ['queued', 'probing', 'downloading', 'merging', 'paused'].includes(t.status)).length})`],
            ['completed', `已完成 (${tasks.filter((t) => t.status === 'completed').length})`],
            ['failed', `失败/取消 (${tasks.filter((t) => t.status === 'failed' || t.status === 'canceled').length})`],
          ] as const
        ).map(([key, label]) => (
          <button
            key={key}
            type="button"
            onClick={() => setFilter(key)}
            className={`rounded-xl px-3 py-1.5 text-xs font-medium transition ${
              filter === key
                ? 'bg-indigo-600 text-white'
                : 'border border-slate-200 bg-white text-slate-600 hover:bg-slate-50 dark:border-slate-800 dark:bg-slate-900 dark:text-slate-300'
            }`}
          >
            {label}
          </button>
        ))}
      </div>

      {/* Tasks List */}
      {filteredTasks.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-200 bg-white px-6 py-14 text-center text-sm text-slate-400 dark:border-slate-800 dark:bg-slate-900">
          暂无离线下载任务，粘贴链接即可一键嗅探下载
        </div>
      ) : (
        <div className="space-y-3">
          {filteredTasks.map((task) => {
            const pct = Math.min(100, Math.max(0, Math.round(task.progress * 10) / 10));
            const isRunning = ['queued', 'probing', 'downloading', 'merging'].includes(task.status);
            return (
              <div
                key={task.id}
                className="space-y-2.5 rounded-2xl border border-slate-200 bg-white p-4 dark:border-slate-800 dark:bg-slate-900"
              >
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0 flex-1 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="rounded-md bg-slate-100 px-1.5 py-0.5 font-mono text-[10px] font-semibold uppercase text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                        {task.engine}
                      </span>
                      <span className="truncate text-sm font-semibold text-slate-900 dark:text-white">
                        {task.filename}
                      </span>
                      <StatusBadge status={task.status} />
                      {task.cleaned_segments ? (
                        <span className="rounded-md bg-violet-100 px-1.5 py-0.5 text-[10px] font-medium text-violet-700 dark:bg-violet-950 dark:text-violet-300">
                          已清洗 {task.cleaned_segments} 伪装切片
                        </span>
                      ) : null}
                    </div>
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-slate-500 tabular-nums dark:text-slate-400">
                      <span className="font-mono">
                        [{task.root_id}]/{task.relative_path || task.save_dir || ''}
                      </span>
                      {task.total_size > 0 && (
                        <span>
                          {formatBytes(task.downloaded_size)} / {formatBytes(task.total_size)}
                        </span>
                      )}
                      {task.total_segments ? (
                        <span>
                          切片 {task.completed_segments}/{task.total_segments}
                        </span>
                      ) : null}
                      {task.status === 'downloading' && task.speed > 0 && (
                        <span className="font-medium text-indigo-600 dark:text-indigo-400">
                          {formatSpeed(task.speed)}
                          {task.eta > 0 ? ` · 剩余 ${formatDuration(task.eta)}` : ''}
                        </span>
                      )}
                    </div>
                    {task.error_message && (
                      <p className="flex items-center gap-1 text-xs text-rose-600 dark:text-rose-400">
                        <ShieldAlert className="h-3.5 w-3.5 shrink-0" />
                        {task.error_message}
                      </p>
                    )}
                  </div>

                  <div className="flex shrink-0 items-center gap-1.5">
                    {isRunning && (
                      <button
                        type="button"
                        onClick={() => api.pauseDownload(task.id)}
                        title="暂停"
                        className="rounded-xl border border-slate-200 p-2 text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
                      >
                        <Pause className="h-4 w-4" />
                      </button>
                    )}
                    {task.status === 'paused' && (
                      <button
                        type="button"
                        onClick={() => api.resumeDownload(task.id)}
                        title="继续"
                        className="rounded-xl border border-indigo-200 bg-indigo-50 p-2 text-indigo-600 hover:bg-indigo-100 dark:border-indigo-900 dark:bg-indigo-950/50 dark:text-indigo-400"
                      >
                        <Play className="h-4 w-4" />
                      </button>
                    )}
                    {(task.status === 'failed' || task.status === 'canceled') && (
                      <button
                        type="button"
                        onClick={() => api.retryDownload(task.id)}
                        title="重试"
                        className="rounded-xl border border-amber-200 bg-amber-50 p-2 text-amber-700 hover:bg-amber-100 dark:border-amber-900 dark:bg-amber-950/50 dark:text-amber-300"
                      >
                        <RotateCcw className="h-4 w-4" />
                      </button>
                    )}
                    {task.status === 'completed' && task.relative_path && (
                      <>
                        <button
                          type="button"
                          onClick={() =>
                            setPreviewItem({
                              rootId: task.root_id,
                              path: task.relative_path,
                              name: task.filename,
                            })
                          }
                          title="在线预览"
                          className="inline-flex items-center gap-1 rounded-xl border border-slate-200 bg-white px-2.5 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-800 dark:text-slate-200"
                        >
                          <Eye className="h-3.5 w-3.5" />
                          预览
                        </button>
                        <button
                          type="button"
                          onClick={() =>
                            setTgModal({
                              open: true,
                              rootId: task.root_id,
                              paths: [task.relative_path],
                            })
                          }
                          title="推送到 Telegram 群组"
                          className="inline-flex items-center gap-1 rounded-xl border border-sky-200 bg-sky-50 px-2.5 py-1.5 text-xs font-medium text-sky-700 hover:bg-sky-100 dark:border-sky-900 dark:bg-sky-950/50 dark:text-sky-300"
                        >
                          <Send className="h-3.5 w-3.5" />
                          推 TG
                        </button>
                        <button
                          type="button"
                          onClick={() =>
                            setTransferModal({
                              open: true,
                              rootId: task.root_id,
                              paths: [task.relative_path],
                            })
                          }
                          title="转存到 OpenList 云盘"
                          className="inline-flex items-center gap-1 rounded-xl border border-indigo-200 bg-indigo-50 px-2.5 py-1.5 text-xs font-medium text-indigo-700 hover:bg-indigo-100 dark:border-indigo-900 dark:bg-indigo-950/50 dark:text-indigo-300"
                        >
                          <CloudUpload className="h-3.5 w-3.5" />
                          转存云盘
                        </button>
                        <a
                          href={api.downloadUrl(task.root_id, task.relative_path)}
                          download={task.filename}
                          title="下载到本地"
                          className="rounded-xl border border-slate-200 p-2 text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-300 dark:hover:bg-slate-800"
                        >
                          <Download className="h-4 w-4" />
                        </a>
                      </>
                    )}
                    <button
                      type="button"
                      onClick={() => {
                        const alsoDel =
                          task.status === 'completed' &&
                          window.confirm('是否同时删除已落盘的本地文件？（点“确定”删除记录和文件，点“取消”仅删记录）');
                        api.deleteDownload(task.id, alsoDel);
                      }}
                      title="删除任务"
                      className="rounded-xl border border-slate-200 p-2 text-slate-500 hover:border-rose-200 hover:bg-rose-50 hover:text-rose-600 dark:border-slate-700 dark:hover:border-rose-900 dark:hover:bg-rose-950/40"
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  </div>
                </div>

                {/* Progress Bar */}
                <div className="flex items-center gap-2.5">
                  <div className="h-1.5 flex-1 overflow-hidden rounded-full bg-slate-100 dark:bg-slate-800">
                    <div
                      className={`h-full rounded-full transition-all ${
                        task.status === 'completed'
                          ? 'bg-emerald-500'
                          : task.status === 'failed'
                            ? 'bg-rose-500'
                            : task.status === 'paused'
                              ? 'bg-amber-400'
                              : 'bg-indigo-600'
                      }`}
                      style={{ width: `${pct}%` }}
                    />
                  </div>
                  <span className="w-11 text-right font-mono text-[11px] text-slate-500 tabular-nums">{pct}%</span>
                </div>
              </div>
            );
          })}
        </div>
      )}

      {activeProfile && (
        <OpenListBrowserModal
          open={olBrowserOpen}
          onClose={() => setOlBrowserOpen(false)}
          profileId={activeProfile.id}
          profileName={activeProfile.name}
          initialPath={cloudTargetDir || activeProfile.default_target_dir || '/'}
          onSelect={setCloudTargetDir}
        />
      )}

      <OpenListTransferModal
        open={transferModal.open}
        onClose={() => setTransferModal((prev) => ({ ...prev, open: false }))}
        rootId={transferModal.rootId}
        paths={transferModal.paths}
        onSubmitted={() => onOpenCloudTransfers?.()}
      />

      <TgPushModal
        open={tgModal.open}
        onClose={() => setTgModal((prev) => ({ ...prev, open: false }))}
        rootId={tgModal.rootId}
        paths={tgModal.paths}
        onSubmitted={() => onOpenTGTransfers?.()}
      />

      <FilePreviewModal
        open={Boolean(previewItem)}
        item={previewItem}
        onClose={() => setPreviewItem(null)}
        onPushTG={(rid, p) => {
          setPreviewItem(null);
          setTgModal({ open: true, rootId: rid, paths: [p] });
        }}
        onTransferCloud={(rid, p) => {
          setPreviewItem(null);
          setTransferModal({ open: true, rootId: rid, paths: [p] });
        }}
      />
    </div>
  );
};

const StatusBadge: React.FC<{ status: DownloadTask['status'] }> = ({ status }) => {
  const map: Record<DownloadTask['status'], { label: string; cls: string }> = {
    queued: { label: '排队中', cls: 'bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-300' },
    probing: { label: '嗅探中', cls: 'bg-sky-100 text-sky-700 dark:bg-sky-950 dark:text-sky-300' },
    downloading: { label: '下载中', cls: 'bg-indigo-100 text-indigo-700 dark:bg-indigo-950 dark:text-indigo-300' },
    merging: { label: 'ffmpeg 混流中', cls: 'bg-violet-100 text-violet-700 dark:bg-violet-950 dark:text-violet-300' },
    paused: { label: '已暂停', cls: 'bg-amber-100 text-amber-700 dark:bg-amber-950 dark:text-amber-300' },
    completed: { label: '已完成', cls: 'bg-emerald-100 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300' },
    failed: { label: '失败', cls: 'bg-rose-100 text-rose-700 dark:bg-rose-950 dark:text-rose-300' },
    canceled: { label: '已取消', cls: 'bg-slate-100 text-slate-500 dark:bg-slate-800 dark:text-slate-400' },
  };
  const item = map[status] || map.queued;
  return (
    <span className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium ${item.cls}`}>
      {status === 'completed' && <CheckCircle2 className="h-3 w-3" />}
      {item.label}
    </span>
  );
};
