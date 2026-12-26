import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Check,
  ChevronLeft,
  ChevronRight,
  CloudUpload,
  Code,
  Copy,
  Download,
  ExternalLink,
  Eye,
  FileWarning,
  Music,
  RotateCw,
  Send,
  Sparkles,
  WrapText,
  X,
  ZoomIn,
  ZoomOut,
} from 'lucide-react';
import { PreviewMeta, api } from '../lib/api';
import { copyText } from '../lib/clipboard';
import { formatBytes, formatDuration } from '../lib/format';

export interface PreviewItem {
  rootId: string;
  path: string;
  name: string;
}

interface Props {
  open: boolean;
  item: PreviewItem | null;
  siblings?: PreviewItem[];
  onSelectItem?: (item: PreviewItem) => void;
  onClose: () => void;
  onPushTG?: (rootId: string, path: string) => void;
  onTransferCloud?: (rootId: string, path: string) => void;
}

const IMAGE_EXTS = new Set(['.jpg', '.jpeg', '.png', '.gif', '.webp', '.svg', '.bmp', '.ico', '.avif']);

export const FilePreviewModal: React.FC<Props> = ({
  open,
  item,
  siblings = [],
  onSelectItem,
  onClose,
  onPushTG,
  onTransferCloud,
}) => {
  const [meta, setMeta] = useState<PreviewMeta | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  // Image lightbox controls
  const [zoom, setZoom] = useState(1);
  const [rotate, setRotate] = useState(0);

  // Video live-transcode controls
  const [useTranscode, setUseTranscode] = useState(false);
  const [seekStart, setSeekStart] = useState(0);
  const [videoErr, setVideoErr] = useState('');

  // Text / Markdown controls
  const [textContent, setTextContent] = useState('');
  const [textTruncated, setTextTruncated] = useState(false);
  const [textTotalSize, setTextTotalSize] = useState(0);
  const [renderMarkdown, setRenderMarkdown] = useState(true);
  const [wrapLines, setWrapLines] = useState(true);
  const [copiedText, setCopiedText] = useState(false);

  const imageSiblings = useMemo(
    () =>
      siblings.filter((s) => {
        const dot = s.name.lastIndexOf('.');
        const ext = dot >= 0 ? s.name.slice(dot).toLowerCase() : '';
        return IMAGE_EXTS.has(ext);
      }),
    [siblings],
  );

  const currentImgIdx = useMemo(() => {
    if (!item) return -1;
    return imageSiblings.findIndex((s) => s.rootId === item.rootId && s.path === item.path);
  }, [imageSiblings, item]);

  const goSibling = useCallback(
    (delta: number) => {
      if (!onSelectItem || imageSiblings.length <= 1 || currentImgIdx < 0) return;
      const nextIdx = (currentImgIdx + delta + imageSiblings.length) % imageSiblings.length;
      onSelectItem(imageSiblings[nextIdx]);
    },
    [currentImgIdx, imageSiblings, onSelectItem],
  );

  useEffect(() => {
    if (!open || !item) return;
    let alive = true;
    setLoading(true);
    setError('');
    setMeta(null);
    setZoom(1);
    setRotate(0);
    setUseTranscode(false);
    setSeekStart(0);
    setVideoErr('');
    setTextContent('');
    setTextTruncated(false);
    setRenderMarkdown(true);

    api
      .previewMeta(item.rootId, item.path)
      .then(async (m) => {
        if (!alive) return;
        setMeta(m);
        if (m.kind === 'video' && m.needs_transcode && m.can_transcode) {
          setUseTranscode(true);
        }
        if (m.kind === 'text' || m.kind === 'markdown') {
          const res = await api.fetchPreviewText(item.rootId, item.path, m.text_max_bytes || 2 * 1024 * 1024);
          if (!alive) return;
          setTextContent(res.text);
          setTextTruncated(res.truncated);
          setTextTotalSize(res.totalSize || m.size);
        }
      })
      .catch((err) => {
        if (alive) setError(err instanceof Error ? err.message : '加载预览失败');
      })
      .finally(() => {
        if (alive) setLoading(false);
      });

    return () => {
      alive = false;
    };
  }, [open, item]);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
      else if (meta?.kind === 'image' && e.key === 'ArrowLeft') goSibling(-1);
      else if (meta?.kind === 'image' && e.key === 'ArrowRight') goSibling(1);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, onClose, meta?.kind, goSibling]);

  if (!open || !item) return null;

  const rawUrl = api.previewUrl(item.rootId, item.path);
  const videoUrl = useTranscode
    ? api.previewUrl(item.rootId, item.path, { transcode: true, start: seekStart })
    : rawUrl;
  const downloadHref = api.downloadUrl(item.rootId, item.path);

  return (
    <div
      className="fixed inset-0 z-50 flex flex-col bg-slate-950/92 text-slate-100 backdrop-blur-sm"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      {/* Top Toolbar */}
      <header className="flex flex-wrap items-center justify-between gap-2 border-b border-white/10 bg-slate-900/90 px-4 py-3">
        <div className="flex min-w-0 items-center gap-2.5">
          <Eye className="h-4 w-4 shrink-0 text-indigo-400" />
          <div className="min-w-0">
            <h2 className="truncate text-sm font-semibold text-white">{item.name}</h2>
            <p className="truncate font-mono text-[11px] text-slate-400">
              /{item.rootId}/{item.path}
              {meta ? ` · ${formatBytes(meta.size)}` : ''}
              {meta?.width && meta?.height ? ` · ${meta.width}×${meta.height}` : ''}
              {meta?.duration_sec ? ` · ${formatDuration(meta.duration_sec)}` : ''}
              {meta?.video_codec ? ` · ${meta.video_codec.toUpperCase()}` : ''}
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-1.5">
          {meta?.kind === 'image' && (
            <>
              <button
                type="button"
                onClick={() => setZoom((z) => Math.max(0.25, Math.round((z - 0.25) * 100) / 100))}
                title="缩小"
                className="rounded-lg border border-white/15 bg-white/5 p-1.5 text-slate-200 hover:bg-white/15"
              >
                <ZoomOut className="h-4 w-4" />
              </button>
              <button
                type="button"
                onClick={() => setZoom(1)}
                title="重置缩放"
                className="rounded-lg border border-white/15 bg-white/5 px-2 py-1 font-mono text-xs text-slate-200 hover:bg-white/15"
              >
                {Math.round(zoom * 100)}%
              </button>
              <button
                type="button"
                onClick={() => setZoom((z) => Math.min(4, Math.round((z + 0.25) * 100) / 100))}
                title="放大"
                className="rounded-lg border border-white/15 bg-white/5 p-1.5 text-slate-200 hover:bg-white/15"
              >
                <ZoomIn className="h-4 w-4" />
              </button>
              <button
                type="button"
                onClick={() => setRotate((r) => (r + 90) % 360)}
                title="旋转 90°"
                className="rounded-lg border border-white/15 bg-white/5 p-1.5 text-slate-200 hover:bg-white/15"
              >
                <RotateCw className="h-4 w-4" />
              </button>
            </>
          )}

          {meta?.kind === 'video' && meta.can_transcode && (
            <button
              type="button"
              onClick={() => {
                setVideoErr('');
                setSeekStart(0);
                setUseTranscode((v) => !v);
              }}
              className={`inline-flex items-center gap-1 rounded-lg border px-2.5 py-1.5 text-xs font-medium ${
                useTranscode
                  ? 'border-indigo-400 bg-indigo-500/25 text-indigo-200'
                  : 'border-white/15 bg-white/5 text-slate-200 hover:bg-white/15'
              }`}
            >
              <Sparkles className="h-3.5 w-3.5" />
              {useTranscode ? '实时转流中（切原流）' : '切服务端转流播放'}
            </button>
          )}

          {meta?.kind === 'markdown' && (
            <button
              type="button"
              onClick={() => setRenderMarkdown((v) => !v)}
              className="inline-flex items-center gap-1 rounded-lg border border-white/15 bg-white/5 px-2.5 py-1.5 text-xs font-medium text-slate-200 hover:bg-white/15"
            >
              <Code className="h-3.5 w-3.5" />
              {renderMarkdown ? '查看源码' : '渲染预览'}
            </button>
          )}

          {(meta?.kind === 'text' || (meta?.kind === 'markdown' && !renderMarkdown)) && (
            <>
              <button
                type="button"
                onClick={() => setWrapLines((v) => !v)}
                className={`inline-flex items-center gap-1 rounded-lg border px-2.5 py-1.5 text-xs font-medium ${
                  wrapLines
                    ? 'border-indigo-400 bg-indigo-500/25 text-indigo-200'
                    : 'border-white/15 bg-white/5 text-slate-200 hover:bg-white/15'
                }`}
              >
                <WrapText className="h-3.5 w-3.5" />
                换行
              </button>
              <button
                type="button"
                onClick={async () => {
                  const ok = await copyText(textContent);
                  if (ok) {
                    setCopiedText(true);
                    setTimeout(() => setCopiedText(false), 1800);
                  }
                }}
                className="inline-flex items-center gap-1 rounded-lg border border-white/15 bg-white/5 px-2.5 py-1.5 text-xs font-medium text-slate-200 hover:bg-white/15"
              >
                {copiedText ? <Check className="h-3.5 w-3.5 text-emerald-400" /> : <Copy className="h-3.5 w-3.5" />}
                {copiedText ? '已复制' : '复制'}
              </button>
            </>
          )}

          {onPushTG && (
            <button
              type="button"
              onClick={() => onPushTG(item.rootId, item.path)}
              className="inline-flex items-center gap-1 rounded-lg border border-sky-400/40 bg-sky-500/20 px-2.5 py-1.5 text-xs font-medium text-sky-200 hover:bg-sky-500/30"
            >
              <Send className="h-3.5 w-3.5" />
              推 TG
            </button>
          )}
          {onTransferCloud && (
            <button
              type="button"
              onClick={() => onTransferCloud(item.rootId, item.path)}
              className="inline-flex items-center gap-1 rounded-lg border border-indigo-400/40 bg-indigo-500/20 px-2.5 py-1.5 text-xs font-medium text-indigo-200 hover:bg-indigo-500/30"
            >
              <CloudUpload className="h-3.5 w-3.5" />
              转存云盘
            </button>
          )}
          <a
            href={downloadHref}
            download={item.name}
            className="inline-flex items-center gap-1 rounded-lg border border-white/15 bg-white/5 px-2.5 py-1.5 text-xs font-medium text-slate-200 hover:bg-white/15"
          >
            <Download className="h-3.5 w-3.5" />
            下载
          </a>
          <button
            type="button"
            onClick={onClose}
            className="rounded-lg border border-white/15 bg-white/10 p-1.5 text-white hover:bg-rose-500/70"
            title="关闭 (Esc)"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      </header>

      {/* Preview Body */}
      <div className="relative flex min-h-0 flex-1 items-center justify-center overflow-auto p-4">
        {loading && <div className="text-sm text-slate-400">正在加载预览...</div>}

        {!loading && error && (
          <div className="max-w-md rounded-2xl border border-rose-500/40 bg-rose-950/60 p-6 text-center">
            <FileWarning className="mx-auto mb-2 h-8 w-8 text-rose-400" />
            <p className="text-sm font-medium text-rose-200">{error}</p>
          </div>
        )}

        {/* IMAGE LIGHTBOX */}
        {!loading && !error && meta?.kind === 'image' && (
          <>
            {imageSiblings.length > 1 && onSelectItem && (
              <>
                <button
                  type="button"
                  onClick={() => goSibling(-1)}
                  className="fixed top-1/2 left-4 z-10 -translate-y-1/2 rounded-full bg-black/50 p-3 text-white hover:bg-black/80"
                  title="上一张 (←)"
                >
                  <ChevronLeft className="h-5 w-5" />
                </button>
                <button
                  type="button"
                  onClick={() => goSibling(1)}
                  className="fixed top-1/2 right-4 z-10 -translate-y-1/2 rounded-full bg-black/50 p-3 text-white hover:bg-black/80"
                  title="下一张 (→)"
                >
                  <ChevronRight className="h-5 w-5" />
                </button>
              </>
            )}
            <div
              className="flex h-full w-full items-center justify-center overflow-auto"
              onWheel={(e) => {
                if (e.ctrlKey || Math.abs(e.deltaY) > 0) {
                  e.preventDefault();
                  setZoom((z) => {
                    const next = e.deltaY < 0 ? z + 0.15 : z - 0.15;
                    return Math.min(4, Math.max(0.25, Math.round(next * 100) / 100));
                  });
                }
              }}
            >
              <img
                src={rawUrl}
                alt={item.name}
                style={{
                  transform: `scale(${zoom}) rotate(${rotate}deg)`,
                  transition: 'transform 120ms ease-out',
                }}
                className="max-h-[82vh] max-w-[90vw] rounded-lg object-contain shadow-2xl select-none"
              />
            </div>
            {imageSiblings.length > 1 && currentImgIdx >= 0 && (
              <div className="fixed bottom-4 left-1/2 -translate-x-1/2 rounded-full bg-black/60 px-3 py-1 font-mono text-xs text-slate-200">
                {currentImgIdx + 1} / {imageSiblings.length}
              </div>
            )}
          </>
        )}

        {/* VIDEO STREAMING PLAYER */}
        {!loading && !error && meta?.kind === 'video' && (
          <div className="flex w-full max-w-5xl flex-col items-center gap-3">
            <video
              key={videoUrl}
              src={videoUrl}
              controls
              autoPlay
              playsInline
              onError={() => {
                if (!useTranscode && meta.can_transcode) {
                  setUseTranscode(true);
                  setVideoErr('');
                } else {
                  setVideoErr('浏览器无法直接解码此视频流，请尝试下载到本地播放。');
                }
              }}
              className="max-h-[74vh] w-full rounded-2xl bg-black shadow-2xl"
            />
            {useTranscode && meta.duration_sec && meta.duration_sec > 1 && (
              <div className="flex w-full items-center gap-3 rounded-xl border border-white/10 bg-slate-900/90 px-4 py-2.5 text-xs">
                <span className="shrink-0 text-indigo-300">实时转流定位</span>
                <input
                  type="range"
                  min={0}
                  max={Math.floor(meta.duration_sec)}
                  value={seekStart}
                  onChange={(e) => setSeekStart(Number(e.target.value))}
                  className="flex-1 accent-indigo-500"
                />
                <span className="shrink-0 font-mono text-slate-300 tabular-nums">
                  {formatDuration(seekStart)} / {formatDuration(meta.duration_sec)}
                </span>
              </div>
            )}
            {videoErr && <p className="text-xs text-amber-300">{videoErr}</p>}
          </div>
        )}

        {/* AUDIO PLAYER */}
        {!loading && !error && meta?.kind === 'audio' && (
          <div className="w-full max-w-lg space-y-5 rounded-3xl border border-white/10 bg-slate-900 p-8 text-center shadow-2xl">
            <div className="mx-auto flex h-20 w-20 items-center justify-center rounded-2xl bg-indigo-500/20 text-indigo-300">
              <Music className="h-10 w-10" />
            </div>
            <div>
              <h3 className="truncate text-base font-semibold text-white">{item.name}</h3>
              <p className="mt-1 text-xs text-slate-400">
                {formatBytes(meta.size)}
                {meta.duration_sec ? ` · ${formatDuration(meta.duration_sec)}` : ''}
                {meta.audio_codec ? ` · ${meta.audio_codec.toUpperCase()}` : ''}
              </p>
            </div>
            <audio src={rawUrl} controls autoPlay className="w-full" />
          </div>
        )}

        {/* PDF EMBEDDED VIEWER */}
        {!loading && !error && meta?.kind === 'pdf' && (
          <div className="flex h-full w-full max-w-6xl flex-col gap-2">
            <div className="flex justify-end">
              <a
                href={rawUrl}
                target="_blank"
                rel="noreferrer"
                className="inline-flex items-center gap-1 text-xs text-indigo-300 hover:text-indigo-200"
              >
                <ExternalLink className="h-3.5 w-3.5" />
                在新标签页打开 PDF
              </a>
            </div>
            <iframe
              src={rawUrl}
              title={item.name}
              className="h-full min-h-[75vh] w-full flex-1 rounded-2xl border border-white/10 bg-white"
            />
          </div>
        )}

        {/* MARKDOWN / CODE / TEXT VIEWER */}
        {!loading && !error && (meta?.kind === 'text' || meta?.kind === 'markdown') && (
          <div className="flex h-full w-full max-w-5xl flex-col overflow-hidden rounded-2xl border border-white/10 bg-slate-900 shadow-2xl">
            {textTruncated && (
              <div className="flex items-center justify-between gap-2 border-b border-amber-500/30 bg-amber-950/50 px-4 py-2 text-xs text-amber-200">
                <span>
                  文件总大小 {formatBytes(textTotalSize)}，为防止卡顿当前仅展示前 {formatBytes(textContent.length)} 预览。
                </span>
                <a href={downloadHref} download={item.name} className="font-semibold underline hover:text-white">
                  下载完整文件
                </a>
              </div>
            )}
            <div className="min-h-0 flex-1 overflow-auto p-5">
              {meta.kind === 'markdown' && renderMarkdown ? (
                <SimpleMarkdown content={textContent} />
              ) : (
                <pre
                  className={`font-mono text-xs leading-relaxed text-slate-200 ${
                    wrapLines ? 'whitespace-pre-wrap break-words' : 'whitespace-pre'
                  }`}
                >
                  {textContent.split('\n').map((line, i) => (
                    <div key={i} className="flex gap-4 hover:bg-white/5">
                      <span className="w-10 shrink-0 text-right text-slate-500 select-none">{i + 1}</span>
                      <span className="flex-1">{line || ' '}</span>
                    </div>
                  ))}
                </pre>
              )}
            </div>
          </div>
        )}

        {/* UNSUPPORTED FALLBACK */}
        {!loading && !error && meta?.kind === 'unsupported' && (
          <div className="max-w-md space-y-4 rounded-3xl border border-white/10 bg-slate-900 p-8 text-center">
            <FileWarning className="mx-auto h-10 w-10 text-slate-400" />
            <div>
              <p className="text-base font-semibold text-white">暂不支持在线预览此格式</p>
              <p className="mt-1 text-xs text-slate-400">
                {item.name} ({formatBytes(meta.size)}) · {meta.mime}
              </p>
            </div>
            <a
              href={downloadHref}
              download={item.name}
              className="inline-flex items-center gap-1.5 rounded-xl bg-indigo-600 px-4 py-2 text-sm font-medium text-white hover:bg-indigo-500"
            >
              <Download className="h-4 w-4" />
              直接下载文件
            </a>
          </div>
        )}
      </div>
    </div>
  );
};

