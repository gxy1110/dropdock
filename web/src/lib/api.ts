export interface PingResponse {
  server_id: string;
  server_name: string;
  version: string;
  protocol: number;
  features?: string[];
  default_wan_chunk_mb: number;
  default_lan_chunk_mb: number;
  max_chunk_size_mb: number;
  session_ttl_hours: number;
  invalidate_on_restart: boolean;
  server_time: number;
}

export interface StorageRoot {
  id: string;
  name: string;
  total_bytes: number;
  free_bytes: number;
}

export interface FileEntry {
  name: string;
  path: string;
  is_dir: boolean;
  size: number;
  mtime: number;
}

export interface TrashItem {
  id: string;
  root_id: string;
  original_path: string;
  name: string;
  is_dir: boolean;
  size: number;
  deleted_at: number;
  expires_at: number;
}

export interface UploadSessionStatus {
  upload_id: string;
  root_id: string;
  target_dir: string;
  filename: string;
  file_size: number;
  chunk_size: number;
  total_chunks: number;
  uploaded_chunks: number[];
  uploaded_bytes: number;
  conflict_policy: 'rename' | 'overwrite' | 'skip';
  status: 'active' | 'completed' | 'canceled' | 'expired';
  final_path?: string;
  resumed?: boolean;
  created_at: number;
  updated_at: number;
  expires_at: number;
}

export interface ShareLinkItem {
  id: string;
  code: string;
  type: 'collect' | 'share';
  root_id: string;
  rel_path: string;
  has_password: boolean;
  allow_list: boolean;
  max_file_size: number;
  max_total_size: number;
  used_total_size: number;
  max_downloads: number;
  download_count: number;
  expires_at: number;
  created_at: number;
  is_dir: boolean;
}

export interface PublicLinkInfo {
  code: string;
  type: 'collect' | 'share';
  name: string;
  is_dir: boolean;
  has_password: boolean;
  allow_list: boolean;
  max_file_size: number;
  max_total_size: number;
  used_total_size: number;
  max_downloads: number;
  download_count: number;
  expires_at: number;
  server_name: string;
}

export interface RuntimeSettings {
  server_id: string;
  server_name: string;
  trash_enabled: boolean;
  trash_ttl_days: number;
  upload_ttl_days: number;
  default_wan_chunk_mb: number;
  default_lan_chunk_mb: number;
  session_ttl_hours: number;
  invalidate_on_restart: boolean;
}

export interface AuthMeResponse {
  authenticated: boolean;
  issued_at: number;
  expires_at: number;
  server_id: string;
  server_name: string;
  session_ttl_hours: number;
  invalidate_on_restart: boolean;
}

export interface SettingsResponse {
  runtime: RuntimeSettings;
  max_chunk_size_mb: number;
  locked_roots: Array<{ id: string; name: string; path: string }>;
  version: string;
}

// ---------- Offline Downloads (Merged StreamDock Engine) ----------

export type DownloadEngine = 'auto' | 'http' | 'hls' | 'dash' | 'ytdlp';
export type DownloadStatus =
  | 'queued'
  | 'probing'
  | 'downloading'
  | 'merging'
  | 'paused'
  | 'completed'
  | 'failed'
  | 'canceled';

export interface StreamVariant {
  id: string;
  label: string;
  url?: string;
  resolution?: string;
  bandwidth?: number;
  codecs?: string;
  ext?: string;
  file_size?: number;
  audio_group?: string;
  is_audio?: boolean;
}

export interface MediaCandidate {
  url: string;
  type: string;
  label: string;
  ext?: string;
  source_tag?: string;
}

export interface ProbeResult {
  url: string;
  final_url: string;
  engine: DownloadEngine;
  kind: string;
  filename: string;
  original_filename?: string;
  suggested_ext?: string;
  extension_fixed?: boolean;
  mime_type: string;
  detection_source: string;
  category: string;
  total_size: number;
  supports_range: boolean;
  duration?: number;
  title?: string;
  thumbnail?: string;
  encrypted?: boolean;
  segment_count?: number;
  is_live?: boolean;
  variants?: StreamVariant[];
  audio_tracks?: StreamVariant[];
  media_candidates?: MediaCandidate[];
  warnings?: string[];
}

