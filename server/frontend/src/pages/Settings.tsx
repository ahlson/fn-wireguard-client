import { useEffect, useState } from 'react';
import { api } from '../api';
import type { SystemInfo, StatusView, ServerView } from '../types';

interface Props {
  system: SystemInfo | null;
  status: StatusView | null;
  onChanged: () => void;
}

export default function Settings({ system, status, onChanged }: Props) {
  const [form, setForm] = useState<ServerView | null>(null);
  const [msg, setMsg] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api.server().then(setForm).catch((e) => setMsg(String(e.message || e)));
  }, []);

  if (!form) {
    return <div className="card">{msg || '加载中…'}</div>;
  }

  const set = <K extends keyof ServerView>(key: K, value: ServerView[K]) => {
    setForm({ ...form, [key]: value });
  };

  const save = async () => {
    setBusy(true);
    setMsg('');
    try {
      await api.updateServer({
        listen_port: form.listen_port,
        address: form.address,
        mtu: form.mtu,
        dns: form.dns,
        endpoint: form.endpoint.trim(),
        nat_enabled: form.nat_enabled,
        nat_interface: form.nat_interface.trim(),
        auto_start: form.auto_start,
      });
      setMsg('设置已保存。若服务端正在运行，需点击“停止”再“启动”使端口 / NAT 变更生效。');
      onChanged();
    } catch (e) {
      setMsg(`保存失败：${(e as Error).message}`);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div>
      <div className="notice">
        <strong>Endpoint（公网地址）</strong> 是客户端用来连接本服务端的地址，填写 NAS 的公网 IP 或域名，格式为 <code>地址:端口</code>。
        若 NAS 在内网，需先在路由器上把 UDP 端口映射到 NAS，并填写映射后的公网地址。
      </div>

      {msg && (
        <div className={msg.startsWith('保存失败') ? 'error' : 'success'}>{msg}</div>
      )}

      <div className="card section">
        <h2>网络设置</h2>
        <div className="grid cols-2">
          <div className="field">
            <label>Endpoint（公网地址:端口）</label>
            <input
              value={form.endpoint}
              onChange={(e) => set('endpoint', e.target.value)}
              placeholder="例如 1.2.3.4:51820"
            />
            <span className="card-note">留空时无法下载客户端配置</span>
          </div>
          <div className="field">
            <label>监听端口（UDP）</label>
            <input
              type="number"
              value={form.listen_port}
              onChange={(e) => set('listen_port', Number(e.target.value))}
              min={1}
              max={65535}
            />
          </div>
          <div className="field">
            <label>隧道地址池</label>
            <input
              value={form.address}
              onChange={(e) => set('address', e.target.value)}
              placeholder="10.100.0.1/24"
            />
            <span className="card-note">客户端会自动分配该网段内的地址</span>
          </div>
          <div className="field">
            <label>MTU</label>
            <input
              type="number"
              value={form.mtu}
              onChange={(e) => set('mtu', Number(e.target.value))}
              min={576}
              max={9000}
            />
          </div>
          <div className="field" style={{ gridColumn: '1 / -1' }}>
            <label>DNS 服务器（逗号分隔）</label>
            <input
              value={form.dns.join(', ')}
              onChange={(e) => set('dns', e.target.value.split(',').map((s) => s.trim()).filter(Boolean))}
              placeholder="8.8.8.8, 1.1.1.1"
            />
          </div>
        </div>
      </div>

      <div className="card section">
        <h2>转发设置</h2>
        <label style={{ display: 'flex', alignItems: 'center', gap: 10, marginBottom: 12 }}>
          <input
            type="checkbox"
            checked={form.nat_enabled}
            onChange={(e) => set('nat_enabled', e.target.checked)}
            style={{ width: 'auto' }}
          />
          <span>开启 NAT 转发（客户端通过 NAS 访问外网）</span>
        </label>
        {form.nat_enabled && (
          <div className="field">
            <label>NAT 出口网卡（留空自动选择）</label>
            <input
              value={form.nat_interface}
              onChange={(e) => set('nat_interface', e.target.value)}
              placeholder="留空由系统路由决定"
            />
            <span className="card-note">一般留空即可；多网卡环境可指定，如 eth0</span>
          </div>
        )}
        <div className="spacer" />
        <label style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
          <input
            type="checkbox"
            checked={form.auto_start}
            onChange={(e) => set('auto_start', e.target.checked)}
            style={{ width: 'auto' }}
          />
          <span>服务启动时自动运行服务端</span>
        </label>
      </div>

      <div className="card section">
        <h2>服务端公钥</h2>
        <p className="mono" style={{ wordBreak: 'break-all' }}>{system?.server_public_key || form.public_key || '—'}</p>
        <p className="card-note">客户端配置中会自动写入此公钥，无需手动复制</p>
      </div>

      <div className="actions">
        <button className="primary" disabled={busy} onClick={save}>保存设置</button>
      </div>

      {status?.exists && (
        <p className="card-note" style={{ marginTop: 12 }}>
          提示：修改监听端口或 NAT 设置后，需要停止并重新启动服务端才会生效。
        </p>
      )}
    </div>
  );
}
