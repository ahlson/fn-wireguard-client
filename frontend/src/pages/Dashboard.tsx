import { useCallback, useEffect, useState } from 'react';
import { api } from '../api';
import type { PageProps } from '../pageProps';
import type { ProfileView, StatusInfo } from '../types';

function formatBytes(n: number): string {
  if (!n || n <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  let value = n;
  while (value >= 1024 && i < units.length - 1) {
    value /= 1024;
    i++;
  }
  return `${value.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
}

function formatHandshake(iso: string | null | undefined): string {
  if (!iso) return '尚未握手';
  const t = new Date(iso);
  if (Number.isNaN(t.getTime())) return iso;
  const diff = Math.max(0, Date.now() - t.getTime());
  const sec = Math.floor(diff / 1000);
  if (sec < 60) return `${sec} 秒前`;
  const min = Math.floor(sec / 60);
  if (min < 60) return `${min} 分钟前`;
  const hr = Math.floor(min / 60);
  if (hr < 24) return `${hr} 小时前`;
  return `${Math.floor(hr / 24)} 天前`;
}

export default function Dashboard({ system }: PageProps) {
  const [status, setStatus] = useState<StatusInfo | null>(null);
  const [profiles, setProfiles] = useState<ProfileView[]>([]);
  const [lastHandshake, setLastHandshake] = useState<string | null>(null);
  const [selected, setSelected] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => {
    setError('');
    Promise.all([api.status(), api.profiles(), api.metrics()])
      .then(([s, p, m]) => {
        setStatus(s);
        setProfiles(p.items);
        setLastHandshake((m.last_handshake as string | null) ?? null);
        if (!selected && s.active_profile?.id) setSelected(s.active_profile.id);
        if (!selected && p.items.length === 1) setSelected(p.items[0].id);
      })
      .catch((err: Error) => setError(err.message));
  }, [selected]);

  useEffect(load, []); // 仅首次加载

  const act = (name: 'connect' | 'disconnect' | 'reconnect') => {
    setError('');
    setBusy(true);
    const call = name === 'connect'
      ? api.connect(selected || undefined)
      : api[name]();
    call
      .then(() => { setTimeout(load, 600); })
      .catch((err: Error) => setError(err.message))
      .finally(() => setBusy(false));
  };

  const runtime = status?.runtime;
  const connected = !!(runtime?.exists && runtime?.up);
  const states = status ? Object.entries(status.states) : [];

  return (
    <>
      {error && <p className="error">操作失败：{error}</p>}
      {!status && <p className="muted">正在读取状态…</p>}
      {status && (
        <>
          <div className="notice">
            {connected
              ? `隧道已连接：独立接口 ${status.interface}，分流模式，仅管理本应用创建的路由，不影响现有 Docker 客户端。`
              : '选择配置后点击"连接"，将在宿主机创建独立接口 wg-fn 并应用分流路由。'}
          </div>

          <div className="section grid cols-4">
            <div className="card">
              <div className="card-title">隧道状态</div>
              <div className="card-value" style={{ color: connected ? 'var(--ok)' : 'var(--warn)' }}>
                {connected ? (status.states.peer_handshake.ok ? '已连接' : '已连接·待握手') : '未连接'}
              </div>
              <div className="card-note">接口 + 握手独立判断</div>
            </div>
            <div className="card">
              <div className="card-title">接口名称</div>
              <div className="card-value mono">{status.interface}</div>
              <div className="card-note">独立命名，不接管其他客户端</div>
            </div>
            <div className="card">
              <div className="card-title">VPN 地址</div>
              <div className="card-value mono">{runtime?.addresses?.join(', ') || '—'}</div>
              <div className="card-note">{runtime?.exists ? '来自运行接口' : '连接后显示'}</div>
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
                <div className="card-value">{value.ok ? '正常' : '未就绪'}</div>
                <div className="card-note">{value.reason || '—'}</div>
              </div>
            ))}
          </div>

          <div className="section grid cols-4">
            <div className="card">
              <div className="card-title">最新握手时间</div>
              <div className="card-value">{runtime?.any_handshake ? formatHandshake(lastHandshake) : '—'}</div>
              <div className="card-note">{runtime?.any_handshake ? '内核实时握手' : '尚未握手'}</div>
            </div>
            <div className="card">
              <div className="card-title">接收流量</div>
              <div className="card-value">{formatBytes(runtime?.total_receive_bytes || 0)}</div>
              <div className="card-note">内核实时统计</div>
            </div>
            <div className="card">
              <div className="card-title">发送流量</div>
              <div className="card-value">{formatBytes(runtime?.total_transmit_bytes || 0)}</div>
              <div className="card-note">内核实时统计</div>
            </div>
            <div className="card">
              <div className="card-title">当前配置 / 路由模式</div>
              <div className="card-value">{status.active_profile?.name || '未选择'}</div>
              <div className="card-note">{status.route_mode} · MTU {runtime?.mtu || '—'}</div>
            </div>
          </div>

          <div className="section card">
            <h2>连接控制</h2>
            <div className="row" style={{ marginBottom: 12 }}>
              <label className="muted" htmlFor="profile-select">选择配置：</label>
              <select id="profile-select" value={selected} onChange={(e) => setSelected(e.target.value)}>
                <option value="">— 请选择 —</option>
                {profiles.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
              </select>
            </div>
            <div className="actions">
              <button className="primary" disabled={busy || !selected} onClick={() => act('connect')}>连接</button>
              <button disabled={busy} onClick={() => act('disconnect')}>断开</button>
              <button disabled={busy} onClick={() => act('reconnect')}>重连</button>
              <button onClick={load}>刷新状态</button>
            </div>
            <p className="card-note">网关前缀：{system.gateway_prefix} · 服务版本：{system.version} · 内核模块：{runtime?.kernel_module ? '已加载' : '未知'}</p>
          </div>
        </>
      )}
    </>
  );
}