export interface ParsedCurl {
  url: string;
  headers: Record<string, string>;
  proxy_url?: string;
  insecure_tls?: boolean;
}

export interface DownloadTask {
  id: string;
  url: string;
  final_url: string;
  engine: DownloadEngine;
  status: DownloadStatus;
  root_id: string;
  filename: string;
  save_dir: string;
  output_path: string;
  relative_path: string;
  category: string;
  mime_type: string;
  detected_ext: string;
  detection_source: string;
  total_size: number;
  downloaded_size: number;
  speed: number;
  eta: number;
  progress: number;
  supports_range: boolean;
  threads: number;
  speed_limit: number;
  headers?: Record<string, string>;
  proxy_url?: string;
  insecure_tls?: boolean;
  output_format?: string;
  ytdlp_format?: string;
  ytdlp_extra_args?: string;
  cookie_id?: string;
  duplicate_policy?: '' | 'rename' | 'overwrite' | 'skip';
  max_retries?: number;
  allow_skip_bad_segs?: boolean;
  total_segments?: number;
  completed_segments?: number;
  failed_segments?: number;
  cleaned_segments?: number;
  auto_cloud_mode?: string;
  cloud_profile_id?: string;
  cloud_target_dir?: string;
  auto_tg_mode?: string;
  tg_profile_id?: string;
  error_message?: string;
  created_at: string;
  updated_at: string;
  completed_at?: string;
}

export interface ToolStatus {
  name: string;
  available: boolean;
  path: string;
  version: string;
}

// ---------- OpenList Multi-Instance & Cloud Transfers ----------

export interface OpenListPathMapping {
  root_id: string;
  openlist_mount_path: string;
}

export interface OpenListTargetPreset {
  name: string;
  path: string;
}

export interface OpenListProfile {
  id: string;
  name: string;
  base_url: string;
  auth_mode: 'password' | 'static_token';
  username: string;
  password?: string;
  static_token?: string;
  has_password: boolean;
  has_static_token: boolean;
  use_hash_login: boolean;
  default_target_dir: string;
  default_transfer_mode: 'auto' | 'copy' | 'put';
  default_conflict_policy: 'skip' | 'overwrite' | 'rename';
  default_local_action: 'keep' | 'trash' | 'delete';
  path_mappings: OpenListPathMapping[];
  target_presets: OpenListTargetPreset[];
  enabled: boolean;
  last_status: 'untested' | 'ok' | 'auth_error' | 'error';
  last_error?: string;
  updated_at: string;
}

export type OpenListJobStatus =
  | 'queued'
  | 'checking'
  | 'uploading'
  | 'polling'
  | 'completed'
  | 'skipped'
  | 'failed'
  | 'canceled';

export interface OpenListJob {
  id: string;
  profile_id: string;
  profile_name?: string;
  source_type: 'upload' | 'download' | 'manual';
  source_ref_id?: string;
  root_id: string;
  local_rel_path: string;
  is_dir: boolean;
  file_size: number;
  remote_dir: string;
  remote_name: string;
  transfer_mode: 'auto' | 'copy' | 'put';
  conflict_policy: 'skip' | 'overwrite' | 'rename';
  local_action: 'keep' | 'trash' | 'delete';
  status: OpenListJobStatus;
  skip_reason?: string;
  remote_task_id?: string;
  progress: number;
  bytes_sent: number;
  speed: number;
  status_message?: string;
  error_message?: string;
  created_at: string;
  updated_at: string;
  completed_at?: string;
}

export interface OpenListRemoteEntry {
  name: string;
  size: number;
  is_dir: boolean;
  modified: string;
  sign?: string;
  hash_info?: Record<string, string>;
}

// ---------- Advanced Settings / Cookies / API Keys ----------

