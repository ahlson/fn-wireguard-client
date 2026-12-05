import { useEffect, useState } from 'react';
import { api } from '../api';
import type { PageProps } from '../pageProps';
import type { RouteItem } from '../types';

export default function Routes(_props: PageProps) {
  const [items, setItems] = useState<RouteItem[]>([]);
  const [reason, setReason] = useState('');

  useEffect(() => {
    api.routes().then((r) => { setItems(r.items); setReason(r.reason || ''); }).catch(() => setReason('读取路由失败'));
  }, []);

  return (
    <>
      <div className="notice">分流模式：连接时仅为配置中 AllowedIPs 指定的网段建立路由，断开时自动清理；不改动系统默认网关。</div>
      <div className="card">
        <h2>网络路由</h2>
        <div className="table-scroll">
        <table>
          <thead><tr><th>网段</th><th>来源 Peer</th><th>模式</th><th>是否已应用</th></tr></thead>
          <tbody>
            {items.map((route, index) => (
              <tr key={`${route.profile_id}-${route.peer}-${route.cidr}-${index}`}>
                <td className="mono">{route.cidr}</td>
                <td>Peer {route.peer}</td>
                <td>{route.mode === 'split' ? '分流' : route.mode}</td>
                <td className="muted">{route.applied ? '是' : '否（未连接）'}</td>
              </tr>
            ))}
            {items.length === 0 && <tr><td colSpan={4} className="muted">暂无路由，请先导入配置。</td></tr>}
          </tbody>
        </table>
        </div>
        {reason && <p className="card-note">{reason}</p>}
      </div>
    </>
  );
}
