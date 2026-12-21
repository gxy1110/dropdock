import React, { useState } from 'react';
import {
  ArrowUpDown,
  ChevronDown,
  ChevronUp,
  CloudDownload,
  FolderOpen,
  Globe,
  HardDriveUpload,
  Link2,
  LogOut,
  Moon,
  Server,
  Settings,
  Sun,
  Trash2,
  Wifi,
} from 'lucide-react';
import { formatSpeed } from '../lib/format';
import { useTransfers } from '../store/transfers';
import { TransferCard } from './TransferCard';

export type NavTab = 'files' | 'downloads' | 'transfers' | 'trash' | 'links' | 'settings';

interface Props {
  activeTab: NavTab;
  onSelectTab: (tab: NavTab) => void;
  serverName: string;
  desktopChannel?: 'lan' | 'wan' | 'offline' | '';
  onOpenNodes?: () => void;
  dark: boolean;
  onToggleDark: () => void;
  onLogout: () => void;
  children: React.ReactNode;
}

export const Layout: React.FC<Props> = ({
  activeTab,
  onSelectTab,
  serverName,
  desktopChannel,
  onOpenNodes,
  dark,
  onToggleDark,
  onLogout,
  children,
}) => {
  const { tasks, activeCount, totalSpeedBps, pauseTask, resumeTask, cancelTask } = useTransfers();
  const [drawerOpen, setDrawerOpen] = useState(false);

  const navItems: Array<{ id: NavTab; label: string; icon: React.ComponentType<{ className?: string }>; badge?: number }> = [
    { id: 'files', label: '文件', icon: FolderOpen },
    { id: 'downloads', label: '离线下载', icon: CloudDownload },
    { id: 'transfers', label: '传输/云盘', icon: ArrowUpDown, badge: activeCount },
    { id: 'links', label: '链接', icon: Link2 },
    { id: 'trash', label: '回收站', icon: Trash2 },
    { id: 'settings', label: '设置', icon: Settings },
  ];

  return (
    <div className="flex min-h-screen flex-col md:flex-row">
      {/* Desktop Sidebar */}
      <aside className="hidden w-60 shrink-0 flex-col border-r border-slate-200 bg-white md:flex dark:border-slate-800 dark:bg-slate-900">
        <div className="border-b border-slate-200 px-4 py-4 dark:border-slate-800">
          <div className="flex items-center gap-2.5">
            <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-indigo-600 text-white shadow-sm">
              <HardDriveUpload className="h-5 w-5" />
            </div>
            <div className="min-w-0 flex-1">
              <div className="truncate text-sm font-bold tracking-tight text-slate-900 dark:text-white">DropDock</div>
              <div className="truncate text-xs text-slate-500 dark:text-slate-400" title={serverName}>
                {serverName}
              </div>
            </div>
          </div>
          {onOpenNodes && (
            <button
              type="button"
              onClick={onOpenNodes}
              className="mt-3 flex w-full items-center justify-between rounded-xl border border-slate-200 bg-slate-50 px-2.5 py-1.5 text-xs font-medium text-slate-700 transition hover:border-indigo-400 hover:bg-indigo-50/50 dark:border-slate-800 dark:bg-slate-800/70 dark:text-slate-200"
            >
              <span className="flex items-center gap-1.5 truncate">
                <Server className="h-3.5 w-3.5 text-indigo-500" />
                切换服务端
              </span>
              {desktopChannel === 'lan' && (
                <span className="inline-flex items-center gap-0.5 rounded-full bg-emerald-100 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300">
                  <Wifi className="h-2.5 w-2.5" />
                  LAN
                </span>
              )}
              {desktopChannel === 'wan' && (
                <span className="inline-flex items-center gap-0.5 rounded-full bg-amber-100 px-1.5 py-0.5 text-[10px] font-semibold text-amber-700 dark:bg-amber-950 dark:text-amber-300">
                  <Globe className="h-2.5 w-2.5" />
                  WAN
                </span>
              )}
            </button>
          )}
        </div>

        <nav className="flex-1 space-y-1 p-3">
          {navItems.map((item) => {
            const Icon = item.icon;
            const active = activeTab === item.id;
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => onSelectTab(item.id)}
                className={`flex w-full items-center justify-between rounded-xl px-3.5 py-2.5 text-sm font-medium transition ${
                  active
                    ? 'bg-indigo-50 text-indigo-700 dark:bg-indigo-950/60 dark:text-indigo-300'
                    : 'text-slate-600 hover:bg-slate-100 hover:text-slate-900 dark:text-slate-400 dark:hover:bg-slate-800/70 dark:hover:text-slate-100'
                }`}
              >
                <span className="flex items-center gap-2.5">
                  <Icon className="h-4 w-4" />
                  {item.label}
                </span>
                {item.badge ? (
                  <span className="rounded-full bg-indigo-600 px-2 py-0.5 text-[11px] font-semibold text-white tabular-nums">
                    {item.badge}
                  </span>
                ) : null}
              </button>
            );
          })}
        </nav>

        <div className="border-t border-slate-200 p-3 dark:border-slate-800">
          <div className="flex items-center justify-between gap-2">
            <button
              type="button"
              onClick={onToggleDark}
              className="flex flex-1 items-center justify-center gap-1.5 rounded-xl px-3 py-2 text-xs font-medium text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
            >
              {dark ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
              {dark ? '浅色模式' : '深色模式'}
            </button>
            <button
              type="button"
              onClick={onLogout}
              title="退出登录"
              className="rounded-xl p-2 text-slate-500 hover:bg-rose-50 hover:text-rose-600 dark:hover:bg-rose-950/40 dark:hover:text-rose-400"
            >
              <LogOut className="h-4 w-4" />
            </button>
          </div>
        </div>
      </aside>

      {/* Mobile Top Bar */}
      <header className="sticky top-0 z-30 flex items-center justify-between border-b border-slate-200 bg-white/90 px-4 py-3 backdrop-blur-md md:hidden dark:border-slate-800 dark:bg-slate-900/90">
        <div className="flex items-center gap-2">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-indigo-600 text-white">
            <HardDriveUpload className="h-4 w-4" />
          </div>
          <div className="min-w-0">
            <div className="text-sm font-bold">DropDock</div>
            <div className="max-w-[160px] truncate text-[11px] text-slate-500">{serverName}</div>
          </div>
        </div>
        <div className="flex items-center gap-1">
          <button
            type="button"
            onClick={onToggleDark}
            className="rounded-lg p-2 text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800"
            aria-label="切换主题"
          >
            {dark ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
          </button>
          <button
            type="button"
            onClick={onLogout}
            className="rounded-lg p-2 text-slate-500 hover:bg-rose-50 hover:text-rose-600 dark:hover:bg-rose-950/40"
            aria-label="退出登录"
          >
            <LogOut className="h-4 w-4" />
          </button>
        </div>
      </header>

      {/* Main Content */}
      <main className="flex-1 overflow-x-hidden pb-20 md:pb-12">
        <div className="mx-auto max-w-6xl p-4 sm:p-6">{children}</div>
      </main>

      {/* Floating Mini Transfer Drawer (Desktop, when not on Transfers tab) */}
      {tasks.length > 0 && activeTab !== 'transfers' && (
        <div className="fixed right-5 bottom-5 z-40 hidden w-96 overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-2xl md:block dark:border-slate-800 dark:bg-slate-900">
          <button
            type="button"
            onClick={() => setDrawerOpen((v) => !v)}
            className="flex w-full items-center justify-between bg-slate-900 px-4 py-2.5 text-left text-xs font-medium text-white dark:bg-indigo-600"
          >
            <span className="flex items-center gap-2 tabular-nums">
              <ArrowUpDown className="h-3.5 w-3.5" />
              {activeCount > 0
                ? `正在传输 ${activeCount} 项 · ${formatSpeed(totalSpeedBps)}`
                : `传输列表 (${tasks.length})`}
            </span>
            {drawerOpen ? <ChevronDown className="h-4 w-4" /> : <ChevronUp className="h-4 w-4" />}
          </button>
          {drawerOpen && (
            <div className="max-h-80 space-y-2 overflow-y-auto p-3">
              {tasks.slice(0, 6).map((t) => (
                <TransferCard
                  key={t.localId}
                  task={t}
                  compact
                  onPause={pauseTask}
                  onResume={resumeTask}
                  onCancel={(id) => cancelTask(id, true)}
                />
              ))}
              <button
                type="button"
                onClick={() => {
                  setDrawerOpen(false);
                  onSelectTab('transfers');
                }}
                className="w-full rounded-xl py-1.5 text-center text-xs font-medium text-indigo-600 hover:bg-indigo-50 dark:text-indigo-400 dark:hover:bg-indigo-950/50"
              >
                前往传输中心查看全部 →
              </button>
            </div>
          )}
        </div>
      )}

      {/* Mobile Bottom Nav */}
      <nav className="fixed right-0 bottom-0 left-0 z-30 flex border-t border-slate-200 bg-white/95 backdrop-blur-md md:hidden dark:border-slate-800 dark:bg-slate-900/95">
        {navItems.map((item) => {
          const Icon = item.icon;
          const active = activeTab === item.id;
          return (
            <button
              key={item.id}
              type="button"
              onClick={() => onSelectTab(item.id)}
              className={`relative flex flex-1 flex-col items-center gap-0.5 py-2 text-[11px] font-medium ${
                active ? 'text-indigo-600 dark:text-indigo-400' : 'text-slate-500 dark:text-slate-400'
              }`}
            >
              <Icon className="h-5 w-5" />
              <span>{item.label}</span>
              {item.badge ? (
                <span className="absolute top-1 right-1/4 rounded-full bg-indigo-600 px-1.5 text-[10px] font-bold text-white tabular-nums">
                  {item.badge}
                </span>
              ) : null}
            </button>
          );
        })}
      </nav>
    </div>
  );
};
