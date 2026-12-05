import { useEffect, useState } from 'react';
import { api } from '../api';
import type { PageProps } from '../pageProps';
import type { SettingsView } from '../types';

export default function Settings(_props: PageProps) {
  const [settings, setSettings] = useState<SettingsView | null>(null);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');

  useEffect(() => {
    api.settings().then((r) => setSettings(r.settings)).catch((err: Error) => setError(err.message));
  }, []);

  const save = () => {
    if (!settings) return;
    setError('');
    setMessage('');
    api.saveSettings(settings)
      .then((r) => setMessage(r.note || '设置已保存'))
      .catch((err: Error) => setError(err.message));
  };

  return (
    <>
      {error && <p className="error">{error}</p>}
      {message && <p className="success">{message}</p>}
      <div className="card">
        <h2>应用设置</h2>
        {!settings && <p className="muted">正在加载…</p>}
        {settings && (
          <>
            <div className="grid cols-2">
              <div className="field">
                <label>路由模式</label>
                <select value={settings.route_mode} onChange={(e) => setSettings({ ...settings, route_mode: e.target.value })}>
                  <option value="split">分流路由（推荐）</option>
                  <option value="disabled">不配置路由</option>
                </select>
              </div>
              <div className="field">
                <label>日志级别</label>
                <select value={settings.log_level} onChange={(e) => setSettings({ ...settings, log_level: e.target.value })}>
                  <option value="info">info</option>
                  <option value="debug">debug</option>
                  <option value="warn">warn</option>
                  <option value="error">error</option>
                </select>
              </div>
            </div>
            <div className="spacer" />
            <label style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
              <input type="checkbox" style={{ width: 'auto' }} checked={settings.auto_connect}
                onChange={(e) => setSettings({ ...settings, auto_connect: e.target.checked })} />
              开机自动连接
            </label>
            <p className="card-note">服务启动时，自动连接上次使用的配置。</p>
            <div className="spacer" />
            <label style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
              <input type="checkbox" style={{ width: 'auto' }} checked={settings.auto_reconnect}
                onChange={(e) => setSettings({ ...settings, auto_reconnect: e.target.checked })} />
              掉线自动重连
            </label>
            <p className="card-note">运行中每 30 秒检测一次，隧道意外断开时自动重连，无需手动操作。</p>
            <div className="spacer" />
            <div className="actions"><button className="primary" onClick={save}>保存设置</button></div>
          </>
        )}
      </div>
    </>
  );
}
