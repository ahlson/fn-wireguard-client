import { useEffect, useState } from 'react';
import { initApi } from './api';
import type { SystemInfo } from './types';
import type { PageProps } from './pageProps';
import Dashboard from './pages/Dashboard';
import Profiles from './pages/Profiles';
import Peers from './pages/Peers';
import Routes from './pages/Routes';
import Logs from './pages/Logs';
import Diagnostics from './pages/Diagnostics';
import Settings from './pages/Settings';

const pages: Array<{ key: string; label: string; component: (props: PageProps) => JSX.Element }> = [
  { key: 'dashboard', label: '仪表盘', component: Dashboard },
  { key: 'profiles', label: '配置管理', component: Profiles },
  { key: 'peers', label: 'Peer 管理', component: Peers },
  { key: 'routes', label: '网络路由', component: Routes },
  { key: 'logs', label: '日志中心', component: Logs },
  { key: 'diagnostics', label: '系统诊断', component: Diagnostics },
  { key: 'settings', label: '应用设置', component: Settings },
];

export default function App() {
  const [system, setSystem] = useState<SystemInfo | null>(null);
  const [error, setError] = useState('');
  const [page, setPage] = useState('dashboard');

  useEffect(() => {
    initApi().then(setSystem).catch((err: Error) => setError(err.message));
  }, []);

  if (error) {
    return (
      <div className="app">
        <main className="main">
          <h1>无法连接后端服务</h1>
          <p className="error">{error}</p>
          <p className="muted">请确认应用已启动，并通过飞牛 fnOS 统一网关访问。</p>
        </main>
      </div>
    );
  }

  if (!system) {
    return (
      <div className="app">
        <main className="main"><p className="muted">正在加载控制面板…</p></main>
      </div>
    );
  }

  const Current = pages.find((item) => item.key === page)?.component ?? Dashboard;
  return (
    <div className="app">
      <aside className="sidebar">
        <div className="brand">
          <div className="brand-mark">WG</div>
          <div>
            <div className="brand-name">FN-WireGuard</div>
            <div className="brand-sub">安全上网控制面板</div>
          </div>
        </div>
        <nav className="nav">
          {pages.map((item) => (
            <button
              key={item.key}
              className={`nav-item ${page === item.key ? 'active' : ''}`}
              onClick={() => setPage(item.key)}
            >
              {item.label}
            </button>
          ))}
        </nav>
      </aside>
      <main className="main">
        <div className="topbar">
          <div>
            <h1>FN-WireGuard Client</h1>
            <p className="subtitle">在飞牛 NAS 上轻松管理 WireGuard 加密隧道</p>
          </div>
          <div className="row">
            <span className="badge">版本 {system.version}</span>
            <span className={`badge ${system.network_control.available ? 'ok' : 'warn'}`}>
              {system.network_control.available ? '服务正常' : '服务未就绪'}
            </span>
          </div>
        </div>
        <Current system={system} />
      </main>
    </div>
  );
}
