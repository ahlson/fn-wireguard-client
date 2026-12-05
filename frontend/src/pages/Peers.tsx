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
        Peer 列表来自本地配置，握手时间与流量需要运行时状态；当前网络控制未启用，运行时字段显示为空。
      </div>
      {error && <p className="error">{error}</p>}
      <div className="card">
        <h2>Peer 管理</h2>
        <table>
          <thead>
            <tr><th>#</th><th>公钥指纹</th><th>Endpoint</th><th>AllowedIPs</th><th>Keepalive</th><th>预共享密钥</th><th>最新握手</th></tr>
          </thead>
          <tbody>
            {items.map((peer) => (
              <tr key={`${peer.profile_id}-${peer.index}`}>
                <td>{peer.index}</td>
                <td className="mono" title={peer.fingerprint}>{peer.fingerprint || '—'}</td>
                <td className="mono">{peer.endpoint || '—'}</td>
                <td className="mono">{peer.allowed_ips.join(', ')}</td>
                <td>{peer.persistent_keepalive || 0}</td>
                <td>{peer.preshared_key_set ? '已设置' : '未设置'}</td>
                <td className="muted">{peer.last_handshake || '—'}</td>
              </tr>
            ))}
            {items.length === 0 && <tr><td colSpan={7} className="muted">暂无 Peer，请先在配置管理中导入配置。</td></tr>}
          </tbody>
        </table>
      </div>
    </>
  );
}
