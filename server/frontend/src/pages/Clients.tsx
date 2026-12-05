import { useEffect, useState } from 'react';
import QRCode from 'qrcode';
import { api, loadSystem } from '../api';
import type { ClientView, StatusView } from '../types';
import type { PageProps } from '../pageProps';

function shortKey(key: string): string {
  return key.length > 16 ? key.slice(0, 16) + '…' : key;
}

function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
}

export default function Clients({ reloadKey }: PageProps) {
  const [clients, setClients] = useState<ClientView[]>([]);
  const [status, setStatus] = useState<StatusView | null>(null);
  const [name, setName] = useState('');
  const [msg, setMsg] = useState('');
  const [qr, setQr] = useState<{ name: string; svg: string } | null>(null);
  const [qrError, setQrError] = useState('');

  const load = () => {
    api.clients().then(setClients).catch((e) => setMsg(String(e.message || e)));
    api.status().then(setStatus).catch(() => {});
  };

  useEffect(load, [reloadKey]);

  const runtimeByKey = new Map((status?.peers || []).map((p) => [p.public_key, p]));

  const create = async () => {
    if (!name.trim()) {
      setMsg('请输入客户端名称');
      return;
    }
    try {
      await api.createClient(name.trim());
      setName('');
      setMsg('客户端已创建');
      load();
    } catch (e) {
      setMsg(`创建失败：${(e as Error).message}`);
    }
  };

  const toggle = async (client: ClientView) => {
    try {
      await api.updateClient(client.id, { enabled: !client.enabled });
      setMsg(client.enabled ? '已禁用客户端' : '已启用客户端');
      load();
    } catch (e) {
      setMsg(`操作失败：${(e as Error).message}`);
    }
  };

  const remove = async (client: ClientView) => {
    if (!window.confirm(`确定删除客户端「${client.name}」？此操作不可撤销。`)) return;
    try {
      await api.deleteClient(client.id);
      setMsg('客户端已删除');
      load();
    } catch (e) {
      setMsg(`删除失败：${(e as Error).message}`);
    }
  };

  const showQR = async (client: ClientView) => {
    setQrError('');
    try {
      const resp = await fetch(api.configUrl(client.id), { credentials: 'same-origin' });
      if (!resp.ok) {
        const body = await resp.json().catch(() => ({}));
        throw new Error(body.message || '获取配置失败');
      }
      const text = await resp.text();
      const svg = await QRCode.toString(text, {
        type: 'svg',
        errorCorrectionLevel: 'M',
        width: 320,
        margin: 2,
        color: { dark: '#000000', light: '#ffffff' },
      });
      setQr({ name: client.name, svg });
    } catch (e) {
      setQrError((e as Error).message);
    }
  };

  return (
    <div>
      <div className="notice">
        客户端配置由服务端生成并保存在 NAS 本地，页面只显示公钥，私钥不会明文回显。
        下载配置或扫码后即可在手机 / 电脑上导入连接。
      </div>

      {msg && <div className="error">{msg}</div>}
      {qrError && <div className="error">{qrError}</div>}

      <div className="card section">
        <h2>添加客户端</h2>
        <div className="row">
          <div className="field">
            <label>客户端名称（如：我的手机、办公室电脑）</label>
            <input
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="输入名称"
              onKeyDown={(e) => { if (e.key === 'Enter') create(); }}
            />
          </div>
          <button className="primary" onClick={create}>添加</button>
        </div>
      </div>

      <div className="card section">
        <h2>客户端列表（{clients.length}）</h2>
        {clients.length === 0 ? (
          <p className="muted">还没有客户端，先在上方添加一个。</p>
        ) : (
          <table>
            <thead>
              <tr>
                <th>名称</th>
                <th>地址</th>
                <th>公钥</th>
                <th>状态</th>
                <th>流量</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              {clients.map((c) => {
                const rt = runtimeByKey.get(c.public_key);
                const online = rt?.has_handshake;
                return (
                  <tr key={c.id}>
                    <td>{c.name}</td>
                    <td className="mono">{c.address}</td>
                    <td className="mono" title={c.public_key}>{shortKey(c.public_key)}</td>
                    <td>
                      <span className={`badge ${online ? 'ok' : 'warn'}`}>
                        <span className={`state-dot ${online ? 'ok' : 'warn'}`} />
                        {!c.enabled ? '已禁用' : (online ? '在线' : '离线')}
                      </span>
                    </td>
                    <td className="mono">
                      {rt ? `↑${formatBytes(rt.transmit_bytes)} ↓${formatBytes(rt.receive_bytes)}` : '—'}
                    </td>
                    <td>
                      <div className="actions">
                        <button onClick={() => showQR(c)}>二维码</button>
                        <a className="button-link" href={api.configUrl(c.id)} download={`${c.name}.conf`}>
                          <button>下载配置</button>
                        </a>
                        <button onClick={() => toggle(c)}>{c.enabled ? '禁用' : '启用'}</button>
                        <button className="danger" onClick={() => remove(c)}>删除</button>
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </div>

      {qr && (
        <div className="card section">
          <div className="profile-card">
            <div>
              <h2>「{qr.name}」连接二维码</h2>
              <p className="muted">用手机 WireGuard App 扫码即可导入配置。</p>
            </div>
            <button onClick={() => setQr(null)}>关闭</button>
          </div>
          <div
            style={{ background: '#fff', padding: 16, borderRadius: 8, maxWidth: 360, margin: '12px auto' }}
            dangerouslySetInnerHTML={{ __html: qr.svg }}
          />
        </div>
      )}
    </div>
  );
}