// Lightweight safe React Markdown renderer (zero dangerouslySetInnerHTML / zero XSS)
const SimpleMarkdown: React.FC<{ content: string }> = ({ content }) => {
  const blocks = useMemo(() => {
    const lines = content.replace(/\r\n/g, '\n').split('\n');
    const out: Array<{ type: string; text: string; lang?: string }> = [];
    let inCode = false;
    let codeLang = '';
    let codeBuf: string[] = [];

    for (const line of lines) {
      if (line.trim().startsWith('```')) {
        if (!inCode) {
          inCode = true;
          codeLang = line.trim().slice(3).trim();
          codeBuf = [];
        } else {
          out.push({ type: 'code', text: codeBuf.join('\n'), lang: codeLang });
          inCode = false;
          codeLang = '';
          codeBuf = [];
        }
        continue;
      }
      if (inCode) {
        codeBuf.push(line);
        continue;
      }
      if (/^#{1,3}\s+/.test(line)) {
        const lvl = line.match(/^(#{1,3})\s+/)?.[1].length || 1;
        out.push({ type: `h${lvl}`, text: line.replace(/^#{1,3}\s+/, '') });
      } else if (/^>\s?/.test(line)) {
        out.push({ type: 'quote', text: line.replace(/^>\s?/, '') });
      } else if (/^[-*+]\s+/.test(line)) {
        out.push({ type: 'li', text: line.replace(/^[-*+]\s+/, '') });
      } else if (/^---+$/.test(line.trim())) {
        out.push({ type: 'hr', text: '' });
      } else if (line.trim() === '') {
        out.push({ type: 'br', text: '' });
      } else {
        out.push({ type: 'p', text: line });
      }
    }
    if (inCode && codeBuf.length > 0) {
      out.push({ type: 'code', text: codeBuf.join('\n'), lang: codeLang });
    }
    return out;
  }, [content]);

  return (
    <div className="space-y-2.5 text-sm leading-relaxed text-slate-200">
      {blocks.map((b, i) => {
        if (b.type === 'h1') return <h1 key={i} className="border-b border-white/10 pb-2 text-xl font-bold text-white">{b.text}</h1>;
        if (b.type === 'h2') return <h2 key={i} className="pt-2 text-lg font-semibold text-white">{b.text}</h2>;
        if (b.type === 'h3') return <h3 key={i} className="pt-1 text-base font-semibold text-indigo-200">{b.text}</h3>;
        if (b.type === 'quote') return <blockquote key={i} className="border-l-2 border-indigo-400 pl-3 text-slate-300 italic">{b.text}</blockquote>;
        if (b.type === 'li') return <div key={i} className="flex gap-2 pl-2"><span className="text-indigo-400">•</span><span>{b.text}</span></div>;
        if (b.type === 'hr') return <hr key={i} className="border-white/10" />;
        if (b.type === 'code') {
          return (
            <pre key={i} className="overflow-x-auto rounded-xl border border-white/10 bg-slate-950 p-3 font-mono text-xs text-emerald-300">
              {b.text}
            </pre>
          );
        }
        if (b.type === 'br') return <div key={i} className="h-1" />;
        return <p key={i} className="break-words">{b.text}</p>;
      })}
    </div>
  );
};
