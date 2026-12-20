import React, { useCallback, useEffect, useState } from 'react';
import { Check, Copy, Download, Eye, EyeOff, Lock, RefreshCw, Trash2, Upload } from 'lucide-react';
import { ShareLinkItem, api, getApiBaseUrl } from '../lib/api';
import { copyText } from '../lib/clipboard';
import { formatBytes, formatTime } from '../lib/format';

export const LinksPage: React.FC = () => {
  const [links, setLinks] = useState<ShareLinkItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [copiedId, setCopiedId] = useState('');

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await api.listLinks();
      setLinks(res.links);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const linkOrigin = getApiBaseUrl() || window.location.origin;

  const copyLink = async (lnk: ShareLinkItem) => {
    const url = `${linkOrigin}/${lnk.type === 'collect' ? 'c' : 's'}/${lnk.code}`;
    const ok = await copyText(url);
    if (ok) {
      setCopiedId(lnk.id);
      setTimeout(() => setCopiedId(''), 1800);
    } else {
      window.prompt('当前浏览器限制自动复制，请手动复制链接：', url);
    }
  };

  const handleDelete = async (id: string) => {
    if (!window.confirm('确定吊销并删除该临时链接吗？访客将立即无法访问。')) return;
    await api.deleteLink(id);
    load();
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-bold text-slate-900 dark:text-white">临时收集与分享链接</h1>
          <p className="mt-0.5 text-xs text-slate-500 dark:text-slate-400">
            在“文件”页面任意目录或文件上点击链接图标即可生成；收集链接同样具备断点续传能力
          </p>
        </div>
        <button
          type="button"
          onClick={load}
          className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-600 hover:bg-slate-50 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-300"
        >
          <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
          刷新
        </button>
      </div>

      <div className="space-y-3">
        {links.length === 0 ? (
          <div className="rounded-2xl border border-slate-200 bg-white px-6 py-16 text-center text-sm text-slate-400 dark:border-slate-800 dark:bg-slate-900">
            暂无已创建的临时链接
          </div>
        ) : (
          links.map((lnk) => {
            const expired = lnk.expires_at > 0 && Date.now() / 1000 > lnk.expires_at;
            const url = `${linkOrigin}/${lnk.type === 'collect' ? 'c' : 's'}/${lnk.code}`;
            return (
              <div
                key={lnk.id}
                className="flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-slate-200 bg-white p-4 dark:border-slate-800 dark:bg-slate-900"
              >
                <div className="min-w-0 flex-1 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span
                      className={`inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-xs font-semibold ${
                        lnk.type === 'collect'
                          ? 'bg-indigo-100 text-indigo-700 dark:bg-indigo-950 dark:text-indigo-300'
                          : 'bg-emerald-100 text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300'
                      }`}
                    >
                      {lnk.type === 'collect' ? <Upload className="h-3 w-3" /> : <Download className="h-3 w-3" />}
                      {lnk.type === 'collect' ? '文件收集' : '文件分享'}
                    </span>
                    {lnk.has_password && (
                      <span className="inline-flex items-center gap-1 rounded-full bg-slate-100 px-2 py-0.5 text-[11px] text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                        <Lock className="h-3 w-3" />
                        需提取码
                      </span>
                    )}
                    {lnk.type === 'collect' && (
                      <span className="inline-flex items-center gap-1 rounded-full bg-slate-100 px-2 py-0.5 text-[11px] text-slate-600 dark:bg-slate-800 dark:text-slate-300">
                        {lnk.allow_list ? <Eye className="h-3 w-3" /> : <EyeOff className="h-3 w-3" />}
                        {lnk.allow_list ? '可见目录' : '盲盒模式'}
                      </span>
                    )}
                    {expired && (
                      <span className="rounded-full bg-rose-100 px-2 py-0.5 text-[11px] font-medium text-rose-700 dark:bg-rose-950 dark:text-rose-300">
                        已过期
                      </span>
                    )}
                  </div>

                  <p className="truncate font-mono text-sm font-medium text-slate-800 dark:text-slate-200">
                    /{lnk.root_id}/{lnk.rel_path}
                  </p>
                  <p className="truncate font-mono text-xs text-slate-400">{url}</p>

                  <div className="flex flex-wrap gap-3 text-xs text-slate-500 tabular-nums dark:text-slate-400">
                    {lnk.type === 'collect' ? (
                      <>
                        <span>已收 {formatBytes(lnk.used_total_size)}</span>
                        {lnk.max_total_size > 0 && <span>总限额 {formatBytes(lnk.max_total_size)}</span>}
                        {lnk.max_file_size > 0 && <span>单文件限 {formatBytes(lnk.max_file_size)}</span>}
                      </>
                    ) : (
                      <span>
                        已下载 {lnk.download_count} 次{lnk.max_downloads > 0 ? ` / ${lnk.max_downloads}` : ''}
                      </span>
                    )}
                    <span>有效期：{lnk.expires_at ? formatTime(lnk.expires_at) : '永久'}</span>
                  </div>
                </div>

                <div className="flex shrink-0 items-center gap-2">
                  <button
                    type="button"
                    onClick={() => copyLink(lnk)}
                    className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 px-3 py-1.5 text-xs font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-200 dark:hover:bg-slate-800"
                  >
                    {copiedId === lnk.id ? <Check className="h-3.5 w-3.5 text-emerald-500" /> : <Copy className="h-3.5 w-3.5" />}
                    {copiedId === lnk.id ? '已复制' : '复制链接'}
                  </button>
                  <button
                    type="button"
                    onClick={() => handleDelete(lnk.id)}
                    className="rounded-xl border border-rose-200 p-2 text-rose-600 hover:bg-rose-50 dark:border-rose-900 dark:text-rose-400 dark:hover:bg-rose-950/40"
                    title="吊销链接"
                  >
                    <Trash2 className="h-4 w-4" />
                  </button>
                </div>
              </div>
            );
          })
        )}
      </div>
    </div>
  );
};
