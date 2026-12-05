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
      <div className="notice">第一版仅实现分流路由。下表为配置中声明的期望路由，未写入系统路由表；不会修改默认网关，也不会触碰 Docker 网络。</div>
      <div className="card">
        <h2>网络路由</h2>
        <table>
          <thead><tr><th>网段</th><th>来源 Peer</th><th>模式</th><th>是否已应用</th></tr></thead>
          <tbody>
            {items.map((route, index) => (
              <tr key={`${route.profile_id}-${route.peer}-${route.cidr}-${index}`}>
                <td className="mono">{route.cidr}</td>
                <td>Peer {route.peer}</td>
                <td>{route.mode === 'split' ? '分流' : route.mode}</td>
                <td className="muted">{route.applied ? '是' : '否（等待官方权限支持）'}</td>
              </tr>
            ))}
            {items.length === 0 && <tr><td colSpan={4} className="muted">暂无路由，请先导入配置。</td></tr>}
          </tbody>
        </table>
        {reason && <p className="card-note">{reason}</p>}
      </div>
    </>
  );
}
