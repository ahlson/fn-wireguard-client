import { useCallback, useEffect, useState } from 'react';
import { api } from '../api';
import type { PageProps } from '../pageProps';

export default function Logs(_props: PageProps) {
  const [lines, setLines] = useState<string[]>([]);
  const [error, setError] = useState('');

  const load = useCallback(() => {
    api.logs().then((r) => setLines(r.lines)).catch((err: Error) => setError(err.message));
  }, []);

  useEffect(load, [load]);

  return (
    <>
      <div className="notice">日志默认脱敏，不会记录私钥、完整配置或认证令牌。最多展示最近 200 行。</div>
      {error && <p className="error">{error}</p>}
      <div className="card">
        <div className="row" style={{ justifyContent: 'space-between' }}>
          <h2 style={{ margin: 0 }}>日志中心</h2>
          <button onClick={load}>刷新</button>
        </div>
        <div className="spacer" />
        <pre className="logs">{lines.length ? lines.join('\n') : '暂无日志'}</pre>
      </div>
    </>
  );
}
