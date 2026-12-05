import { useState } from 'react';
import { api } from '../api';
import type { PageProps } from '../pageProps';
import type { DiagnosticItem } from '../types';

export default function Diagnostics(_props: PageProps) {
  const [items, setItems] = useState<DiagnosticItem[] | null>(null);
  const [error, setError] = useState('');

  const run = () => {
    setError('');
    api.diagnostics().then((r) => setItems(r.items)).catch((err: Error) => setError(err.message));
  };

  return (
    <>
      <div className="notice">一键检查运行环境，帮你确认网络连接是否正常。</div>
      {error && <p className="error">{error}</p>}
      <div className="card">
        <div className="row" style={{ justifyContent: 'space-between' }}>
          <h2 style={{ margin: 0 }}>系统诊断</h2>
          <button className="primary" onClick={run}>重新检测</button>
        </div>
        <div className="spacer" />
        {!items && <p className="muted">点击“重新检测”开始环境诊断。</p>}
        {items && (
          <div className="table-scroll">
          <table>
            <thead><tr><th>检查项</th><th>状态</th><th>说明</th></tr></thead>
            <tbody>
              {items.map((item) => (
                <tr key={item.name}>
                  <td>{item.name}</td>
                  <td><span className={`badge ${item.status === 'ok' ? 'ok' : 'warn'}`}>{item.status}</span></td>
                  <td className="mono">{item.detail}</td>
                </tr>
              ))}
            </tbody>
          </table>
          </div>
        )}
      </div>
    </>
  );
}
