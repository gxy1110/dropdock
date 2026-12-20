import { sha256 as wasmSha256 } from 'hash-wasm';

function toHex(buf: ArrayBuffer): string {
  const bytes = new Uint8Array(buf);
  let out = '';
  for (let i = 0; i < bytes.length; i++) {
    out += bytes[i].toString(16).padStart(2, '0');
  }
  return out;
}

/**
 * Computes lowercase SHA-256 hex.
 * Uses native WebCrypto in secure contexts (HTTPS / localhost), and transparently
 * falls back to hash-wasm on plain HTTP LAN addresses (e.g. http://192.168.1.2:8080).
 */
export async function sha256Hex(data: ArrayBuffer | Uint8Array): Promise<string> {
  const bytes = data instanceof Uint8Array ? data : new Uint8Array(data);
  if (typeof crypto !== 'undefined' && crypto.subtle) {
    try {
      const digest = await crypto.subtle.digest('SHA-256', bytes as BufferSource);
      return toHex(digest);
    } catch {
      // Fallback to WASM if WebCrypto fails in restricted contexts.
    }
  }
  return wasmSha256(bytes);
}

const SAMPLE_SIZE = 65536; // 64 KiB

/**
 * Protocol v1 fast sampled fingerprint (<50ms even for 50GB files).
 * Matches DropDock server cross-session resume fingerprint specification.
 */
export async function computeFastFingerprint(file: File): Promise<string> {
  const prefix = new TextEncoder().encode(`${file.size}:${file.lastModified}:`);
  const parts: Uint8Array[] = [prefix];

  if (file.size <= SAMPLE_SIZE * 3) {
    parts.push(new Uint8Array(await file.arrayBuffer()));
  } else {
    const midStart = Math.floor((file.size - SAMPLE_SIZE) / 2);
    const tailStart = file.size - SAMPLE_SIZE;
    const [head, mid, tail] = await Promise.all([
      file.slice(0, SAMPLE_SIZE).arrayBuffer(),
      file.slice(midStart, midStart + SAMPLE_SIZE).arrayBuffer(),
      file.slice(tailStart, file.size).arrayBuffer(),
    ]);
    parts.push(new Uint8Array(head), new Uint8Array(mid), new Uint8Array(tail));
  }

  let totalLen = 0;
  for (const p of parts) totalLen += p.byteLength;
  const merged = new Uint8Array(totalLen);
  let offset = 0;
  for (const p of parts) {
    merged.set(p, offset);
    offset += p.byteLength;
  }
  return sha256Hex(merged);
}
