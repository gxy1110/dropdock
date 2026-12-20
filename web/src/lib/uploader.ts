import { ApiError, UploadSessionStatus, apiFetch, getAdminToken } from './api';
import { computeFastFingerprint, sha256Hex } from './hash';

export type ConflictPolicy = 'rename' | 'overwrite' | 'skip';

export type TaskStatus =
  | 'queued'
  | 'hashing'
  | 'uploading'
  | 'paused'
  | 'waiting_network'
  | 'finalizing'
  | 'completed'
  | 'error'
  | 'canceled';

export interface UploadTarget {
  mode: 'admin' | 'collect';
  rootId?: string;
  targetDir: string;
  collectCode?: string;
  collectToken?: string;
}

export interface TransferTask {
  localId: string;
  file?: File;
  localPath?: string;
  filename: string;
  fileSize: number;
  target: UploadTarget;
  conflictPolicy: ConflictPolicy;
  uploadId?: string;
  chunkSize: number;
  totalChunks: number;
  uploadedChunksCount: number;
  uploadedBytes: number;
  speedBps: number;
  etaSec: number;
  status: TaskStatus;
  channel?: string;
  resumed: boolean;
  finalPath?: string;
  skipped?: boolean;
  error?: string;
  createdAt: number;
}

export interface TransferConfig {
  concurrency: number;       // parallel chunks per active file (1..6)
  chunkSizeMB: number;       // preferred chunk size in MB (4..32)
  speedLimitMBps: number;    // 0 = unlimited
  conflictPolicy: ConflictPolicy;
}

export function getApiPrefix(target: UploadTarget): string {
  if (target.mode === 'collect' && target.collectCode) {
    return `/api/public/collect/${encodeURIComponent(target.collectCode)}/uploads`;
  }
  return '/api/uploads';
}

export function getAuthTokenForTarget(target: UploadTarget): string {
  if (target.mode === 'collect') return target.collectToken || '';
  return getAdminToken();
}

function sleep(ms: number, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(new DOMException('Aborted', 'AbortError'));
      return;
    }
    const timer = setTimeout(() => {
      signal?.removeEventListener('abort', onAbort);
      resolve();
    }, ms);
    const onAbort = () => {
      clearTimeout(timer);
      reject(new DOMException('Aborted', 'AbortError'));
    };
    signal?.addEventListener('abort', onAbort, { once: true });
  });
}

function waitUntilOnline(signal: AbortSignal): Promise<void> {
  if (typeof navigator === 'undefined' || navigator.onLine) return Promise.resolve();
  return new Promise((resolve, reject) => {
    const onOnline = () => {
      signal.removeEventListener('abort', onAbort);
      resolve();
    };
    const onAbort = () => {
      window.removeEventListener('online', onOnline);
      reject(new DOMException('Aborted', 'AbortError'));
    };
    window.addEventListener('online', onOnline, { once: true });
    signal.addEventListener('abort', onAbort, { once: true });
  });
}

function putChunkXHR(
  url: string,
  token: string,
  chunkData: ArrayBuffer,
  chunkSha256: string,
  signal: AbortSignal,
  onProgress: (loaded: number) => void,
): Promise<void> {
  return new Promise((resolve, reject) => {
    if (signal.aborted) {
      reject(new DOMException('Aborted', 'AbortError'));
      return;
    }
    const xhr = new XMLHttpRequest();
    xhr.open('PUT', url, true);
    if (token) xhr.setRequestHeader('Authorization', `Bearer ${token}`);
    xhr.setRequestHeader('Content-Type', 'application/octet-stream');
    xhr.setRequestHeader('X-Chunk-SHA256', chunkSha256);

    const onAbort = () => xhr.abort();
    signal.addEventListener('abort', onAbort, { once: true });

    xhr.upload.onprogress = (ev) => {
      if (ev.lengthComputable) onProgress(ev.loaded);
    };
    xhr.onerror = () => {
      signal.removeEventListener('abort', onAbort);
      reject(new Error('网络连接中断'));
    };
    xhr.onabort = () => {
      signal.removeEventListener('abort', onAbort);
      reject(new DOMException('Aborted', 'AbortError'));
    };
    xhr.ontimeout = () => {
      signal.removeEventListener('abort', onAbort);
      reject(new Error('分片上传超时'));
    };
    xhr.onload = () => {
      signal.removeEventListener('abort', onAbort);
      if (xhr.status >= 200 && xhr.status < 300) {
        onProgress(chunkData.byteLength);
        resolve();
        return;
      }
      let code = 'HTTP_ERROR';
      let msg = `分片上传失败 (${xhr.status})`;
      try {
        const parsed = JSON.parse(xhr.responseText);
        if (parsed?.error) {
          code = parsed.error.code || code;
          msg = parsed.error.message || msg;
        }
      } catch {
        // ignore
      }
      reject(new ApiError(xhr.status, code, msg));
    };

    xhr.send(chunkData);
  });
}

