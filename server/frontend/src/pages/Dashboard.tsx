import { useState } from 'react';
import { api } from '../api';
import type { SystemInfo, StatusView } from '../types';

interface Props {
  system: SystemInfo | null;
  status: StatusView | null;
  onReload: () => void;
}

function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  if (n < 1024 * 1024 * 1024) return `${(n / 1024 / 1024).toFixed(1)} MB`;
  return `${(n / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

export default function Dashboard({ system, status, onReload }: Props) {
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState('');
  const running = status?.exists && status?.up;

  const act = async (action: 'start' | 'stop') => {
    setBusy(true);
    setMsg('');
    try {
      const res = action === 'start' ? await api.startServer() : await api.stopServer();
      setMsg(res.message || (action === 'start' ? '已启动' : '已停止'));
      setTimeout(onReload, 800);
    } catch (e) {
      setMsg(`操作失败：${(e as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div>
      <div className="notice">
        {running
          ? `服务端已运行：接口 ${status?.interface}，端口 ${status?.listen_port}，使用分流地址池 ${status?.address}。客户端可连接后访问 NAS 及内网。`
          : '点击“启动服务端”开始。启动前请先在“服务端设置”中确认公网地址（Endpoint），否则客户端无法下载可用配置。'}
      </div>

      {msg && <div className={msg.startsWith('操作失败') ? 'error' : 'success'}>{msg}</div>}

      <div className="grid cols-4 section">
        <div className="card">
          <div className="card-title">运行状态</div>
          <div className="state-head">
            <span className={`state-dot ${running ? 'ok' : 'warn'}`} />
            <div className="card-value">{running ? '运行中' : '已停止'}</div>
          </div>
          <div className="card-note">接口 {status?.interface || 'wg-srv'}</div>
        </div>
        <div className="card">
          <div className="card-title">监听端口</div>
          <div className="card-value mono">{status?.listen_port || '—'}</div>
          <div className="card-note">UDP</div>
        </div>
        <div className="card">
          <div className="card-title">在线客户端</div>
          <div className="card-value">
            {status?.peers.filter((p) => p.has_handshake).length || 0}
            <span className="muted" style={{ fontSize: 14 }}> / {status?.peers.length || 0}</span>
          </div>
          <div className="card-note">已握手 / 总客户端</div>
        </div>
        <div className="card">
          <div className="card-title">总流量</div>
          <div className="card-value" style={{ fontSize: 16 }}>
            ↑{formatBytes(status?.total_transmit_bytes || 0)} ↓{formatBytes(status?.total_receive_bytes || 0)}
          </div>
          <div className="card-note">发送 / 接收</div>
        </div>
      </div>

      <div className="section">
        <div className="actions">
          <button className="primary" disabled={busy || !!running} onClick={() => act('start')}>
            启动服务端
          </button>
          <button className="danger" disabled={busy || !running} onClick={() => act('stop')}>
            停止服务端
          </button>
          <button onClick={onReload}>刷新状态</button>
        </div>
      </div>

      <div className="card section">
        <h2>服务端信息</h2>
        <table>
          <tbody>
            <tr><td>服务端公钥</td><td className="mono">{system?.server_public_key || status?.public_key || '—'}</td></tr>
            <tr><td>隧道地址</td><td className="mono">{status?.address || '—'}</td></tr>
            <tr><td>内核模块</td><td>{status?.kernel_module ? '已加载' : '未检测到'}</td></tr>
            <tr><td>IP 转发</td><td>{status?.ip_forward_on ? '已开启' : '未开启'}</td></tr>
            <tr><td>NAT 转发</td><td>{status?.nat_rule_active ? '生效中' : (status?.nat_enabled ? '待启动' : '未启用')}</td></tr>
          </tbody>
        </table>
      </div>

      <p className="card-note">
        版本 {system?.version || '—'} · 数据保存在 NAS 本地 · 卸载应用不会删除客户端配置
      </p>
    </div>
  );
}
