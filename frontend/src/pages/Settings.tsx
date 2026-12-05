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
      .then(() => setMessage('设置已保存；自动连接仅为偏好，网络控制不可用时不会触发连接。'))
      .catch((err: Error) => setError(err.message));
  };

  return (
    <>
      <div className="notice">应用设置只影响本应用。所有字段都保存在独立数据目录，不读取 Docker 客户端配置。</div>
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
              开机自动连接（偏好开关；当前不具备执行能力）
            </label>
            <div className="spacer" />
            <div className="actions"><button className="primary" onClick={save}>保存设置</button></div>
          </>
        )}
      </div>
    </>
  );
}
