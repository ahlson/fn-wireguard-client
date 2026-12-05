import { useCallback, useEffect, useState } from 'react';
import { api } from '../api';
import type { PageProps } from '../pageProps';
import type { ProfileView, StatusInfo } from '../types';

export default function Dashboard({ system }: PageProps) {
  const [status, setStatus] = useState<StatusInfo | null>(null);
  const [profiles, setProfiles] = useState<ProfileView[]>([]);
  const [error, setError] = useState('');

  const load = useCallback(() => {
    setError('');
    Promise.all([api.status(), api.profiles()])
      .then(([s, p]) => {
        setStatus(s);
        setProfiles(p.items);
      })
      .catch((err: Error) => setError(err.message));
  }, []);

  useEffect(load, [load]);

  const active = profiles.find((p) => p.id === status?.active_profile?.id) ?? null;
  const act = (name: 'connect' | 'disconnect' | 'reconnect') => {
    setError('');
    api[name]().catch((err: Error) => setError(err.message));
  };

  const states = status ? Object.entries(status.states) : [];
  return (
    <>
      <div className="notice">
        网络控制未启用：当前 fnOS 官方 FPK 权限模型未提供受支持的宿主网络接口管理能力。
        连接、断开与路由写入接口会返回明确错误，不会执行任何提权操作。详见 <code>docs/permissions.md</code>。
      </div>
      {error && <p className="error">操作失败：{error}</p>}
      {!status && <p className="muted">正在读取状态…</p>}
      {status && (
        <>
          <div className="section grid cols-4">
            <div className="card">
              <div className="card-title">隧道状态</div>
              <div className="card-value">{status.network_control.available ? '运行中' : '未启用'}</div>
              <div className="card-note">不依赖接口存在与否判断</div>
            </div>
            <div className="card">
              <div className="card-title">接口名称</div>
              <div className="card-value mono">{status.interface}</div>
              <div className="card-note">独立命名，不接管其他客户端</div>
            </div>
            <div className="card">
              <div className="card-title">VPN 地址</div>
              <div className="card-value mono">{active?.addresses?.join(', ') || '—'}</div>
              <div className="card-note">来自当前配置</div>
            </div>
            <div className="card">
              <div className="card-title">Endpoint</div>
              <div className="card-value mono">{status.active_profile?.endpoint || '—'}</div>
              <div className="card-note">首个 Peer</div>
            </div>
          </div>

          <div className="section grid cols-4">
            {states.map(([key, value]) => (
              <div className="card" key={key}>
                <div className="state-head">
                  <span className={`state-dot ${value.ok ? 'ok' : 'warn'}`} />
                  <div className="card-title" style={{ margin: 0 }}>{value.label}</div>
                </div>
                <div className="card-value">{value.ok ? '正常' : '不可用'}</div>
                <div className="card-note">{value.reason || '—'}</div>
              </div>
            ))}
          </div>

          <div className="section grid cols-4">
            <div className="card">
              <div className="card-title">最新握手时间</div>
              <div className="card-value">—</div>
              <div className="card-note">无运行时数据</div>
            </div>
            <div className="card">
              <div className="card-title">接收流量</div>
              <div className="card-value">0 B</div>
              <div className="card-note">非真实统计</div>
            </div>
            <div className="card">
              <div className="card-title">发送流量</div>
              <div className="card-value">0 B</div>
              <div className="card-note">非真实统计</div>
            </div>
            <div className="card">
              <div className="card-title">当前配置 / 路由模式</div>
              <div className="card-value">{status.active_profile?.name || '未选择'}</div>
              <div className="card-note">{status.route_mode}（分流）</div>
            </div>
          </div>

          <div className="section card">
            <h2>连接控制</h2>
            <div className="actions">
              <button className="primary" onClick={() => act('connect')}>连接</button>
              <button onClick={() => act('disconnect')}>断开</button>
              <button onClick={() => act('reconnect')}>重连</button>
              <button onClick={load}>刷新状态</button>
            </div>
            <p className="card-note">网关前缀：{system.gateway_prefix} · 服务版本：{system.version}</p>
          </div>
        </>
      )}
    </>
  );
}
