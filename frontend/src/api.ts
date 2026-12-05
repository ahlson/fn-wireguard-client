import type {
  DiagnosticItem,
  NetworkControlInfo,
  PeerRuntime,
  ProfileView,
  RouteItem,
  SettingsView,
  StatusInfo,
  SystemInfo,
} from './types';

let csrfToken = '';

// 统一网关下页面地址为 /app/com.ahlson.wireguard.client（无尾斜杠），
// 相对路径 api/v1/... 会被解析成 /app/api/v1/... 导致 404。
// 所有请求使用与 gatewayPrefix 一致的绝对路径前缀。
const API_BASE = '/app/com.ahlson.wireguard.client/api/v1/';

async function parse<T>(response: Response): Promise<T> {
  const text = await response.text();
  let data: any = {};
  try {
    data = text ? JSON.parse(text) : {};
  } catch {
    throw new Error(`服务返回了非 JSON 内容（${response.status}）`);
  }
  if (!response.ok) {
    throw new Error(data.message || data.code || `请求失败（${response.status}）`);
  }
  return data as T;
}

async function get<T>(path: string): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    method: 'GET',
    credentials: 'same-origin',
    headers: { Accept: 'application/json' },
  });
  return parse<T>(response);
}

async function mutate<T>(method: string, path: string, body?: unknown): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    method,
    credentials: 'same-origin',
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/json',
      'X-CSRF-Token': csrfToken,
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  return parse<T>(response);
}

export async function initApi(): Promise<SystemInfo> {
  const info = await get<SystemInfo>('system');
  csrfToken = info.csrf_token || '';
  return info;
}

export const api = {
  system: () => get<SystemInfo>('system'),
  status: () => get<StatusInfo>('status'),
  profiles: () => get<{ items: ProfileView[] }>('profiles'),
  profile: (id: string) => get<ProfileView>(`profiles/${encodeURIComponent(id)}`),
  importProfile: (name: string, content: string) =>
    mutate<ProfileView>('POST', 'profiles/import', { name, content }),
  updateProfile: (id: string, profile: Partial<ProfileView>) =>
    mutate<ProfileView>('PUT', `profiles/${encodeURIComponent(id)}`, profile),
  deleteProfile: (id: string) =>
    mutate<{ deleted: boolean }>('DELETE', `profiles/${encodeURIComponent(id)}`),
  connect: (profileId?: string) => mutate<{ ok: boolean; message: string }>('POST', 'connect', profileId ? { profile_id: profileId } : {}),
  disconnect: () => mutate<{ code: string; message: string }>('POST', 'disconnect', {}),
  reconnect: () => mutate<{ code: string; message: string }>('POST', 'reconnect', {}),
  peers: () => get<{ items: PeerRuntime[]; runtime_available: boolean }>('peers'),
  metrics: () => get<Record<string, unknown>>('metrics'),
  routes: () => get<{ items: RouteItem[]; applied: boolean; reason?: string }>('routes'),
  logs: () => get<{ lines: string[]; redacted: boolean }>('logs'),
  settings: () => get<{ settings: SettingsView; network_control: NetworkControlInfo }>('settings'),
  saveSettings: (settings: SettingsView) => mutate<{ settings: SettingsView; note?: string }>('PUT', 'settings', settings),
  diagnostics: () => mutate<{ items: DiagnosticItem[] }>('POST', 'diagnostics', {}),
};
