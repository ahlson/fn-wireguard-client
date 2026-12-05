import { useEffect, useState } from 'react';
import { api } from '../api';
import type { PageProps } from '../pageProps';
import type { PeerRuntime } from '../types';

export default function Peers(_props: PageProps) {
  const [items, setItems] = useState<PeerRuntime[]>([]);
  const [error, setError] = useState('');

  useEffect(() => {
    api.peers().then((r) => setItems(r.items)).catch((err: Error) => setError(err.message));
  }, []);

  return (
    <>
      <div className="notice">
        这里展示每个服务端的连接信息与实时流量。连接成功后会显示最新握手时间、收发字节数；尚未连接时这些字段为空。
      </div>
      {error && <p className="error">{error}</p>}
      <div className="card">
        <h2>Peer 管理</h2>
        <div className="table-scroll">
        <table>
          <thead>
            <tr><th>#</th><th>公钥指纹</th><th>Endpoint</th><th>AllowedIPs</th><th>Keepalive</th><th>最新握手</th><th>接收</th><th>发送</th></tr>
          </thead>
          <tbody>
            {items.map((peer) => (
              <tr key={`${peer.profile_id}-${peer.index}`}>
                <td>{peer.index}</td>
                <td className="mono" title={peer.fingerprint}>{peer.fingerprint || '—'}</td>
                <td className="mono">{peer.endpoint || '—'}</td>
                <td className="mono">{peer.allowed_ips.join(', ')}</td>
                <td>{peer.persistent_keepalive || 0}</td>
                <td className="muted">{peer.last_handshake || '—'}</td>
                <td className="mono">{peer.receive_bytes ? `${peer.receive_bytes} B` : '—'}</td>
                <td className="mono">{peer.transmit_bytes ? `${peer.transmit_bytes} B` : '—'}</td>
              </tr>
            ))}
            {items.length === 0 && <tr><td colSpan={8} className="muted">暂无 Peer，请先在配置管理中导入配置。</td></tr>}
          </tbody>
        </table>
        </div>
      </div>
    </>
  );
}
