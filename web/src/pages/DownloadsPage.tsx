import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  CloudUpload,
  Cookie,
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
  SlidersHorizontal,
  Sparkles,
  Terminal,
  Trash2,
  X,
} from 'lucide-react';
import { FilePreviewModal, PreviewItem } from '../components/FilePreviewModal';
import { OpenListBrowserModal } from '../components/OpenListBrowserModal';
import { OpenListTransferModal } from '../components/OpenListTransferModal';
import { TgPushModal } from '../components/TgPushModal';
import {
  AdvancedSettings,
  DownloadEngine,
  DownloadTask,
  OpenListProfile,
  ProbeResult,
  SiteCookieItem,
  StorageRoot,
  TGProfile,
  api,
} from '../lib/api';
import { formatBytes, formatDuration, formatSpeed } from '../lib/format';
import { useServerEvents } from '../lib/ws';

interface HeaderRow {
  key: string;
  value: string;
}

const QUICK_HEADER_KEYS = new Set(['referer', 'user-agent', 'cookie', 'authorization']);

const YTDLP_FORMAT_PRESETS = [
  { label: '最高画质', value: 'bestvideo+bestaudio/best' },
  { label: '1080P MP4', value: 'bestvideo[height<=1080][ext=mp4]+bestaudio[ext=m4a]/best[height<=1080]/best' },
  { label: '720P', value: 'bestvideo[height<=720]+bestaudio/best[height<=720]' },
  { label: '仅音频', value: 'bestaudio/best' },
];

const YTDLP_EXTRA_PRESETS = [
  { label: '+ 嵌入中文字幕', snippet: '--write-subs --sub-langs "zh-Hans,zh-Hant,zh,en" --embed-subs' },
  { label: '+ 仅提取 MP3', snippet: '-x --audio-format mp3 --audio-quality 0' },
  { label: '+ 浏览器指纹伪装', snippet: '--impersonate chrome' },
  { label: '+ 写入封面与元数据', snippet: '--embed-thumbnail --add-metadata' },
];

interface Props {
  onOpenCloudTransfers?: () => void;
  onOpenTGTransfers?: () => void;
}

