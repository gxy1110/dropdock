import React, { useCallback, useEffect, useState } from 'react';
import { Layout, NavTab } from './components/Layout';
import { NodesModal, NodesPanel } from './components/NodesModal';
import { api, getAdminToken, setActiveNodeContext, setAdminToken, setApiBaseUrl } from './lib/api';
import { desktopBridge, isTauriDesktop, ServerNode } from './lib/desktop';
import { DownloadsPage } from './pages/DownloadsPage';
import { FilesPage } from './pages/FilesPage';
import { LinksPage } from './pages/LinksPage';
import { LoginPage } from './pages/LoginPage';
import { PublicLinkPage } from './pages/PublicLinkPage';
import { SettingsPage } from './pages/SettingsPage';
import { TransfersPage } from './pages/TransfersPage';
import { TrashPage } from './pages/TrashPage';
import { TransferProvider } from './store/transfers';

const ACTIVE_NODE_KEY = 'dropdock_active_node_id';

function matchPublicLinkRoute(pathname: string): string | null {
  const m = pathname.match(/^\/[cs]\/([A-Za-z0-9_-]+)\/?$/);
  return m ? m[1] : null;
}

export const App: React.FC = () => {
  const desktopMode = isTauriDesktop();

  const [dark, setDark] = useState(() => {
    const saved = localStorage.getItem('dropdock_theme');
    if (saved) return saved === 'dark';
    return window.matchMedia('(prefers-color-scheme: dark)').matches;
  });

  const publicCode = desktopMode ? null : matchPublicLinkRoute(window.location.pathname);

  const [nodes, setNodes] = useState<ServerNode[]>([]);
  const [activeNode, setActiveNode] = useState<ServerNode | null>(null);
  const [nodesModalOpen, setNodesModalOpen] = useState(false);

  const [checkingAuth, setCheckingAuth] = useState(() => desktopMode || (!publicCode && Boolean(getAdminToken())));
  const [authed, setAuthed] = useState(false);
  const [sessionExpiresAt, setSessionExpiresAt] = useState(0);
  const [sessionNotice, setSessionNotice] = useState('');

  const [serverName, setServerName] = useState('DropDock Server');
  const [version, setVersion] = useState('');
  const [maxSessionHours, setMaxSessionHours] = useState(24);
  const [invalidateOnRestart, setInvalidateOnRestart] = useState(true);
  const [activeTab, setActiveTab] = useState<NavTab>('files');
  const [transfersSubTab, setTransfersSubTab] = useState<'uploads' | 'cloud' | 'tg'>('uploads');

  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark);
    localStorage.setItem('dropdock_theme', dark ? 'dark' : 'light');
  }, [dark]);

  const connectDesktopNode = useCallback(async (node: ServerNode) => {
    setCheckingAuth(true);
    setSessionNotice('');
    setAuthed(false);
    localStorage.setItem(ACTIVE_NODE_KEY, node.id);

    try {
      const probe = await desktopBridge.nodesProbe(node.id);
      const updatedList = await desktopBridge.nodesList();
      setNodes(updatedList);
      const fresh = updatedList.find((n) => n.id === node.id) || node;
      setActiveNode(fresh);

      if (!probe.active_url) {
        setActiveNodeContext(fresh.id, '', '');
        setServerName(fresh.name);
        setSessionNotice(probe.error || '当前节点不可达，请检查局域网或公网地址');
        setCheckingAuth(false);
        return;
      }

      setActiveNodeContext(fresh.id, probe.active_url, fresh.token || '');
      setServerName(probe.server_name || fresh.name);
      setVersion(probe.version);
      setMaxSessionHours(probe.session_ttl_hours || 24);
      setInvalidateOnRestart(probe.invalidate_on_restart);

      if (fresh.token) {
        try {
          const me = await api.me();
          setAuthed(true);
          setSessionExpiresAt(me.expires_at);
        } catch {
          await desktopBridge.nodesUpdateToken(fresh.id, '').catch(() => {});
          setAdminToken('');
          setAuthed(false);
          setSessionNotice('登录状态已过期或服务端已重启，请重新输入密码');
        }
      }
    } catch (e) {
      setSessionNotice(e instanceof Error ? e.message : '探测节点失败');
    } finally {
      setCheckingAuth(false);
    }
  }, []);

  const refreshNodesList = useCallback(async () => {
    if (!desktopMode) return;
    const list = await desktopBridge.nodesList();
    setNodes(list);
    setActiveNode((prev) => {
      if (!prev) return list[0] || null;
      return list.find((n) => n.id === prev.id) || list[0] || null;
    });
  }, [desktopMode]);

  // Boot effect for both Desktop & Web modes
  useEffect(() => {
    if (desktopMode) {
      let unlisten: (() => void) | null = null;
      desktopBridge
        .nodesList()
        .then(async (list) => {
          setNodes(list);
          if (list.length === 0) {
            setCheckingAuth(false);
            return;
          }
          const savedId = localStorage.getItem(ACTIVE_NODE_KEY);
          const chosen = list.find((n) => n.id === savedId) || list[0];
          await connectDesktopNode(chosen);
        })
        .catch(() => setCheckingAuth(false));

      desktopBridge
        .onNodeChannelSwitched((ev) => {
          setNodes((prev) =>
            prev.map((n) =>
              n.id === ev.node_id ? { ...n, active_channel: ev.channel, active_url: ev.active_url } : n,
            ),
          );
          setActiveNode((prev) => {
            if (prev && prev.id === ev.node_id) {
              setApiBaseUrl(ev.active_url);
              return { ...prev, active_channel: ev.channel, active_url: ev.active_url };
            }
            return prev;
          });
        })
        .then((fn) => {
          unlisten = fn;
        })
        .catch(() => {});

      const onUnauthorized = () => {
        setAuthed(false);
        setSessionExpiresAt(0);
        setSessionNotice('登录状态已失效（过期、服务重启或已注销），请重新登录');
      };
      window.addEventListener('dropdock:unauthorized', onUnauthorized);
      return () => {
        unlisten?.();
        window.removeEventListener('dropdock:unauthorized', onUnauthorized);
      };
    }

    // Standalone Web Mode
    api
      .ping()
      .then((res) => {
        setServerName(res.server_name);
        setVersion(res.version);
        if (res.session_ttl_hours) setMaxSessionHours(res.session_ttl_hours);
        if (typeof res.invalidate_on_restart === 'boolean') {
          setInvalidateOnRestart(res.invalidate_on_restart);
        }
      })
      .catch(() => {});

    if (!publicCode && getAdminToken()) {
      api
        .me()
        .then((me) => {
          setAuthed(true);
          setSessionExpiresAt(me.expires_at);
          setServerName(me.server_name);
          setMaxSessionHours(me.session_ttl_hours);
          setInvalidateOnRestart(me.invalidate_on_restart);
        })
        .catch(() => {
          setAdminToken('');
          setAuthed(false);
          setSessionNotice('登录状态已过期或服务端已重启，请重新输入密码');
        })
        .finally(() => {
          setCheckingAuth(false);
        });
    } else {
      setCheckingAuth(false);
    }

    const onUnauthorized = () => {
      setAuthed(false);
      setSessionExpiresAt(0);
      setSessionNotice('登录状态已失效（过期、服务重启或已注销），请重新登录');
    };
    window.addEventListener('dropdock:unauthorized', onUnauthorized);
    return () => window.removeEventListener('dropdock:unauthorized', onUnauthorized);
  }, [desktopMode, publicCode, connectDesktopNode]);

  if (publicCode) {
    return (
      <TransferProvider>
        <PublicLinkPage code={publicCode} />
      </TransferProvider>
    );
  }

  if (checkingAuth) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-slate-50 text-sm text-slate-500 dark:bg-slate-950 dark:text-slate-400">
        {desktopMode ? '正在探测局域网/公网端点并校验会话...' : '正在验证登录状态...'}
      </div>
    );
  }

  // Desktop first-run: no servers configured yet
  if (desktopMode && !activeNode) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-slate-50 p-6 dark:bg-slate-950">
        <NodesPanel
          standalone
          nodes={nodes}
          activeNodeId=""
          onSelectNode={(n) => connectDesktopNode(n)}
          onNodesChanged={refreshNodesList}
        />
      </div>
    );
  }

  if (!authed) {
    return (
      <>
        <LoginPage
          serverName={serverName}
          version={version}
          maxSessionHours={maxSessionHours}
          invalidateOnRestart={invalidateOnRestart}
          sessionNotice={sessionNotice}
          onOpenNodes={desktopMode ? () => setNodesModalOpen(true) : undefined}
          onSuccess={async (token, exp) => {
            if (desktopMode && activeNode) {
              await desktopBridge.nodesUpdateToken(activeNode.id, token).catch(() => {});
              await refreshNodesList();
            }
            setSessionNotice('');
            setSessionExpiresAt(exp);
            setAuthed(true);
          }}
        />
        {desktopMode && (
          <NodesModal
            open={nodesModalOpen}
            onClose={() => setNodesModalOpen(false)}
            nodes={nodes}
            activeNodeId={activeNode?.id || ''}
            onSelectNode={(n) => connectDesktopNode(n)}
            onNodesChanged={refreshNodesList}
          />
        )}
      </>
    );
  }

  return (
    <TransferProvider>
      <Layout
        activeTab={activeTab}
        onSelectTab={setActiveTab}
        serverName={serverName}
        desktopChannel={desktopMode ? activeNode?.active_channel : undefined}
        onOpenNodes={desktopMode ? () => setNodesModalOpen(true) : undefined}
        dark={dark}
        onToggleDark={() => setDark((d) => !d)}
        onLogout={async () => {
          if (desktopMode && activeNode) {
            await desktopBridge.nodesUpdateToken(activeNode.id, '').catch(() => {});
          }
          setAdminToken('');
          setAuthed(false);
          setSessionExpiresAt(0);
          setSessionNotice('');
        }}
      >
        {activeTab === 'files' && (
          <FilesPage
            key={activeNode?.id || 'web'}
            onOpenTransfers={() => {
              setTransfersSubTab('uploads');
              setActiveTab('transfers');
            }}
            onOpenCloudTransfers={() => {
              setTransfersSubTab('cloud');
              setActiveTab('transfers');
            }}
            onOpenTGTransfers={() => {
              setTransfersSubTab('tg');
              setActiveTab('transfers');
            }}
          />
        )}
        {activeTab === 'downloads' && (
          <DownloadsPage
            key={`dl-${activeNode?.id || 'web'}`}
            onOpenCloudTransfers={() => {
              setTransfersSubTab('cloud');
              setActiveTab('transfers');
            }}
            onOpenTGTransfers={() => {
              setTransfersSubTab('tg');
              setActiveTab('transfers');
            }}
          />
        )}
        {activeTab === 'transfers' && <TransfersPage initialSubTab={transfersSubTab} />}
        {activeTab === 'links' && <LinksPage />}
        {activeTab === 'trash' && <TrashPage />}
        {activeTab === 'settings' && (
          <SettingsPage
            sessionExpiresAt={sessionExpiresAt}
            onServerNameChanged={setServerName}
            onSessionUpdated={setSessionExpiresAt}
            onLoggedOutAll={async () => {
              if (desktopMode && activeNode) {
                await desktopBridge.nodesUpdateToken(activeNode.id, '').catch(() => {});
              }
              setAdminToken('');
              setAuthed(false);
              setSessionExpiresAt(0);
              setSessionNotice('已注销所有设备，请重新登录');
            }}
          />
        )}
      </Layout>

      {desktopMode && (
        <NodesModal
          open={nodesModalOpen}
          onClose={() => setNodesModalOpen(false)}
          nodes={nodes}
          activeNodeId={activeNode?.id || ''}
          onSelectNode={(n) => connectDesktopNode(n)}
          onNodesChanged={refreshNodesList}
        />
      )}
    </TransferProvider>
  );
};

export default App;
