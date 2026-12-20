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
  const [authed, setAuthed] = useState(() => Boolean(getAdminToken()));
  const [serverName, setServerName] = useState('DropDock Server');
  const [version, setVersion] = useState('');
  const [activeTab, setActiveTab] = useState<NavTab>('files');

  const publicCode = matchPublicLinkRoute(window.location.pathname);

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
      })
      .catch(() => {});

    const onUnauthorized = () => setAuthed(false);
    window.addEventListener('dropdock:unauthorized', onUnauthorized);
    return () => window.removeEventListener('dropdock:unauthorized', onUnauthorized);
  }, []);

  if (publicCode) {
    return (
      <TransferProvider>
        <PublicLinkPage code={publicCode} />
      </TransferProvider>
    );
  }

  if (!authed) {
    return (
      <LoginPage
        serverName={serverName}
        version={version}
        onSuccess={() => setAuthed(true)}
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
        }}
      >
        {activeTab === 'files' && <FilesPage onOpenTransfers={() => setActiveTab('transfers')} />}
        {activeTab === 'transfers' && <TransfersPage />}
        {activeTab === 'links' && <LinksPage />}
        {activeTab === 'trash' && <TrashPage />}
        {activeTab === 'settings' && <SettingsPage onServerNameChanged={setServerName} />}
      </Layout>
    </TransferProvider>
  );
};

export default App;
