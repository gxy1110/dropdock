import { invoke } from '@tauri-apps/api/core';
import { listen, UnlistenFn } from '@tauri-apps/api/event';
import { PingResponse } from './api';

export interface ServerNode {
  id: string;
  name: string;
  lan_url: string;
  wan_url: string;
  server_id: string;
  token: string;
  prefer_lan: boolean;
  active_channel: 'lan' | 'wan' | 'offline' | '';
  active_url: string;
}

export interface ProbeResult {
  node_id: string;
  channel: 'lan' | 'wan' | 'offline';
  active_url: string;
  lan_ok: boolean;
  wan_ok: boolean;
  server_id: string;
  server_name: string;
  version: string;
  default_wan_chunk_mb: number;
  default_lan_chunk_mb: number;
  session_ttl_hours: number;
  invalidate_on_restart: boolean;
  error?: string | null;
}

export interface DesktopTaskDTO {
  local_id: string;
  node_id: string;
  root_id: string;
  target_dir: string;
  local_path: string;
  filename: string;
  file_size: number;
  mtime_ms: number;
  conflict_policy: 'rename' | 'overwrite' | 'skip';
  upload_id?: string | null;
  chunk_size: number;
  total_chunks: number;
  uploaded_chunks_count: number;
  uploaded_bytes: number;
  speed_bps: number;
  eta_sec: number;
  status:
    | 'queued'
    | 'hashing'
    | 'uploading'
    | 'paused'
    | 'waiting_network'
    | 'finalizing'
    | 'completed'
    | 'error'
    | 'canceled';
  channel: string;
  resumed: boolean;
  final_path?: string | null;
  skipped: boolean;
  error?: string | null;
  created_at: number;
}

export interface DesktopTransferConfigDTO {
  concurrency: number;
  wan_chunk_mb: number;
  lan_chunk_mb: number;
  speed_limit_mbps: number;
  conflict_policy: 'rename' | 'overwrite' | 'skip';
  auto_resume_on_start: boolean;
}

export interface ChannelSwitchedPayload {
  node_id: string;
  channel: 'lan' | 'wan';
  active_url: string;
}

export function isTauriDesktop(): boolean {
  return typeof window !== 'undefined' && '__TAURI_INTERNALS__' in window;
}

export const desktopBridge = {
  nodesList: () => invoke<ServerNode[]>('nodes_list'),
  nodesSave: (node: ServerNode) => invoke<ServerNode>('nodes_save', { node }),
  nodesUpdateToken: (nodeId: string, token: string) =>
    invoke<ServerNode | null>('nodes_update_token', { nodeId, token }),
  nodesDelete: (id: string) => invoke<boolean>('nodes_delete', { id }),
  nodesProbe: (nodeId: string) => invoke<ProbeResult>('nodes_probe', { nodeId }),
  nodesPingUrl: (url: string) => invoke<PingResponse>('nodes_ping_url', { url }),

  pickFiles: () => invoke<string[]>('desktop_pick_files'),
  pickFolder: () => invoke<string | null>('desktop_pick_folder'),

  tasksList: () => invoke<DesktopTaskDTO[]>('desktop_tasks_list'),
  enqueuePaths: (paths: string[], nodeId: string, rootId: string, targetDir: string) =>
    invoke<DesktopTaskDTO[]>('desktop_enqueue_paths', { paths, nodeId, rootId, targetDir }),
  pauseTask: (localId: string) => invoke<void>('desktop_pause_task', { localId }),
  resumeTask: (localId: string) => invoke<void>('desktop_resume_task', { localId }),
  cancelTask: (localId: string, deleteServerSession: boolean) =>
    invoke<void>('desktop_cancel_task', { localId, deleteServerSession }),
  pauseAll: () => invoke<void>('desktop_pause_all'),
  resumeAll: () => invoke<void>('desktop_resume_all'),
  clearCompleted: () => invoke<void>('desktop_clear_completed'),

  getConfig: () => invoke<DesktopTransferConfigDTO>('desktop_get_config'),
  updateConfig: (config: DesktopTransferConfigDTO) =>
    invoke<DesktopTransferConfigDTO>('desktop_update_config', { config }),

  onTransfersUpdated: (cb: (tasks: DesktopTaskDTO[]) => void): Promise<UnlistenFn> =>
    listen<DesktopTaskDTO[]>('desktop-transfers-updated', (ev) => cb(ev.payload)),
  onFilesDropped: (cb: (paths: string[]) => void): Promise<UnlistenFn> =>
    listen<string[]>('desktop-files-dropped', (ev) => cb(ev.payload)),
  onNodeChannelSwitched: (cb: (ev: ChannelSwitchedPayload) => void): Promise<UnlistenFn> =>
    listen<ChannelSwitchedPayload>('desktop-node-channel', (ev) => cb(ev.payload)),
};
