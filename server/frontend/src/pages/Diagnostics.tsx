import { useEffect, useState } from 'react';
import { api } from '../api';
import type { PageProps } from '../pageProps';
import type { CheckItem } from '../types';

export default function Diagnostics({ reloadKey }: PageProps) {
  const [checks, setChecks] = useState<CheckItem[]>([]);
  const [error, setError] = useState('');

  useEffect(() => {
    api.diagnostics()
      .then((r) => setChecks(r.checks))
      .catch((e) => setError(String(e.message || e)));
  }, [reloadKey]);

  return (
    <div>
      <div className="notice">
        诊断只读取系统状态，不修改网络配置。若某项异常，可按下方提示排查。
      </div>
      {error && <div className="error">{error}</div>}

      <div className="card section">
        <h2>环境检测</h2>
        <table>
          <thead>
            <tr><th>检查项</th><th>结果</th></tr>
          </thead>
          <tbody>
            {checks.map((c) => (
              <tr key={c.name}>
                <td>{c.name}</td>
                <td>
                  <span className={`badge ${c.ok ? 'ok' : 'warn'}`}>
                    <span className={`state-dot ${c.ok ? 'ok' : 'warn'}`} />
                    {c.ok ? '正常' : '异常'}
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <div className="card section">
        <h2>连不上怎么办？</h2>
        <ol className="muted">
          <li>确认服务端已点“启动”，总览显示“运行中”。</li>
          <li>确认 NAS 的 UDP 端口已在路由器映射，且防火墙放行该端口。</li>
          <li>确认“服务端设置”里的 Endpoint 填的是公网 IP 或域名，不是内网地址。</li>
          <li>确认客户端配置是从本应用下载 / 扫码获取的，且客户端公钥与列表一致。</li>
          <li>若开启 NAT，确认服务端“IP 转发”和“NAT 规则”均为正常。</li>
        </ol>
      </div>
    </div>
  );
}
