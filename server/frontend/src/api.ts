import type {
  SystemInfo, ServerView, ClientView, StatusView, CheckItem,
} from './types';

export const API_BASE = '/app/fn-wireguard-server/api/v1/';

let csrfToken = '';

export async function get<T>(path: string): Promise<T> {
  const resp = await fetch(API_BASE + path, { credentials: 'same-origin' });
  if (!resp.ok) {
    const body = await resp.json().catch(() => ({}));
    throw new Error(body.message || `请求失败 (${resp.status})`);
  }
  return resp.json();
}

async function mutate<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { 'Content-Type': 'application/json' };
  if (csrfToken) headers['X-CSRF-Token'] = csrfToken;
  const resp = await fetch(API_BASE + path, {
    method,
    credentials: 'same-origin',
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!resp.ok) {
    const data = await resp.json().catch(() => ({}));
    throw new Error(data.message || `请求失败 (${resp.status})`);
  }
  return resp.json();
}

export async function loadSystem(): Promise<SystemInfo> {
  const info = await get<SystemInfo>('system');
  csrfToken = info.csrf_token;
  return info;
}

export const api = {
  status: () => get<StatusView>('status'),
  server: () => get<ServerView>('server'),
  updateServer: (data: Partial<ServerView>) => mutate<{ ok: boolean }>('PUT', 'server', data),
  startServer: () => mutate<{ ok: boolean; message?: string }>('POST', 'server/start', {}),
  stopServer: () => mutate<{ ok: boolean; message?: string }>('POST', 'server/stop', {}),
  clients: () => get<ClientView[]>('clients'),
  createClient: (name: string) => mutate<ClientView>('POST', 'clients', { name }),
  updateClient: (id: string, data: { name?: string; enabled?: boolean }) =>
    mutate<{ ok: boolean }>('PUT', `clients/${id}`, data),
  deleteClient: (id: string) => mutate<{ ok: boolean }>('DELETE', `clients/${id}`),
  diagnostics: () => get<{ checks: CheckItem[] }>('diagnostics'),
  configUrl: (id: string) => API_BASE + `clients/${id}/config`,
};