export const DownloadsPage: React.FC<Props> = ({ onOpenCloudTransfers, onOpenTGTransfers }) => {
  const [tasks, setTasks] = useState<DownloadTask[]>([]);
  const [roots, setRoots] = useState<StorageRoot[]>([]);
  const [profiles, setProfiles] = useState<OpenListProfile[]>([]);
  const [tgProfiles, setTgProfiles] = useState<TGProfile[]>([]);
  const [siteCookies, setSiteCookies] = useState<SiteCookieItem[]>([]);
  const [globalAdv, setGlobalAdv] = useState<AdvancedSettings | null>(null);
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

  // Basic task options
  const [rootId, setRootId] = useState('');
  const [filename, setFilename] = useState('');
  const [saveSubdir, setSaveSubdir] = useState('');
  const [useSmartCategory, setUseSmartCategory] = useState(true);

  // Per-task advanced options (only affect current download submission)
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [engine, setEngine] = useState<DownloadEngine>('auto');
  const [outputFormat, setOutputFormat] = useState<'' | 'mp4' | 'mkv' | 'ts'>('');
  const [selectedVariant, setSelectedVariant] = useState('');
  const [selectedAudio, setSelectedAudio] = useState('');
  const [threads, setThreads] = useState<number>(0); // 0 = follow global default
  const [speedLimitMBps, setSpeedLimitMBps] = useState<string>(''); // empty/0 = follow global
  const [duplicatePolicy, setDuplicatePolicy] = useState<'' | 'rename' | 'overwrite' | 'skip'>('');
  const [maxRetries, setMaxRetries] = useState<number>(0); // 0 = follow global
  const [skipBadSegsMode, setSkipBadSegsMode] = useState<'default' | 'enabled' | 'disabled'>('default');
  const [proxyUrl, setProxyUrl] = useState('');
  const [insecureTls, setInsecureTls] = useState(false);
  const [startPaused, setStartPaused] = useState(false);

  // Per-task HTTP headers & Cookie options
  const [headerReferer, setHeaderReferer] = useState('');
  const [headerUA, setHeaderUA] = useState('');
  const [headerCookie, setHeaderCookie] = useState('');
  const [headerAuth, setHeaderAuth] = useState('');
  const [extraHeaders, setExtraHeaders] = useState<HeaderRow[]>([]);
  const [cookieId, setCookieId] = useState(''); // '' = auto by domain, 'none' = disable, or site cookie id

  // Per-task yt-dlp options
  const [ytdlpFormat, setYtdlpFormat] = useState('');
  const [ytdlpExtraArgs, setYtdlpExtraArgs] = useState('');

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
      const [dlRes, rootsRes, olRes, tgRes, ckRes, advRes] = await Promise.all([
        api.listDownloads('all'),
        api.listRoots(),
        api.listOpenListProfiles().catch(() => ({ profiles: [] as OpenListProfile[] })),
        api.listTGProfiles().catch(() => ({ profiles: [] as TGProfile[] })),
        api.listCookies().catch(() => ({ cookies: [] as SiteCookieItem[] })),
        api.getAdvancedSettings().catch(() => null),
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
      setSiteCookies(ckRes.cookies || []);
      if (advRes?.settings) setGlobalAdv(advRes.settings);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载离线下载列表失败');
    } finally {
      setLoading(false);
    }
  }, []);

  const buildRequestHeaders = useCallback((): Record<string, string> => {
    const out: Record<string, string> = {};
    for (const row of extraHeaders) {
      const k = row.key.trim();
      const v = row.value.trim();
      if (k && v) out[k] = v;
    }
    if (headerReferer.trim()) out['Referer'] = headerReferer.trim();
    if (headerUA.trim()) out['User-Agent'] = headerUA.trim();
    if (headerCookie.trim()) out['Cookie'] = headerCookie.trim();
    if (headerAuth.trim()) out['Authorization'] = headerAuth.trim();
    return out;
  }, [extraHeaders, headerAuth, headerCookie, headerReferer, headerUA]);

  const applyParsedHeaders = useCallback((parsedHeaders?: Record<string, string>) => {
    if (!parsedHeaders) return;
    const extras: HeaderRow[] = [];
    for (const [k, v] of Object.entries(parsedHeaders)) {
      const lk = k.trim().toLowerCase();
      if (!lk || !v) continue;
      if (lk === 'referer') setHeaderReferer(v);
      else if (lk === 'user-agent') setHeaderUA(v);
      else if (lk === 'cookie') setHeaderCookie(v);
      else if (lk === 'authorization') setHeaderAuth(v);
      else if (!QUICK_HEADER_KEYS.has(lk)) extras.push({ key: k.trim(), value: v });
    }
    setExtraHeaders(extras);
  }, []);

  const resetAdvancedOptions = useCallback(() => {
    setFilename('');
    setEngine('auto');
    setOutputFormat('');
    setThreads(0);
    setSpeedLimitMBps('');
    setDuplicatePolicy('');
    setMaxRetries(0);
    setSkipBadSegsMode('default');
    setProxyUrl('');
    setInsecureTls(false);
    setStartPaused(false);
    setHeaderReferer('');
    setHeaderUA('');
    setHeaderCookie('');
    setHeaderAuth('');
    setExtraHeaders([]);
    setCookieId('');
    setYtdlpFormat('');
    setYtdlpExtraArgs('');
  }, []);

  const parsedSpeedLimitBytes = useMemo(() => {
    const n = Number(speedLimitMBps);
    if (!Number.isFinite(n) || n <= 0) return 0;
    return Math.round(n * 1024 * 1024);
  }, [speedLimitMBps]);

  const customAdvancedCount = useMemo(() => {
    let count = 0;
    if (filename.trim()) count++;
    if (engine !== 'auto') count++;
    if (outputFormat !== '') count++;
    if (threads > 0) count++;
    if (parsedSpeedLimitBytes > 0) count++;
    if (duplicatePolicy !== '') count++;
    if (maxRetries > 0) count++;
    if (skipBadSegsMode !== 'default') count++;
    if (proxyUrl.trim()) count++;
    if (insecureTls) count++;
    if (startPaused) count++;
    if (headerReferer.trim()) count++;
    if (headerUA.trim()) count++;
    if (headerCookie.trim()) count++;
    if (headerAuth.trim()) count++;
    count += extraHeaders.filter((r) => r.key.trim() && r.value.trim()).length;
    if (cookieId !== '') count++;
    if (ytdlpFormat.trim()) count++;
    if (ytdlpExtraArgs.trim()) count++;
    return count;
  }, [
    cookieId,
    duplicatePolicy,
    engine,
    extraHeaders,
    filename,
    headerAuth,
    headerCookie,
    headerReferer,
    headerUA,
    insecureTls,
    maxRetries,
    outputFormat,
    parsedSpeedLimitBytes,
    proxyUrl,
    skipBadSegsMode,
    startPaused,
    threads,
    ytdlpExtraArgs,
    ytdlpFormat,
  ]);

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
    setFilename((prev) => prev.trim() || res.filename || '');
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
      const currentHeaders = buildRequestHeaders();
      if (raw.toLowerCase().startsWith('curl ')) {
        const parsed = await api.parseCurl(raw);
        setUrlInput(parsed.url);
        applyParsedHeaders(parsed.headers);
        if (parsed.proxy_url) setProxyUrl(parsed.proxy_url);
        if (parsed.insecure_tls) setInsecureTls(true);
        const mergedHeaders = { ...currentHeaders, ...(parsed.headers || {}) };
        const res = await api.probeDownload({
          url: parsed.url,
          headers: Object.keys(mergedHeaders).length ? mergedHeaders : undefined,
          proxy_url: parsed.proxy_url || proxyUrl.trim() || undefined,
          insecure_tls: parsed.insecure_tls || insecureTls,
          force_engine: engine === 'auto' ? undefined : engine,
          cookie_id: cookieId || undefined,
          ytdlp_extra_args: ytdlpExtraArgs.trim() || undefined,
        });
        applyProbe(res);
      } else {
        const res = await api.probeDownload({
          url: raw,
          headers: Object.keys(currentHeaders).length ? currentHeaders : undefined,
          proxy_url: proxyUrl.trim() || undefined,
          insecure_tls: insecureTls,
          force_engine: engine === 'auto' ? undefined : engine,
          cookie_id: cookieId || undefined,
          ytdlp_extra_args: ytdlpExtraArgs.trim() || undefined,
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
      applyParsedHeaders(parsed.headers);
      if (parsed.proxy_url) setProxyUrl(parsed.proxy_url);
      if (parsed.insecure_tls) setInsecureTls(true);
      setInputMode('single');
      setShowAdvanced(true);
      setNotice(`已解析 cURL：提取了 ${Object.keys(parsed.headers || {}).length} 个请求头，已同步至高级设置`);
      const res = await api.probeDownload({
        url: parsed.url,
        headers: parsed.headers,
        proxy_url: parsed.proxy_url || proxyUrl.trim() || undefined,
        insecure_tls: parsed.insecure_tls || insecureTls,
        force_engine: engine === 'auto' ? undefined : engine,
        cookie_id: cookieId || undefined,
        ytdlp_extra_args: ytdlpExtraArgs.trim() || undefined,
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
      let reqHeaders = buildRequestHeaders();
      let reqProxy = proxyUrl.trim();
      let reqInsecure = insecureTls;
      if (raw.toLowerCase().startsWith('curl ')) {
        const parsed = await api.parseCurl(raw);
        targetUrl = parsed.url;
        reqHeaders = { ...(parsed.headers || {}), ...reqHeaders };
        if (!reqProxy && parsed.proxy_url) reqProxy = parsed.proxy_url;
        if (parsed.insecure_tls) reqInsecure = true;
      }
      const effectiveYtdlpFmt =
        ytdlpFormat.trim() || (engine === 'ytdlp' ? selectedVariant.trim() : '');
      await api.createDownload({
        url: targetUrl,
        engine,
        root_id: rootId || undefined,
        filename: filename.trim() || undefined,
        save_subdir: saveSubdir.trim() || undefined,
        use_smart_category: useSmartCategory,
        threads: threads > 0 ? threads : undefined,
        speed_limit: parsedSpeedLimitBytes > 0 ? parsedSpeedLimitBytes : undefined,
        headers: Object.keys(reqHeaders).length ? reqHeaders : undefined,
        proxy_url: reqProxy || undefined,
        insecure_tls: reqInsecure,
        output_format: outputFormat || undefined,
        selected_variant: engine !== 'ytdlp' ? selectedVariant || undefined : undefined,
        selected_audio: selectedAudio || undefined,
        ytdlp_format: effectiveYtdlpFmt || undefined,
        ytdlp_extra_args: ytdlpExtraArgs.trim() || undefined,
        cookie_id: cookieId || undefined,
        duplicate_policy: duplicatePolicy || undefined,
        max_retries: maxRetries > 0 ? maxRetries : undefined,
        allow_skip_bad_segs: skipBadSegsMode === 'default' ? undefined : skipBadSegsMode === 'enabled',
        auto_start: !startPaused,
        auto_cloud_mode: autoCloudMode,
        cloud_profile_id: autoCloudMode === 'enabled' ? cloudProfileId || undefined : undefined,
        cloud_target_dir: autoCloudMode === 'enabled' ? cloudTargetDir.trim() || undefined : undefined,
        auto_tg_mode: autoTgMode,
        tg_profile_id: autoTgMode === 'enabled' ? tgProfileId || undefined : undefined,
      });
      setUrlInput('');
      setFilename('');
      setProbeRes(null);
      setNotice(startPaused ? '已创建离线下载任务（处于暂停状态，可在列表手动开始）' : '已创建离线下载任务并开始调度');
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
      const reqHeaders = buildRequestHeaders();
      const res = await api.batchCreateDownloads({
        urls,
        engine,
        root_id: rootId || undefined,
        save_subdir: saveSubdir.trim() || undefined,
        use_smart_category: useSmartCategory,
        threads: threads > 0 ? threads : undefined,
        speed_limit: parsedSpeedLimitBytes > 0 ? parsedSpeedLimitBytes : undefined,
        headers: Object.keys(reqHeaders).length ? reqHeaders : undefined,
        proxy_url: proxyUrl.trim() || undefined,
        insecure_tls: insecureTls,
        output_format: outputFormat || undefined,
        ytdlp_format: ytdlpFormat.trim() || undefined,
        ytdlp_extra_args: ytdlpExtraArgs.trim() || undefined,
        cookie_id: cookieId || undefined,
        duplicate_policy: duplicatePolicy || undefined,
        max_retries: maxRetries > 0 ? maxRetries : undefined,
        allow_skip_bad_segs: skipBadSegsMode === 'default' ? undefined : skipBadSegsMode === 'enabled',
        auto_start: !startPaused,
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
            className={`inline-flex items-center gap-1.5 rounded-xl border px-3 py-1.5 text-xs font-medium transition ${
              showAdvanced || customAdvancedCount > 0
                ? 'border-indigo-200 bg-indigo-50 text-indigo-700 hover:bg-indigo-100 dark:border-indigo-900 dark:bg-indigo-950/50 dark:text-indigo-300'
                : 'border-slate-200 bg-white text-slate-600 hover:border-indigo-200 hover:text-indigo-600 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300'
            }`}
          >
            <SlidersHorizontal className="h-3.5 w-3.5" />
            高级设置
            {customAdvancedCount > 0 && (
              <span className="rounded-full bg-indigo-600 px-1.5 py-0.5 text-[10px] font-bold leading-none text-white">
                {customAdvancedCount}
              </span>
            )}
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
                    onChange={(e) => setOutputFormat(e.target.value as '' | 'mp4' | 'mkv' | 'ts')}
                    className="w-full rounded-xl border border-slate-200 bg-white px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-900"
                  >
                    <option value="">跟随全局 ({(globalAdv?.default_stream_format || 'mp4').toUpperCase()})</option>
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

        {/* Advanced Options (Per-task custom parameters) */}
        {showAdvanced && (
          <div className="space-y-4 rounded-2xl border border-indigo-200/80 bg-slate-50/80 p-4 dark:border-indigo-900/50 dark:bg-slate-800/40">
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200/80 pb-2.5 dark:border-slate-700/70">
              <div className="flex items-center gap-2">
                <SlidersHorizontal className="h-4 w-4 text-indigo-600 dark:text-indigo-400" />
                <span className="text-xs font-semibold text-slate-800 dark:text-slate-100">
                  当前任务高级参数（单链 / 批量共用，不影响全局默认设置）
                </span>
              </div>
              {customAdvancedCount > 0 && (
                <button
                  type="button"
                  onClick={resetAdvancedOptions}
                  className="inline-flex items-center gap-1 rounded-lg px-2 py-1 text-xs font-medium text-slate-500 transition hover:bg-rose-50 hover:text-rose-600 dark:text-slate-400 dark:hover:bg-rose-950/40 dark:hover:text-rose-400"
                >
                  <RotateCcw className="h-3.5 w-3.5" />
                  重置默认 ({customAdvancedCount})
                </button>
              )}
            </div>

            {/* Section 1: Basic & Transfer Controls */}
            <div className="space-y-2.5">
              <div className="text-[11px] font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400">
                1. 基础与传输控制
              </div>
              <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                {inputMode !== 'batch' && (
                  <label className="space-y-1">
                    <span className="text-xs font-medium text-slate-500">自定义保存文件名（可选）</span>
                    <input
                      value={filename}
                      onChange={(e) => setFilename(e.target.value)}
                      placeholder="留空由嗅探器自动识别"
                      className="w-full rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-900"
                    />
                  </label>
                )}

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
                  <span className="text-xs font-medium text-slate-500">
                    并发线程数 (0 跟随全局 {globalAdv?.default_threads ?? 8})
                  </span>
                  <input
                    type="number"
                    min={0}
                    max={32}
                    value={threads}
                    onChange={(e) => setThreads(Math.max(0, Math.min(32, Number(e.target.value) || 0)))}
                    className="w-full rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-900"
                  />
                </label>

                <label className="space-y-1">
                  <span className="text-xs font-medium text-slate-500">单任务限速 (MB/s，留空跟随全局)</span>
                  <input
                    type="number"
                    min={0}
                    step="0.5"
                    value={speedLimitMBps}
                    onChange={(e) => setSpeedLimitMBps(e.target.value)}
                    placeholder="0 或留空为不限"
                    className="w-full rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-900"
                  />
                </label>

                <label className="space-y-1">
                  <span className="text-xs font-medium text-slate-500">流媒体封装容器</span>
                  <select
                    value={outputFormat}
                    onChange={(e) => setOutputFormat(e.target.value as '' | 'mp4' | 'mkv' | 'ts')}
                    className="w-full rounded-xl border border-slate-200 bg-white px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-900"
                  >
                    <option value="">跟随全局 ({(globalAdv?.default_stream_format || 'mp4').toUpperCase()})</option>
                    <option value="mp4">MP4（推荐）</option>
                    <option value="mkv">MKV（兼容性强）</option>
                    <option value="ts">TS（原始流）</option>
                  </select>
                </label>

                <label className="space-y-1">
                  <span className="text-xs font-medium text-slate-500">同名文件冲突策略</span>
                  <select
                    value={duplicatePolicy}
                    onChange={(e) => setDuplicatePolicy(e.target.value as '' | 'rename' | 'overwrite' | 'skip')}
                    className="w-full rounded-xl border border-slate-200 bg-white px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-900"
                  >
                    <option value="">跟随全局</option>
                    <option value="rename">自动重命名</option>
                    <option value="overwrite">覆盖已有文件</option>
                    <option value="skip">跳过同名文件</option>
                  </select>
                </label>

                <label className="space-y-1">
                  <span className="text-xs font-medium text-slate-500">
                    最大重试次数 (0 跟随全局 {globalAdv?.max_retries ?? 4})
                  </span>
                  <input
                    type="number"
                    min={0}
                    max={20}
                    value={maxRetries}
                    onChange={(e) => setMaxRetries(Math.max(0, Math.min(20, Number(e.target.value) || 0)))}
                    className="w-full rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-900"
                  />
                </label>

                <label className="space-y-1">
                  <span className="text-xs font-medium text-slate-500">HLS 坏切片容错</span>
                  <select
                    value={skipBadSegsMode}
                    onChange={(e) => setSkipBadSegsMode(e.target.value as 'default' | 'enabled' | 'disabled')}
                    className="w-full rounded-xl border border-slate-200 bg-white px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-900"
                  >
                    <option value="default">跟随全局</option>
                    <option value="enabled">允许跳过少量坏切片</option>
                    <option value="disabled">严格完整（不跳过）</option>
                  </select>
                </label>

                <label className="space-y-1 sm:col-span-2">
                  <span className="text-xs font-medium text-slate-500">单独代理 URL（HTTP / SOCKS5，留空跟随全局）</span>
                  <input
                    value={proxyUrl}
                    onChange={(e) => setProxyUrl(e.target.value)}
                    placeholder="http://127.0.0.1:7890 或 socks5://127.0.0.1:1080"
                    className="w-full rounded-xl border border-slate-200 bg-white px-3 py-1.5 font-mono text-xs dark:border-slate-700 dark:bg-slate-900"
                  />
                </label>

                <div className="flex flex-wrap items-center gap-4 self-end pb-1.5 sm:col-span-2">
                  <label className="flex cursor-pointer items-center gap-2 text-xs text-slate-600 dark:text-slate-300">
                    <input
                      type="checkbox"
                      checked={insecureTls}
                      onChange={(e) => setInsecureTls(e.target.checked)}
                      className="h-4 w-4 rounded text-indigo-600"
                    />
                    跳过 TLS 证书校验
                  </label>
                  <label className="flex cursor-pointer items-center gap-2 text-xs text-slate-600 dark:text-slate-300">
                    <input
                      type="checkbox"
                      checked={startPaused}
                      onChange={(e) => setStartPaused(e.target.checked)}
                      className="h-4 w-4 rounded text-indigo-600"
                    />
                    添加后先暂停（稍后手动开始）
                  </label>
                </div>
              </div>
            </div>

            {/* Section 2: HTTP Headers & Authentication / Site Cookies */}
            <div className="space-y-2.5 border-t border-slate-200/80 pt-3 dark:border-slate-700/70">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400">
                  <Cookie className="h-3.5 w-3.5 text-amber-500" />
                  2. 请求头与身份认证（防盗链 / Cookie）
                </span>
                <button
                  type="button"
                  onClick={() => setExtraHeaders((prev) => [...prev, { key: '', value: '' }])}
                  className="inline-flex items-center gap-1 rounded-lg border border-slate-200 bg-white px-2 py-1 text-[11px] font-medium text-slate-600 hover:border-indigo-300 hover:text-indigo-600 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
                >
                  <Plus className="h-3 w-3" />
                  添加自定义 Header
                </button>
              </div>

              <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                <label className="space-y-1">
                  <span className="text-xs font-medium text-slate-500">Referer</span>
                  <input
                    value={headerReferer}
                    onChange={(e) => setHeaderReferer(e.target.value)}
                    placeholder="https://example.com/"
                    className="w-full rounded-xl border border-slate-200 bg-white px-3 py-1.5 font-mono text-xs dark:border-slate-700 dark:bg-slate-900"
                  />
                </label>

                <label className="space-y-1">
                  <span className="text-xs font-medium text-slate-500">User-Agent（留空用全局默认）</span>
                  <input
                    value={headerUA}
                    onChange={(e) => setHeaderUA(e.target.value)}
                    placeholder="Mozilla/5.0 ..."
                    className="w-full rounded-xl border border-slate-200 bg-white px-3 py-1.5 font-mono text-xs dark:border-slate-700 dark:bg-slate-900"
                  />
                </label>

                <label className="space-y-1">
                  <span className="text-xs font-medium text-slate-500">站点 Cookie 文件（yt-dlp）</span>
                  <select
                    value={cookieId}
                    onChange={(e) => setCookieId(e.target.value)}
                    className="w-full rounded-xl border border-slate-200 bg-white px-2.5 py-1.5 text-xs dark:border-slate-700 dark:bg-slate-900"
                  >
                    <option value="">自动按域名匹配（默认）</option>
                    <option value="none">本次禁用站点 Cookie</option>
                    {siteCookies.map((c) => (
                      <option key={c.id} value={c.id}>
                        {c.name} ({c.domain})
                      </option>
                    ))}
                  </select>
                </label>

                <label className="space-y-1 sm:col-span-2 lg:col-span-2">
                  <span className="text-xs font-medium text-slate-500">Cookie 请求头（可选，适用于 HTTP / HLS / yt-dlp）</span>
                  <input
                    value={headerCookie}
                    onChange={(e) => setHeaderCookie(e.target.value)}
                    placeholder="key1=value1; key2=value2"
                    className="w-full rounded-xl border border-slate-200 bg-white px-3 py-1.5 font-mono text-xs dark:border-slate-700 dark:bg-slate-900"
                  />
                </label>

                <label className="space-y-1">
                  <span className="text-xs font-medium text-slate-500">Authorization（Bearer / Basic）</span>
                  <input
                    value={headerAuth}
                    onChange={(e) => setHeaderAuth(e.target.value)}
                    placeholder="Bearer xxxxx"
                    className="w-full rounded-xl border border-slate-200 bg-white px-3 py-1.5 font-mono text-xs dark:border-slate-700 dark:bg-slate-900"
                  />
                </label>
              </div>

              {extraHeaders.length > 0 && (
                <div className="space-y-2 pt-1">
                  {extraHeaders.map((row, idx) => (
                    <div key={idx} className="flex items-center gap-2">
                      <input
                        value={row.key}
                        onChange={(e) =>
                          setExtraHeaders((prev) =>
                            prev.map((item, i) => (i === idx ? { ...item, key: e.target.value } : item)),
                          )
                        }
                        placeholder="Header 名称（如 Origin / X-Token）"
                        className="w-44 rounded-xl border border-slate-200 bg-white px-3 py-1.5 font-mono text-xs dark:border-slate-700 dark:bg-slate-900"
                      />
                      <input
                        value={row.value}
                        onChange={(e) =>
                          setExtraHeaders((prev) =>
                            prev.map((item, i) => (i === idx ? { ...item, value: e.target.value } : item)),
                          )
                        }
                        placeholder="Header 值"
                        className="flex-1 rounded-xl border border-slate-200 bg-white px-3 py-1.5 font-mono text-xs dark:border-slate-700 dark:bg-slate-900"
                      />
                      <button
                        type="button"
                        onClick={() => setExtraHeaders((prev) => prev.filter((_, i) => i !== idx))}
                        title="移除此请求头"
                        className="rounded-lg p-1.5 text-slate-400 hover:bg-rose-50 hover:text-rose-600 dark:hover:bg-rose-950/40"
                      >
                        <X className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </div>

            {/* Section 3: yt-dlp Advanced Parameters */}
            <div className="space-y-2.5 border-t border-slate-200/80 pt-3 dark:border-slate-700/70">
              <div className="text-[11px] font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400">
                3. yt-dlp 进阶参数（视频站专用）
              </div>
              <div className="grid gap-3 lg:grid-cols-2">
                <div className="space-y-1.5">
                  <span className="text-xs font-medium text-slate-500">自定义格式表达式（-f，留空使用嗅探或默认最佳）</span>
                  <input
                    value={ytdlpFormat}
                    onChange={(e) => setYtdlpFormat(e.target.value)}
                    placeholder="例如 bestvideo[height<=1080]+bestaudio/best"
                    className="w-full rounded-xl border border-slate-200 bg-white px-3 py-1.5 font-mono text-xs dark:border-slate-700 dark:bg-slate-900"
                  />
                  <div className="flex flex-wrap gap-1.5">
                    {YTDLP_FORMAT_PRESETS.map((p) => (
                      <button
                        key={p.label}
                        type="button"
                        onClick={() => setYtdlpFormat(p.value)}
                        className="rounded-md border border-slate-200 bg-white px-2 py-0.5 text-[11px] text-slate-600 hover:border-indigo-300 hover:text-indigo-600 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
                      >
                        {p.label}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="space-y-1.5">
                  <span className="text-xs font-medium text-slate-500">
                    附加 yt-dlp 命令行参数（支持引号，禁止 --exec / -o / -P）
                  </span>
                  <input
                    value={ytdlpExtraArgs}
                    onChange={(e) => setYtdlpExtraArgs(e.target.value)}
                    placeholder='--write-subs --sub-langs "zh-Hans,en" --embed-subs'
                    className="w-full rounded-xl border border-slate-200 bg-white px-3 py-1.5 font-mono text-xs dark:border-slate-700 dark:bg-slate-900"
                  />
                  <div className="flex flex-wrap gap-1.5">
                    {YTDLP_EXTRA_PRESETS.map((p) => (
                      <button
                        key={p.label}
                        type="button"
                        onClick={() =>
                          setYtdlpExtraArgs((prev) =>
                            prev.includes(p.snippet) ? prev : prev.trim() ? `${prev.trim()} ${p.snippet}` : p.snippet,
                          )
                        }
                        className="rounded-md border border-slate-200 bg-white px-2 py-0.5 text-[11px] text-slate-600 hover:border-indigo-300 hover:text-indigo-600 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
                      >
                        {p.label}
                      </button>
                    ))}
                  </div>
                </div>
              </div>
            </div>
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
                      {task.speed_limit > 0 && (
                        <span className="rounded-md bg-amber-100 px-1.5 py-0.5 text-[10px] font-medium text-amber-700 dark:bg-amber-950 dark:text-amber-300">
                          限速 {formatSpeed(task.speed_limit)}
                        </span>
                      )}
                      {task.proxy_url && (
                        <span className="rounded-md bg-sky-100 px-1.5 py-0.5 text-[10px] font-medium text-sky-700 dark:bg-sky-950 dark:text-sky-300">
                          自定义代理
                        </span>
                      )}
                      {task.headers && Object.keys(task.headers).length > 0 && (
                        <span className="rounded-md bg-slate-100 px-1.5 py-0.5 text-[10px] font-medium text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                          {Object.keys(task.headers).length} 个自定义头
                        </span>
                      )}
                      {task.ytdlp_extra_args && (
                        <span
                          title={task.ytdlp_extra_args}
                          className="rounded-md bg-indigo-100 px-1.5 py-0.5 text-[10px] font-medium text-indigo-700 dark:bg-indigo-950 dark:text-indigo-300"
                        >
                          自定义 yt-dlp 参数
                        </span>
                      )}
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
