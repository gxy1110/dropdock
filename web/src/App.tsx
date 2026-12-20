import React, { useEffect, useState } from 'react';
import { Layout, NavTab } from './components/Layout';
import { api, getAdminToken, setAdminToken } from './lib/api';
import { FilesPage } from './pages/FilesPage';
import { LinksPage } from './pages/LinksPage';
import { LoginPage } from './pages/LoginPage';
import { PublicLinkPage } from './pages/PublicLinkPage';
import { SettingsPage } from './pages/SettingsPage';
import { TransfersPage } from './pages/TransfersPage';
import { TrashPage } from './pages/TrashPage';
import { TransferProvider } from './store/transfers';

function matchPublicLinkRoute(pathname: string): string | null {
  const m = pathname.match(/^\/[cs]\/([A-Za-z0-9_-]+)\/?$/);
  return m ? m[1] : null;
}

export const App: React.FC = () => {
  const [dark, setDark] = useState(() => {
    const saved = localStorage.getItem('dropdock_theme');
    if (saved) return saved === 'dark';
    return window.matchMedia('(prefers-color-scheme: dark)').matches;
  });

  const publicCode = matchPublicLinkRoute(window.location.pathname);

  // Never trust localStorage token blindly — verify against /api/auth/me before showing panel.
  const [checkingAuth, setCheckingAuth] = useState(() => !publicCode && Boolean(getAdminToken()));
  const [authed, setAuthed] = useState(false);
  const [sessionExpiresAt, setSessionExpiresAt] = useState(0);
  const [sessionNotice, setSessionNotice] = useState('');

  const [serverName, setServerName] = useState('DropDock Server');
  const [version, setVersion] = useState('');
  const [maxSessionHours, setMaxSessionHours] = useState(24);
  const [invalidateOnRestart, setInvalidateOnRestart] = useState(true);
  const [activeTab, setActiveTab] = useState<NavTab>('files');

  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark);
    localStorage.setItem('dropdock_theme', dark ? 'dark' : 'light');
  }, [dark]);

  useEffect(() => {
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
  }, [publicCode]);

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
        正在验证登录状态...
      </div>
    );
  }

  if (!authed) {
    return (
      <LoginPage
        serverName={serverName}
        version={version}
        maxSessionHours={maxSessionHours}
        invalidateOnRestart={invalidateOnRestart}
        sessionNotice={sessionNotice}
        onSuccess={(exp) => {
          setSessionNotice('');
          setSessionExpiresAt(exp);
          setAuthed(true);
        }}
      />
    );
  }

  return (
    <TransferProvider>
      <Layout
        activeTab={activeTab}
        onSelectTab={setActiveTab}
        serverName={serverName}
        dark={dark}
        onToggleDark={() => setDark((d) => !d)}
        onLogout={() => {
          setAdminToken('');
          setAuthed(false);
          setSessionExpiresAt(0);
          setSessionNotice('');
        }}
      >
        {activeTab === 'files' && <FilesPage onOpenTransfers={() => setActiveTab('transfers')} />}
        {activeTab === 'transfers' && <TransfersPage />}
        {activeTab === 'links' && <LinksPage />}
        {activeTab === 'trash' && <TrashPage />}
        {activeTab === 'settings' && (
          <SettingsPage
            sessionExpiresAt={sessionExpiresAt}
            onServerNameChanged={setServerName}
            onSessionUpdated={setSessionExpiresAt}
            onLoggedOutAll={() => {
              setAdminToken('');
              setAuthed(false);
              setSessionExpiresAt(0);
              setSessionNotice('已注销所有设备，请重新登录');
            }}
          />
        )}
      </Layout>
    </TransferProvider>
  );
};

export default App;
