import { useCallback, useEffect, useState } from 'react';
import { api } from '../api';
import type { PageProps } from '../pageProps';
import type { ProfileView, SettingsView } from '../types';

export default function Profiles(_props: PageProps) {
  const [items, setItems] = useState<ProfileView[]>([]);
  const [settings, setSettings] = useState<SettingsView | null>(null);
  const [name, setName] = useState('');
  const [content, setContent] = useState('');
  const [editing, setEditing] = useState<string | null>(null);
  const [draftName, setDraftName] = useState('');
  const [draftMtu, setDraftMtu] = useState(1420);
  const [draftKeepalive, setDraftKeepalive] = useState(0);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');

  const load = useCallback(() => {
    Promise.all([api.profiles(), api.settings()])
      .then(([p, s]) => {
        setItems(p.items);
        setSettings(s.settings);
      })
      .catch((err: Error) => setError(err.message));
  }, []);

  useEffect(load, [load]);

  const importProfile = () => {
    setError('');
    setMessage('');
    api.importProfile(name, content)
      .then(() => {
        setName('');
        setContent('');
        setMessage('配置已导入并加密权限保存（0600），私钥不会回显。');
        load();
      })
      .catch((err: Error) => setError(err.message));
  };

  const saveEdit = (id: string) => {
    setError('');
    api.updateProfile(id, {
      name: draftName,
      mtu: draftMtu,
      persistent_keepalive: draftKeepalive,
    })
      .then(() => { setEditing(null); setMessage('配置已更新。'); load(); })
      .catch((err: Error) => setError(err.message));
  };

  const remove = (id: string) => {
    if (!window.confirm('确认删除该配置？此操作不可恢复。')) return;
    api.deleteProfile(id).then(() => { setMessage('配置已删除。'); load(); }).catch((err: Error) => setError(err.message));
  };

  const setActive = (id: string) => {
    if (!settings) return;
    api.saveSettings({ ...settings, active_profile_id: id })
      .then(() => { setMessage('已设为当前配置（不会自动连接）。'); load(); })
      .catch((err: Error) => setError(err.message));
  };

  return (
    <>
      {error && <p className="error">{error}</p>}
      {message && <p className="success">{message}</p>}

      <div className="section card">
        <h2>导入 WireGuard 配置</h2>
        <p className="muted">支持标准 wg-quick .conf 文本。PreUp / PostUp / PreDown / PostDown 命令钩子会被直接拒绝，且不会交给 Shell 执行。</p>
        <div className="row">
          <div className="field"><label>配置名称</label><input value={name} onChange={(e) => setName(e.target.value)} placeholder="例如：办公室 VPN" /></div>
        </div>
        <div className="spacer" />
        <textarea value={content} onChange={(e) => setContent(e.target.value)} placeholder={'[Interface]\nPrivateKey = ...\nAddress = 10.0.0.2/32\n\n[Peer]\nPublicKey = ...\nEndpoint = vpn.example.com:51820\nAllowedIPs = 10.0.0.0/24'} />
        <div className="spacer" />
        <button className="primary" onClick={importProfile} disabled={!content.trim()}>导入配置</button>
      </div>

      <div className="section">
        <h2>配置列表（{items.length}）</h2>
        <div className="grid cols-2">
          {items.map((p) => (
            <div className="card" key={p.id}>
              {editing === p.id ? (
                <>
                  <div className="field"><label>名称</label><input value={draftName} onChange={(e) => setDraftName(e.target.value)} /></div>
                  <div className="spacer" />
                  <div className="row">
                    <div className="field"><label>MTU</label><input type="number" value={draftMtu} onChange={(e) => setDraftMtu(Number(e.target.value))} /></div>
                    <div className="field"><label>PersistentKeepalive</label><input type="number" value={draftKeepalive} onChange={(e) => setDraftKeepalive(Number(e.target.value))} /></div>
                  </div>
                  <div className="spacer" />
                  <div className="actions">
                    <button className="primary" onClick={() => saveEdit(p.id)}>保存</button>
                    <button onClick={() => setEditing(null)}>取消</button>
                  </div>
                </>
              ) : (
                <>
                  <div className="profile-card">
                    <div>
                      <div className="card-value">{p.name}</div>
                      <div className="card-note mono">{p.addresses.join(', ')}</div>
                      <div className="card-note">Peer {p.peers.length} · MTU {p.mtu} · 指纹 {p.private_key_fingerprint || '—'}</div>
                    </div>
                    {settings?.active_profile_id === p.id && <span className="badge ok">当前配置</span>}
                  </div>
                  <div className="spacer" />
                  <div className="actions">
                    <button onClick={() => setActive(p.id)}>设为当前</button>
                    <button onClick={() => { setEditing(p.id); setDraftName(p.name); setDraftMtu(p.mtu); setDraftKeepalive(p.persistent_keepalive); }}>编辑</button>
                    <button className="danger" onClick={() => remove(p.id)}>删除</button>
                  </div>
                </>
              )}
            </div>
          ))}
          {items.length === 0 && <p className="muted">尚无配置，请先导入。</p>}
        </div>
      </div>
    </>
  );
}
