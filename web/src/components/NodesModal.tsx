import React, { useState } from 'react';
import {
  CheckCircle2,
  Globe,
  HardDriveUpload,
  Plus,
  RefreshCw,
  Server,
  Trash2,
  Wifi,
  WifiOff,
} from 'lucide-react';
import { desktopBridge, ServerNode } from '../lib/desktop';
import { Modal } from './Modal';

interface PanelProps {
  nodes: ServerNode[];
  activeNodeId: string;
  onSelectNode: (node: ServerNode) => void;
  onNodesChanged: () => Promise<void>;
  standalone?: boolean;
}

export const NodesPanel: React.FC<PanelProps> = ({
  nodes,
  activeNodeId,
  onSelectNode,
  onNodesChanged,
  standalone = false,
}) => {
  const [editing, setEditing] = useState<ServerNode | null>(
    nodes.length === 0
      ? {
          id: '',
          name: '',
          lan_url: '',
          wan_url: '',
          server_id: '',
          token: '',
          prefer_lan: true,
          active_channel: '',
          active_url: '',
        }
      : null,
  );
  const [testing, setTesting] = useState(false);
  const [testMsg, setTestMsg] = useState('');
  const [testErr, setTestErr] = useState('');
  const [saving, setSaving] = useState(false);
  const [probingId, setProbingId] = useState('');

  const startNew = () => {
    setTestMsg('');
    setTestErr('');
    setEditing({
      id: '',
      name: '',
      lan_url: '',
      wan_url: '',
      server_id: '',
      token: '',
      prefer_lan: true,
      active_channel: '',
      active_url: '',
    });
  };

  const handleTest = async () => {
    if (!editing) return;
    if (!editing.lan_url.trim() && !editing.wan_url.trim()) {
      setTestErr('请至少填写局域网地址或公网地址之一');
      return;
    }
    setTesting(true);
    setTestErr('');
    setTestMsg('');
    try {
      const results: string[] = [];
      let detectedId = editing.server_id;
      let detectedName = editing.name;

      if (editing.lan_url.trim()) {
        try {
          const r = await desktopBridge.nodesPingUrl(editing.lan_url.trim());
          results.push(`LAN 可达 (${r.server_name} v${r.version})`);
          if (!detectedId) detectedId = r.server_id;
          if (!detectedName) detectedName = r.server_name;
        } catch {
          results.push('LAN 当前不可达');
        }
      }
      if (editing.wan_url.trim()) {
        try {
          const r = await desktopBridge.nodesPingUrl(editing.wan_url.trim());
          if (detectedId && r.server_id !== detectedId) {
            setTestErr('警告：LAN 与 WAN 指向了不同的 DropDock 服务端（server_id 不一致）！');
            return;
          }
          results.push(`WAN 可达 (${r.server_name} v${r.version})`);
          if (!detectedId) detectedId = r.server_id;
          if (!detectedName) detectedName = r.server_name;
        } catch {
          results.push('WAN 当前不可达');
        }
      }

      if (!detectedId) {
        setTestErr(results.join(' · ') + '，请检查地址与端口');
        return;
      }

      setEditing({ ...editing, server_id: detectedId, name: detectedName });
      setTestMsg(results.join(' · '));
    } finally {
      setTesting(false);
    }
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editing) return;
    if (!editing.lan_url.trim() && !editing.wan_url.trim()) {
      setTestErr('请至少填写一个服务端地址');
      return;
    }
    setSaving(true);
    setTestErr('');
    try {
      const saved = await desktopBridge.nodesSave(editing);
      await desktopBridge.nodesProbe(saved.id).catch(() => {});
      await onNodesChanged();
      setEditing(null);
      if (nodes.length === 0 || saved.id === activeNodeId) {
        const refreshed = (await desktopBridge.nodesList()).find((n) => n.id === saved.id) || saved;
        onSelectNode(refreshed);
      }
    } catch (err) {
      setTestErr(err instanceof Error ? err.message : '保存节点失败');
    } finally {
      setSaving(false);
    }
  };

  const handleProbe = async (node: ServerNode) => {
    setProbingId(node.id);
    try {
      await desktopBridge.nodesProbe(node.id);
      await onNodesChanged();
    } finally {
      setProbingId('');
    }
  };

  const handleDelete = async (node: ServerNode) => {
    if (!window.confirm(`确定移除服务端节点「${node.name}」吗？`)) return;
    await desktopBridge.nodesDelete(node.id);
    await onNodesChanged();
  };

  return (
    <div className={standalone ? 'mx-auto w-full max-w-xl space-y-6' : 'space-y-4'}>
      {standalone && (
        <div className="text-center">
          <div className="mx-auto mb-3 flex h-14 w-14 items-center justify-center rounded-2xl bg-indigo-600 text-white shadow-lg shadow-indigo-600/25">
            <HardDriveUpload className="h-7 w-7" />
          </div>
          <h1 className="text-xl font-bold text-slate-900 dark:text-white">连接 DropDock 服务端</h1>
          <p className="mt-1 text-xs text-slate-500 dark:text-slate-400">
            支持添加多个服务端（如家里 iStoreOS 与公网 VPS），同节点可配置 LAN + WAN 双地址自动无缝切网续传
          </p>
        </div>
      )}

      {!editing && (
        <div className="space-y-3">
          <div className="flex items-center justify-between">
            <span className="text-xs font-medium text-slate-500">已配置服务端节点 ({nodes.length})</span>
            <button
              type="button"
              onClick={startNew}
              className="inline-flex items-center gap-1 rounded-xl bg-indigo-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-indigo-500"
            >
              <Plus className="h-3.5 w-3.5" />
              添加节点
            </button>
          </div>

          <div className="space-y-2.5">
            {nodes.map((node) => {
              const isActive = node.id === activeNodeId;
              return (
                <div
                  key={node.id}
                  className={`rounded-2xl border p-3.5 transition ${
                    isActive
                      ? 'border-indigo-500 bg-indigo-50/40 dark:border-indigo-500 dark:bg-indigo-950/30'
                      : 'border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900'
                  }`}
                >
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <Server className="h-4 w-4 text-indigo-500" />
                        <span className="truncate text-sm font-semibold text-slate-900 dark:text-white">
                          {node.name}
                        </span>
                        {node.active_channel === 'lan' && (
                          <span className="inline-flex items-center gap-1 rounded-full bg-emerald-100 px-2 py-0.5 text-[11px] font-medium text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300">
                            <Wifi className="h-3 w-3" />
                            LAN 内网直连
                          </span>
                        )}
                        {node.active_channel === 'wan' && (
                          <span className="inline-flex items-center gap-1 rounded-full bg-amber-100 px-2 py-0.5 text-[11px] font-medium text-amber-700 dark:bg-amber-950 dark:text-amber-300">
                            <Globe className="h-3 w-3" />
                            WAN 公网
                          </span>
                        )}
                        {node.active_channel === 'offline' && (
                          <span className="inline-flex items-center gap-1 rounded-full bg-rose-100 px-2 py-0.5 text-[11px] font-medium text-rose-700 dark:bg-rose-950 dark:text-rose-300">
                            <WifiOff className="h-3 w-3" />
                            离线
                          </span>
                        )}
                      </div>
                      <div className="mt-1 space-y-0.5 font-mono text-[11px] text-slate-500 dark:text-slate-400">
                        {node.lan_url && <div className="truncate">LAN: {node.lan_url}</div>}
                        {node.wan_url && <div className="truncate">WAN: {node.wan_url}</div>}
                      </div>
                    </div>

                    <div className="flex shrink-0 items-center gap-1">
                      {!isActive && (
                        <button
                          type="button"
                          onClick={() => onSelectNode(node)}
                          className="rounded-lg bg-indigo-600 px-2.5 py-1 text-xs font-medium text-white hover:bg-indigo-500"
                        >
                          切换
                        </button>
                      )}
                      <button
                        type="button"
                        onClick={() => handleProbe(node)}
                        title="重新探测 LAN/WAN"
                        className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800"
                      >
                        <RefreshCw className={`h-3.5 w-3.5 ${probingId === node.id ? 'animate-spin' : ''}`} />
                      </button>
                      <button
                        type="button"
                        onClick={() => {
                          setTestErr('');
                          setTestMsg('');
                          setEditing(node);
                        }}
                        className="rounded-lg px-2 py-1 text-xs text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800"
                      >
                        编辑
                      </button>
                      <button
                        type="button"
                        onClick={() => handleDelete(node)}
                        title="删除节点"
                        className="rounded-lg p-1.5 text-rose-500 hover:bg-rose-50 dark:hover:bg-rose-950/40"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      )}

      {editing && (
        <form
          onSubmit={handleSave}
          className="space-y-3.5 rounded-2xl border border-slate-200 bg-white p-4 dark:border-slate-800 dark:bg-slate-900"
        >
          <div className="text-sm font-semibold text-slate-900 dark:text-white">
            {editing.id ? '编辑服务端节点' : '添加服务端节点'}
          </div>

          <label className="block space-y-1">
            <span className="text-xs font-medium text-slate-500">节点名称</span>
            <input
              value={editing.name}
              onChange={(e) => setEditing({ ...editing, name: e.target.value })}
              placeholder="例如：家里 iStoreOS / 新加坡 VPS"
              className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 text-sm outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-800"
            />
          </label>

          <label className="block space-y-1">
            <span className="text-xs font-medium text-slate-500">局域网地址（可选，优先满速直连）</span>
            <input
              value={editing.lan_url}
              onChange={(e) => setEditing({ ...editing, lan_url: e.target.value })}
              placeholder="http://192.168.31.62:9080"
              className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-sm outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-800"
            />
          </label>

          <label className="block space-y-1">
            <span className="text-xs font-medium text-slate-500">公网地址（可选，离家/外网自动切换）</span>
            <input
              value={editing.wan_url}
              onChange={(e) => setEditing({ ...editing, wan_url: e.target.value })}
              placeholder="https://nas.example.com"
              className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3 py-2 font-mono text-sm outline-none focus:border-indigo-500 focus:bg-white dark:border-slate-700 dark:bg-slate-800"
            />
          </label>

          <label className="flex cursor-pointer items-center gap-2 text-xs text-slate-600 dark:text-slate-300">
            <input
              type="checkbox"
              checked={editing.prefer_lan}
              onChange={(e) => setEditing({ ...editing, prefer_lan: e.target.checked })}
              className="h-4 w-4 rounded text-indigo-600"
            />
            <span>内网可达时自动优先切换局域网通道（支持大文件上传中途无缝切网续传）</span>
          </label>

          {testMsg && (
            <div className="flex items-center gap-1.5 rounded-xl bg-emerald-50 px-3 py-2 text-xs text-emerald-700 dark:bg-emerald-950/40 dark:text-emerald-300">
              <CheckCircle2 className="h-4 w-4 shrink-0" />
              <span>{testMsg}</span>
            </div>
          )}
          {testErr && (
            <div className="rounded-xl bg-rose-50 px-3 py-2 text-xs text-rose-600 dark:bg-rose-950/40 dark:text-rose-400">
              {testErr}
            </div>
          )}

          <div className="flex flex-wrap items-center justify-between gap-2 pt-1">
            <button
              type="button"
              disabled={testing}
              onClick={handleTest}
              className="inline-flex items-center gap-1.5 rounded-xl border border-slate-200 px-3 py-2 text-xs font-medium text-slate-700 hover:bg-slate-50 dark:border-slate-700 dark:text-slate-200 dark:hover:bg-slate-800"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${testing ? 'animate-spin' : ''}`} />
              测试双地址连通性
            </button>
            <div className="flex items-center gap-2">
              {nodes.length > 0 && (
                <button
                  type="button"
                  onClick={() => setEditing(null)}
                  className="rounded-xl px-3.5 py-2 text-xs text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800"
                >
                  取消
                </button>
              )}
              <button
                type="submit"
                disabled={saving}
                className="rounded-xl bg-indigo-600 px-4 py-2 text-xs font-semibold text-white hover:bg-indigo-500 disabled:opacity-50"
              >
                {saving ? '保存中...' : '保存并连接'}
              </button>
            </div>
          </div>
        </form>
      )}
    </div>
  );
};

interface ModalProps extends Omit<PanelProps, 'standalone'> {
  open: boolean;
  onClose: () => void;
}

export const NodesModal: React.FC<ModalProps> = ({ open, onClose, ...rest }) => (
  <Modal open={open} onClose={onClose} title="多服务端节点与 LAN/WAN 切换" maxWidthClass="max-w-lg">
    <NodesPanel
      {...rest}
      onSelectNode={(n) => {
        rest.onSelectNode(n);
        onClose();
      }}
    />
  </Modal>
);
