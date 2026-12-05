import { useEffect, useState } from 'react';
import { loadSystem, api } from './api';
import type { SystemInfo, StatusView } from './types';
import Dashboard from './pages/Dashboard';
import Clients from './pages/Clients';
import Settings from './pages/Settings';
import Diagnostics from './pages/Diagnostics';

type Page = 'dashboard' | 'clients' | 'settings' | 'diagnostics';

const NAV: Array<{ key: Page; label: string; icon: string }> = [
  { key: 'dashboard', label: '总览', icon: '▦' },
  { key: 'clients', label: '客户端管理', icon: '◈' },
  { key: 'settings', label: '服务端设置', icon: '⚙' },
  { key: 'diagnostics', label: '诊断', icon: '◎' },
];

export default function App() {
  const [page, setPage] = useState<Page>('dashboard');
  const [system, setSystem] = useState<SystemInfo | null>(null);
  const [status, setStatus] = useState<StatusView | null>(null);
  const [error, setError] = useState('');
  const [reloadKey, setReloadKey] = useState(0);

  useEffect(() => {
    loadSystem()
      .then(setSystem)
      .catch((e) => setError(String(e.message || e)));
  }, [reloadKey]);

  useEffect(() => {
    api.status()
      .then(setStatus)
      .catch(() => setStatus(null));
    const timer = setInterval(() => {
      api.status().then(setStatus).catch(() => {});
    }, 5000);
    return () => clearInterval(timer);
  }, [reloadKey]);

  const running = status?.exists && status?.up;
  const reload = () => setReloadKey((k) => k + 1);

  return (
    <div className="app">
      <aside className="sidebar">
        <div className="brand">
          <div className="brand-mark">GW</div>
          <div>
            <div className="brand-name">FN-WireGuard Server</div>
            <div className="brand-sub">飞牛 NAS · VPN 服务端</div>
          </div>
        </div>
        <nav className="nav">
          {NAV.map((item) => (
            <button
              key={item.key}
              className={`nav-item ${page === item.key ? 'active' : ''}`}
              onClick={() => setPage(item.key)}
            >
              <span>{item.icon}</span>
              {item.label}
            </button>
          ))}
        </nav>
      </aside>

      <main className="main">
        <div className="topbar">
          <div>
            <h1>{NAV.find((n) => n.key === page)?.label}</h1>
            <p className="subtitle">在飞牛 NAS 上运行 WireGuard 服务端，通过网页管理客户端</p>
          </div>
          <span className={`badge ${running ? 'ok' : 'warn'}`}>
            <span className={`state-dot ${running ? 'ok' : 'warn'}`} />
            {running ? '服务端运行中' : '服务端已停止'}
          </span>
        </div>

        {error && <div className="error">加载失败：{error}</div>}

        {page === 'dashboard' && (
          <Dashboard system={system} status={status} onReload={reload} />
        )}
        {page === 'clients' && <Clients reloadKey={reloadKey} />}
        {page === 'settings' && (
          <Settings system={system} status={status} onChanged={reload} />
        )}
        {page === 'diagnostics' && <Diagnostics reloadKey={reloadKey} />}
      </main>
    </div>
  );
}