export interface AdvancedSettings {
  default_download_root: string;
  max_concurrent_tasks: number;
  default_threads: number;
  global_speed_limit: number;
  proxy_url: string;
  default_user_agent: string;
  smart_categorize: boolean;
  duplicate_policy: 'rename' | 'overwrite' | 'skip';
  default_stream_format: 'mp4' | 'mkv' | 'ts';
  allow_skip_bad_segs: boolean;
  max_bad_seg_ratio: number;
  max_retries: number;
  min_free_space_mb: number;

  notify_on_complete: boolean;
  notify_on_fail: boolean;
  notify_on_cloud_complete: boolean;
  notify_on_cloud_fail: boolean;
  webhook_url: string;
  bark_url: string;
  telegram_bot_token: string;
  telegram_has_token: boolean;
  telegram_chat_id: string;

  openlist_max_concurrent: number;
  auto_cloud_upload: boolean;
  auto_cloud_upload_profile_id: string;
  auto_cloud_upload_dir: string;
  auto_cloud_upload_keep_subdir: boolean;
  auto_cloud_upload_local_action: 'keep' | 'trash' | 'delete';
  auto_cloud_upload_conflict: 'skip' | 'overwrite' | 'rename';

  auto_cloud_download: boolean;
  auto_cloud_download_profile_id: string;
  auto_cloud_download_dir: string;
  auto_cloud_download_keep_subdir: boolean;
  auto_cloud_download_local_action: 'keep' | 'trash' | 'delete';
  auto_cloud_download_conflict: 'skip' | 'overwrite' | 'rename';

  tg_max_transcode: number;
  auto_tg_upload: boolean;
  auto_tg_upload_profile_id: string;
  auto_tg_upload_local_action: 'keep' | 'trash' | 'delete';
  auto_tg_download: boolean;
  auto_tg_download_profile_id: string;
  auto_tg_download_local_action: 'keep' | 'trash' | 'delete';
}

// ---------- Telegram Push Engine ----------

export interface TGPathMapping {
  dropdock_prefix: string;
  botapi_prefix: string;
}

export interface TGProfile {
  id: string;
  name: string;
  enabled: boolean;
  is_default: boolean;
  api_base: string;
  bot_token?: string;
  has_bot_token: boolean;
  bot_token_mask?: string;
  chat_id: string;
  message_thread_id: number;
  local_path_enabled: boolean;
  local_path_maps: TGPathMapping[];
  max_segment_mb: number;
  transcode_mode: 'smart' | 'remux_only' | 'none';
  image_dual_send: boolean;
  caption_template: string;
  dedup_enabled: boolean;
  default_local_action: 'keep' | 'trash' | 'delete';
  silent_send: boolean;
  last_status: 'untested' | 'ok' | 'error';
  last_error?: string;
  updated_at: string;
}

export type TGJobStatus =
  | 'queued'
  | 'probing'
  | 'transcoding'
  | 'splitting'
  | 'uploading'
  | 'completed'
  | 'skipped'
  | 'failed'
  | 'canceled';

export interface TGJob {
  id: string;
  profile_id: string;
  profile_name?: string;
  chat_id?: string;
  message_thread_id?: number;
  source_type: 'manual' | 'auto_upload' | 'auto_download';
  source_ref_id?: string;
  root_id: string;
  local_rel_path: string;
  source_name: string;
  file_size: number;
  caption?: string;
  local_action: 'keep' | 'trash' | 'delete';
  force_push?: boolean;
  status: TGJobStatus;
  stage_message?: string;
  progress: number;
  uploaded_bytes: number;
  total_bytes: number;
  speed_bps: number;
  total_parts: number;
  sent_parts: number;
  sent_message_ids?: number[];
  skip_reason?: string;
  error_message?: string;
  created_at: string;
  updated_at: string;
  completed_at?: string;
}

export interface PreviewMeta {
  kind: 'image' | 'video' | 'audio' | 'pdf' | 'markdown' | 'text' | 'unsupported';
  name: string;
  ext: string;
  mime: string;
  size: number;
  browser_playable: boolean;
  needs_transcode: boolean;
  can_transcode: boolean;
  duration_sec?: number;
  width?: number;
  height?: number;
  video_codec?: string;
  audio_codec?: string;
  text_max_bytes?: number;
}

