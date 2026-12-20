export interface PingResponse {
  server_id: string;
  server_name: string;
  version: string;
  protocol: number;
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

export async function apiFetch<T>(
  path: string,
  options: RequestInit & { token?: string; baseUrl?: string } = {},
): Promise<T> {
  const { token, baseUrl, headers, ...rest } = options;
  const resolvedBase = baseUrl !== undefined ? baseUrl : runtimeBaseUrl;
  const authToken = token !== undefined ? token : getAdminToken();
  const h = new Headers(headers);
  if (authToken) h.set('Authorization', `Bearer ${authToken}`);
  if (rest.body && !(rest.body instanceof ArrayBuffer) && !(rest.body instanceof Uint8Array) && !(rest.body instanceof Blob) && !h.has('Content-Type')) {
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