class SpeedLimiter {
  private nextAllowedAt = 0;
  async consume(bytes: number, limitMBps: number, signal: AbortSignal): Promise<void> {
    if (limitMBps <= 0) return;
    const limitBps = limitMBps * 1024 * 1024;
    const costMs = (bytes / limitBps) * 1000;
    const now = performance.now();
    const waitMs = Math.max(0, this.nextAllowedAt - now);
    this.nextAllowedAt = Math.max(now, this.nextAllowedAt) + costMs;
    if (waitMs > 5) {
      await sleep(waitMs, signal);
    }
  }
}

export async function runChunkedUpload(
  task: TransferTask,
  getConfig: () => TransferConfig,
  signal: AbortSignal,
  onPatch: (patch: Partial<TransferTask>) => void,
): Promise<void> {
  const prefix = getApiPrefix(task.target);
  const token = getAuthTokenForTarget(task.target);
  const cfg = getConfig();
  if (!task.file) throw new Error('missing local file handle');
  const fileObj = task.file;

  // Step 1: Compute fast sampled fingerprint (<50ms)
  onPatch({ status: 'hashing', error: undefined });
  const fingerprint = await computeFastFingerprint(fileObj);
  if (signal.aborted) throw new DOMException('Aborted', 'AbortError');

  // Step 2: Init or resume upload session
  const session = await apiFetch<UploadSessionStatus>(`${prefix}/init`, {
    method: 'POST',
    token,
    signal,
    body: JSON.stringify({
      root_id: task.target.rootId || '',
      target_dir: task.target.targetDir,
      filename: task.filename,
      file_size: task.fileSize,
      fingerprint,
      conflict_policy: task.conflictPolicy,
      preferred_chunk_size: cfg.chunkSizeMB * 1024 * 1024,
    }),
  });

  const doneSet = new Set<number>(session.uploaded_chunks || []);
  const pending: number[] = [];
  for (let i = 0; i < session.total_chunks; i++) {
    if (!doneSet.has(i)) pending.push(i);
  }

  let confirmedBytes = session.uploaded_bytes || 0;
  const inFlightBytes = new Map<number, number>();
  let lastTickTime = performance.now();
  let lastTickBytes = confirmedBytes;
  let emaSpeed = 0;

  const reportProgress = () => {
    let activeLoaded = 0;
    inFlightBytes.forEach((v) => {
      activeLoaded += v;
    });
    const currentTotal = Math.min(task.fileSize, confirmedBytes + activeLoaded);
    const now = performance.now();
    const dt = (now - lastTickTime) / 1000;
    if (dt >= 0.4) {
      const instantSpeed = Math.max(0, (currentTotal - lastTickBytes) / dt);
      emaSpeed = emaSpeed === 0 ? instantSpeed : emaSpeed * 0.65 + instantSpeed * 0.35;
      lastTickTime = now;
      lastTickBytes = currentTotal;
    }
    const remaining = Math.max(0, task.fileSize - currentTotal);
    const eta = emaSpeed > 0 ? remaining / emaSpeed : 0;
    onPatch({
      status: 'uploading',
      uploadId: session.upload_id,
      chunkSize: session.chunk_size,
      totalChunks: session.total_chunks,
      uploadedChunksCount: doneSet.size,
      uploadedBytes: currentTotal,
      speedBps: emaSpeed,
      etaSec: eta,
      resumed: Boolean(session.resumed && doneSet.size > 0),
    });
  };

  onPatch({
    status: 'uploading',
    uploadId: session.upload_id,
    chunkSize: session.chunk_size,
    totalChunks: session.total_chunks,
    uploadedChunksCount: doneSet.size,
    uploadedBytes: confirmedBytes,
    resumed: Boolean(session.resumed && doneSet.size > 0),
  });

  // Step 3: Concurrent chunk workers with auto-retry & offline recovery
  const limiter = new SpeedLimiter();
  let cursor = 0;
  const workerCount = Math.max(1, Math.min(6, cfg.concurrency || 3));

  const runWorker = async () => {
    while (true) {
      if (signal.aborted) throw new DOMException('Aborted', 'AbortError');
      const idxPos = cursor++;
      if (idxPos >= pending.length) return;
      const chunkIndex = pending[idxPos];

      const start = chunkIndex * session.chunk_size;
      const end = Math.min(task.fileSize, start + session.chunk_size);
      const chunkLen = end - start;

      const chunkBuf = await fileObj.slice(start, end).arrayBuffer();
      const chunkHash = await sha256Hex(chunkBuf);

      let attempt = 0;
      const maxRetries = 8;
      while (true) {
        if (signal.aborted) throw new DOMException('Aborted', 'AbortError');

        if (typeof navigator !== 'undefined' && !navigator.onLine) {
          onPatch({ status: 'waiting_network', speedBps: 0 });
          await waitUntilOnline(signal);
          onPatch({ status: 'uploading' });
        }

        const liveCfg = getConfig();
        if (liveCfg.speedLimitMBps > 0) {
          await limiter.consume(chunkLen, liveCfg.speedLimitMBps, signal);
        }

        try {
          inFlightBytes.set(chunkIndex, 0);
          await putChunkXHR(
            `${prefix}/${encodeURIComponent(session.upload_id)}/chunks/${chunkIndex}`,
            token,
            chunkBuf,
            chunkHash,
            signal,
            (loaded) => {
              inFlightBytes.set(chunkIndex, loaded);
              reportProgress();
            },
          );
          inFlightBytes.delete(chunkIndex);
          doneSet.add(chunkIndex);
          confirmedBytes += chunkLen;
          reportProgress();
          break;
        } catch (err) {
          inFlightBytes.delete(chunkIndex);
          if (err instanceof DOMException && err.name === 'AbortError') throw err;
          if (err instanceof ApiError && (err.status === 401 || err.status === 404 || err.status === 410 || err.status === 413)) {
            throw err;
          }
          attempt++;
          if (attempt > maxRetries) {
            throw err;
          }
          const backoffMs = Math.min(15000, 1000 * Math.pow(2, attempt - 1));
          if (typeof navigator !== 'undefined' && !navigator.onLine) {
            onPatch({ status: 'waiting_network', speedBps: 0 });
            await waitUntilOnline(signal);
          } else {
            await sleep(backoffMs, signal);
          }
        }
      }
    }
  };

  if (pending.length > 0) {
    await Promise.all(Array.from({ length: Math.min(workerCount, pending.length) }, () => runWorker()));
  }

  if (signal.aborted) throw new DOMException('Aborted', 'AbortError');

  // Step 4: Finalize atomic rename on server
  onPatch({ status: 'finalizing', speedBps: 0, etaSec: 0, uploadedBytes: task.fileSize });
  const result = await apiFetch<{
    upload_id: string;
    final_path: string;
    filename: string;
    size: number;
    skipped: boolean;
  }>(`${prefix}/${encodeURIComponent(session.upload_id)}/complete`, {
    method: 'POST',
    token,
    signal,
  });

  onPatch({
    status: 'completed',
    uploadedBytes: task.fileSize,
    uploadedChunksCount: session.total_chunks,
    speedBps: 0,
    etaSec: 0,
    finalPath: result.final_path,
    skipped: result.skipped,
  });
}