export interface APIKeyItem {
  id: string;
  name: string;
  prefix: string;
  created_at: string;
  last_used_at?: string;
}

export interface SiteCookieItem {
  id: string;
  name: string;
  domain: string;
  line_count: number;
  updated_at: string;
}

export class ApiError extends Error {
  status: number;
  code: string;
  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

const TOKEN_KEY = 'dropdock_admin_token';
let runtimeBaseUrl = '';
let runtimeDesktopToken: string | null = null;
let runtimeActiveNodeId = '';

export function getApiBaseUrl(): string {
  return runtimeBaseUrl;
}

export function setApiBaseUrl(url: string) {
  runtimeBaseUrl = url.replace(/\/+$/, '');
}

export function getActiveNodeId(): string {
  return runtimeActiveNodeId;
}

export function setActiveNodeContext(nodeId: string, baseUrl: string, token: string) {
  runtimeActiveNodeId = nodeId;
  runtimeBaseUrl = baseUrl.replace(/\/+$/, '');
  runtimeDesktopToken = token;
}

export function getAdminToken(): string {
  if (runtimeDesktopToken !== null) return runtimeDesktopToken;
  return localStorage.getItem(TOKEN_KEY) || '';
}

export function setAdminToken(token: string) {
  if (runtimeDesktopToken !== null) {
    runtimeDesktopToken = token;
    return;
  }
  if (token) localStorage.setItem(TOKEN_KEY, token);
  else localStorage.removeItem(TOKEN_KEY);
}

export function getWebSocketUrl(): string {
  const token = getAdminToken();
  const base = runtimeBaseUrl || window.location.origin;
  const wsBase = base.replace(/^http:\/\//i, 'ws://').replace(/^https:\/\//i, 'wss://');
  return `${wsBase}/api/ws?token=${encodeURIComponent(token)}`;
}

export async function apiFetch<T>(
  path: string,
  options: RequestInit & { token?: string; baseUrl?: string } = {},
): Promise<T> {
  const { token, baseUrl, headers, ...rest } = options;
  const resolvedBase = baseUrl !== undefined ? baseUrl : runtimeBaseUrl;
  const authToken = token !== undefined ? token : getAdminToken();
  const h = new Headers(headers);
  if (authToken) h.set('Authorization', `Bearer ${authToken}`);
  if (
    rest.body &&
    !(rest.body instanceof ArrayBuffer) &&
    !(rest.body instanceof Uint8Array) &&
    !(rest.body instanceof Blob) &&
    !h.has('Content-Type')
  ) {
    h.set('Content-Type', 'application/json');
  }

  const res = await fetch(`${resolvedBase}${path}`, { ...rest, headers: h });
  if (!res.ok) {
    let code = 'HTTP_ERROR';
    let msg = `请求失败 (${res.status})`;
    try {
      const body = await res.json();
      if (body?.error) {
        code = body.error.code || code;
        msg = body.error.message || msg;
      }
    } catch {
      // ignore non-json error body
    }
    if (res.status === 401 && token === undefined) {
      setAdminToken('');
      window.dispatchEvent(new CustomEvent('dropdock:unauthorized'));
    }
    throw new ApiError(res.status, code, msg);
  }
  return res.json() as Promise<T>;
}

export const api = {
  ping: (baseUrl?: string) => apiFetch<PingResponse>('/api/ping', { token: '', baseUrl }),
  login: (password: string, ttl_hours?: number) =>
    apiFetch<{ token: string; expires_at: number; ttl_hours: number; server_id: string; server_name: string }>(
      '/api/auth/login',
      {
        method: 'POST',
        token: '',
        body: JSON.stringify({ password, ttl_hours }),
      },
    ),
  me: () => apiFetch<AuthMeResponse>('/api/auth/me'),
  logoutAll: () => apiFetch<{ ok: boolean }>('/api/auth/logout-all', { method: 'POST' }),
  changePassword: (current_password: string, new_password: string) =>
    apiFetch<{ ok: boolean; token?: string; expires_at?: number }>('/api/auth/password', {
      method: 'POST',
      body: JSON.stringify({ current_password, new_password }),
    }),
  listRoots: () => apiFetch<{ roots: StorageRoot[] }>('/api/roots'),
  listFiles: (root: string, path: string, q = '', sort = 'name', order = 'asc') => {
    const params = new URLSearchParams({ root, path, sort, order });
    if (q) params.set('q', q);
    return apiFetch<{ root_id: string; path: string; entries: FileEntry[] }>(`/api/files?${params.toString()}`);
  },
  mkdir: (root_id: string, path: string) =>
    apiFetch('/api/files/mkdir', { method: 'POST', body: JSON.stringify({ root_id, path }) }),
  rename: (root_id: string, path: string, new_name: string) =>
    apiFetch('/api/files/rename', { method: 'POST', body: JSON.stringify({ root_id, path, new_name }) }),
  move: (root_id: string, paths: string[], target_dir: string) =>
    apiFetch('/api/files/move', { method: 'POST', body: JSON.stringify({ root_id, paths, target_dir }) }),
  deleteFiles: (root_id: string, paths: string[], permanent = false) =>
    apiFetch('/api/files', { method: 'DELETE', body: JSON.stringify({ root_id, paths, permanent }) }),
  downloadUrl: (root: string, path: string) => {
    const params = new URLSearchParams({ root, path, token: getAdminToken() });
    return `${runtimeBaseUrl}/api/files/download?${params.toString()}`;
  },
  previewMeta: (root: string, path: string) => {
    const params = new URLSearchParams({ root, path });
    return apiFetch<PreviewMeta>(`/api/files/preview-meta?${params.toString()}`);
  },
  previewUrl: (
    root: string,
    path: string,
    opts?: { transcode?: boolean; start?: number; maxBytes?: number },
  ) => {
    const params = new URLSearchParams({ root, path, token: getAdminToken() });
    if (opts?.transcode) params.set('transcode', '1');
    if (opts?.start && opts.start > 0) params.set('start', String(Math.floor(opts.start)));
    if (opts?.maxBytes && opts.maxBytes > 0) params.set('max_bytes', String(opts.maxBytes));
    return `${runtimeBaseUrl}/api/files/preview?${params.toString()}`;
  },
  fetchPreviewText: async (root: string, path: string, maxBytes = 2 * 1024 * 1024) => {
    const params = new URLSearchParams({ root, path, max_bytes: String(maxBytes) });
    const res = await fetch(`${runtimeBaseUrl}/api/files/preview?${params.toString()}`, {
      headers: { Authorization: `Bearer ${getAdminToken()}` },
    });
    if (!res.ok) throw new Error(`加载预览失败 (${res.status})`);
    const text = await res.text();
    return {
      text,
      truncated: res.headers.get('X-Preview-Truncated') === 'true',
      totalSize: Number(res.headers.get('X-Total-Size') || '0'),
    };
  },
  downloadZip: async (root_id: string, paths: string[], archive_name?: string) => {
    const res = await fetch(`${runtimeBaseUrl}/api/files/download-zip`, {
      method: 'POST',
      headers: {
        Authorization: `Bearer ${getAdminToken()}`,
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({ root_id, paths, archive_name }),
    });
    if (!res.ok) throw new Error(`打包下载失败 (${res.status})`);
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = archive_name || (paths.length === 1 ? `${paths[0].split('/').pop()}.zip` : 'dropdock-files.zip');
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  },
  listTrash: () => apiFetch<{ items: TrashItem[] }>('/api/trash'),
  restoreTrash: (ids: string[]) =>
    apiFetch('/api/trash/restore', { method: 'POST', body: JSON.stringify({ ids }) }),
  purgeTrash: (ids?: string[], all = false) =>
    apiFetch('/api/trash', { method: 'DELETE', body: JSON.stringify({ ids, all }) }),
  listUploads: (limit = 50) => apiFetch<{ sessions: UploadSessionStatus[] }>(`/api/uploads?limit=${limit}`),
  cancelUpload: (id: string) => apiFetch(`/api/uploads/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  clearCompletedUploads: () => apiFetch<{ cleared: number }>('/api/uploads/clear', { method: 'POST' }),
  listLinks: () => apiFetch<{ links: ShareLinkItem[] }>('/api/links'),
  createLink: (payload: {
    type: 'collect' | 'share';
    root_id: string;
    rel_path: string;
    password?: string;
    allow_list?: boolean;
    max_file_size?: number;
    max_total_size?: number;
    max_downloads?: number;
    expires_in_hours?: number;
  }) => apiFetch<ShareLinkItem>('/api/links', { method: 'POST', body: JSON.stringify(payload) }),
  deleteLink: (id: string) => apiFetch(`/api/links/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  getSettings: () => apiFetch<SettingsResponse>('/api/settings'),
  updateSettings: (patch: Partial<RuntimeSettings>) =>
    apiFetch<{ runtime: RuntimeSettings }>('/api/settings', { method: 'PATCH', body: JSON.stringify(patch) }),

  // Offline downloads
  probeDownload: (payload: {
    url: string;
    headers?: Record<string, string>;
    proxy_url?: string;
    insecure_tls?: boolean;
    force_engine?: DownloadEngine;
    cookie_id?: string;
    ytdlp_extra_args?: string;
  }) => apiFetch<ProbeResult>('/api/downloads/probe', { method: 'POST', body: JSON.stringify(payload) }),
  parseCurl: (command: string) =>
    apiFetch<ParsedCurl>('/api/downloads/parse-curl', { method: 'POST', body: JSON.stringify({ command }) }),
  listDownloads: (status = 'all') =>
    apiFetch<{ tasks: DownloadTask[] }>(`/api/downloads?status=${encodeURIComponent(status)}`),
  createDownload: (payload: {
    url: string;
    engine?: DownloadEngine;
    root_id?: string;
    filename?: string;
    save_subdir?: string;
    use_smart_category?: boolean;
    threads?: number;
    speed_limit?: number;
    headers?: Record<string, string>;
    proxy_url?: string;
    insecure_tls?: boolean;
    output_format?: string;
    selected_variant?: string;
    selected_audio?: string;
    ytdlp_format?: string;
    ytdlp_extra_args?: string;
    cookie_id?: string;
    duplicate_policy?: '' | 'rename' | 'overwrite' | 'skip';
    max_retries?: number;
    allow_skip_bad_segs?: boolean;
    auto_start?: boolean;
    auto_cloud_mode?: 'default' | 'enabled' | 'disabled';
    cloud_profile_id?: string;
    cloud_target_dir?: string;
    auto_tg_mode?: 'default' | 'enabled' | 'disabled';
    tg_profile_id?: string;
  }) => apiFetch<DownloadTask>('/api/downloads', { method: 'POST', body: JSON.stringify(payload) }),
  batchCreateDownloads: (payload: {
    urls: string[];
    engine?: DownloadEngine;
    root_id?: string;
    save_subdir?: string;
    use_smart_category?: boolean;
    threads?: number;
    speed_limit?: number;
    headers?: Record<string, string>;
    proxy_url?: string;
    insecure_tls?: boolean;
    output_format?: string;
    ytdlp_format?: string;
    ytdlp_extra_args?: string;
    cookie_id?: string;
    duplicate_policy?: '' | 'rename' | 'overwrite' | 'skip';
    max_retries?: number;
    allow_skip_bad_segs?: boolean;
    auto_start?: boolean;
    auto_cloud_mode?: 'default' | 'enabled' | 'disabled';
    cloud_profile_id?: string;
    cloud_target_dir?: string;
    auto_tg_mode?: 'default' | 'enabled' | 'disabled';
    tg_profile_id?: string;
  }) =>
    apiFetch<{ created: DownloadTask[]; failed: string[] }>('/api/downloads/batch', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  pauseDownload: (id: string) =>
    apiFetch<DownloadTask>(`/api/downloads/${encodeURIComponent(id)}/pause`, { method: 'POST' }),
  resumeDownload: (id: string) =>
    apiFetch<DownloadTask>(`/api/downloads/${encodeURIComponent(id)}/resume`, { method: 'POST' }),
  retryDownload: (id: string) =>
    apiFetch<DownloadTask>(`/api/downloads/${encodeURIComponent(id)}/retry`, { method: 'POST' }),
  deleteDownload: (id: string, deleteFile = false) =>
    apiFetch(`/api/downloads/${encodeURIComponent(id)}?delete_file=${deleteFile ? '1' : '0'}`, { method: 'DELETE' }),
  downloadToolsStatus: () => apiFetch<{ tools: ToolStatus[] }>('/api/downloads/tools'),
  updateYtdlp: () => apiFetch<{ version: string }>('/api/downloads/tools/update-ytdlp', { method: 'POST' }),

  // OpenList multi-instance & cloud transfer
  listOpenListProfiles: () => apiFetch<{ profiles: OpenListProfile[] }>('/api/openlist/profiles'),
  createOpenListProfile: (payload: Partial<OpenListProfile>) =>
    apiFetch<OpenListProfile>('/api/openlist/profiles', { method: 'POST', body: JSON.stringify(payload) }),
  updateOpenListProfile: (id: string, payload: Partial<OpenListProfile>) =>
    apiFetch<OpenListProfile>(`/api/openlist/profiles/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  deleteOpenListProfile: (id: string) =>
    apiFetch(`/api/openlist/profiles/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  testOpenListProfile: (id: string) =>
    apiFetch<{ ok: boolean; message: string }>(`/api/openlist/profiles/${encodeURIComponent(id)}/test`, {
      method: 'POST',
    }),
  browseOpenListRemote: (id: string, path: string, refresh = false) =>
    apiFetch<{ path: string; entries: OpenListRemoteEntry[] }>(
      `/api/openlist/profiles/${encodeURIComponent(id)}/browse`,
      { method: 'POST', body: JSON.stringify({ path, refresh }) },
    ),
  listOpenListJobs: (status = 'all', limit = 200) =>
    apiFetch<{ jobs: OpenListJob[] }>(`/api/openlist/jobs?status=${encodeURIComponent(status)}&limit=${limit}`),
  createOpenListJobs: (payload: {
    profile_id: string;
    root_id: string;
    paths: string[];
    remote_dir: string;
    preserve_subdir?: boolean;
    transfer_mode?: 'auto' | 'copy' | 'put';
    conflict_policy?: 'skip' | 'overwrite' | 'rename';
    local_action?: 'keep' | 'trash' | 'delete';
  }) =>
    apiFetch<{ jobs: OpenListJob[]; count: number }>('/api/openlist/jobs', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  retryOpenListJob: (id: string) =>
    apiFetch<OpenListJob>(`/api/openlist/jobs/${encodeURIComponent(id)}/retry`, { method: 'POST' }),
  cancelOpenListJob: (id: string) =>
    apiFetch(`/api/openlist/jobs/${encodeURIComponent(id)}/cancel`, { method: 'POST' }),
  deleteOpenListJob: (id: string) => apiFetch(`/api/openlist/jobs/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  clearOpenListJobs: () => apiFetch<{ cleared: number }>('/api/openlist/jobs/clear', { method: 'POST' }),

  // Telegram push profiles & jobs
  listTGProfiles: () => apiFetch<{ profiles: TGProfile[] }>('/api/tg/profiles'),
  createTGProfile: (payload: Partial<TGProfile>) =>
    apiFetch<TGProfile>('/api/tg/profiles', { method: 'POST', body: JSON.stringify(payload) }),
  updateTGProfile: (id: string, payload: Partial<TGProfile>) =>
    apiFetch<TGProfile>(`/api/tg/profiles/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  deleteTGProfile: (id: string) =>
    apiFetch(`/api/tg/profiles/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  testTGProfile: (id: string) =>
    apiFetch<{ ok: boolean; message: string }>(`/api/tg/profiles/${encodeURIComponent(id)}/test`, {
      method: 'POST',
    }),
  listTGJobs: (status = 'all', limit = 200) =>
    apiFetch<{ jobs: TGJob[] }>(`/api/tg/jobs?status=${encodeURIComponent(status)}&limit=${limit}`),
  createTGJobs: (payload: {
    profile_id?: string;
    root_id: string;
    paths: string[];
    message_thread_id?: number;
    caption?: string;
    local_action?: 'keep' | 'trash' | 'delete';
    force_push?: boolean;
  }) =>
    apiFetch<{ jobs: TGJob[]; count: number }>('/api/tg/jobs', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  retryTGJob: (id: string) =>
    apiFetch<TGJob>(`/api/tg/jobs/${encodeURIComponent(id)}/retry`, { method: 'POST' }),
  cancelTGJob: (id: string) =>
    apiFetch(`/api/tg/jobs/${encodeURIComponent(id)}/cancel`, { method: 'POST' }),
  deleteTGJob: (id: string) => apiFetch(`/api/tg/jobs/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  clearTGJobs: () => apiFetch<{ cleared: number }>('/api/tg/jobs/clear', { method: 'POST' }),

  // Advanced settings, Notify, API Keys, Cookies
  getAdvancedSettings: () => apiFetch<{ settings: AdvancedSettings }>('/api/settings/advanced'),
  updateAdvancedSettings: (settings: AdvancedSettings) =>
    apiFetch<{ settings: AdvancedSettings }>('/api/settings/advanced', {
      method: 'PATCH',
      body: JSON.stringify(settings),
    }),
  testNotify: () => apiFetch<{ ok: boolean }>('/api/settings/notify/test', { method: 'POST' }),
  listAPIKeys: () => apiFetch<{ keys: APIKeyItem[] }>('/api/apikeys'),
  createAPIKey: (name: string) =>
    apiFetch<{ id: string; name: string; prefix: string; api_key: string }>('/api/apikeys', {
      method: 'POST',
      body: JSON.stringify({ name }),
    }),
  deleteAPIKey: (id: string) => apiFetch(`/api/apikeys/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  listCookies: () => apiFetch<{ cookies: SiteCookieItem[] }>('/api/cookies'),
  saveCookie: (payload: { id?: string; name: string; domain: string; content: string }) =>
    apiFetch<SiteCookieItem>('/api/cookies', { method: 'POST', body: JSON.stringify(payload) }),
  deleteCookie: (id: string) => apiFetch(`/api/cookies/${encodeURIComponent(id)}`, { method: 'DELETE' }),

  // Public guest link endpoints
  publicLinkInfo: (code: string) =>
    apiFetch<PublicLinkInfo>(`/api/public/links/${encodeURIComponent(code)}`, { token: '' }),
  publicLinkVerify: (code: string, password: string) =>
    apiFetch<{ token: string; expires_at: number }>(`/api/public/links/${encodeURIComponent(code)}/verify`, {
      method: 'POST',
      token: '',
      body: JSON.stringify({ password }),
    }),
  publicCollectFiles: (code: string, token: string) =>
    apiFetch<{ entries: FileEntry[] }>(`/api/public/collect/${encodeURIComponent(code)}/files`, { token }),
  publicShareFiles: (code: string, token: string, path = '') => {
    const params = new URLSearchParams();
    if (path) params.set('path', path);
    return apiFetch<{ is_dir: boolean; path: string; entries: FileEntry[] }>(
      `/api/public/share/${encodeURIComponent(code)}/files?${params.toString()}`,
      { token },
    );
  },
  publicShareDownloadUrl: (code: string, token: string, path = '') => {
    const params = new URLSearchParams({ token });
    if (path) params.set('path', path);
    return `/api/public/share/${encodeURIComponent(code)}/download?${params.toString()}`;
  },
  publicShareDownloadZip: async (code: string, token: string, paths: string[] = []) => {
    const res = await fetch(`/api/public/share/${encodeURIComponent(code)}/download-zip`, {
      method: 'POST',
      headers: {
        Authorization: `Bearer ${token}`,
        'Content-Type': 'application/json',
      },
      body: JSON.stringify({ paths }),
    });
    if (!res.ok) throw new Error(`打包下载失败 (${res.status})`);
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `share-${code}.zip`;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  },
};
