export interface NetworkControlInfo {
  available: boolean;
  code?: string;
  reason?: string;
  mode?: string;
  interface?: string;
  reference?: string;
}

export interface SystemInfo {
  appname: string;
  version: string;
  platform: string;
  interface: string;
  gateway_prefix: string;
  csrf_token: string;
  network_control: NetworkControlInfo;
}

export interface StateInfo {
  label: string;
  ok: boolean;
  reason?: string;
}

export interface RuntimeInfo {
  exists: boolean;
  up: boolean;
  addresses: string[];
  mtu: number;
  public_key: string;
  listen_port: number;
  any_handshake: boolean;
  total_transmit_bytes: number;
  total_receive_bytes: number;
  routes_applied: boolean;
  managed_routes: string[];
  kernel_module: boolean;
}

export interface StatusInfo {
  interface: string;
  route_mode: string;
  network_control: NetworkControlInfo;
  states: {
    interface_created: StateInfo;
    peer_handshake: StateInfo;
    traffic_ok: StateInfo;
    route_reachable: StateInfo;
  };
  active_profile: { id: string; name: string; endpoint: string } | null;
  runtime: RuntimeInfo | null;
}

export interface PeerView {
  public_key: string;
  public_key_fingerprint?: string;
  preshared_key_set: boolean;
  endpoint: string;
  allowed_ips: string[];
  persistent_keepalive: number;
}

export interface ProfileView {
  id: string;
  name: string;
  interface: string;
  private_key_set: boolean;
  private_key_fingerprint?: string;
  addresses: string[];
  dns: string[];
  mtu: number;
  persistent_keepalive: number;
  peers: PeerView[];
  created_at: string;
  updated_at: string;
}

export interface SettingsView {
  auto_connect: boolean;
  auto_reconnect: boolean;
  route_mode: string;
  active_profile_id: string;
  log_level: string;
}

export interface DiagnosticItem {
  name: string;
  status: string;
  detail: string;
}

export interface PeerRuntime {
  index: number;
  profile_id: string;
  public_key: string;
  fingerprint: string;
  endpoint: string;
  allowed_ips: string[];
  persistent_keepalive: number;
  preshared_key_set: boolean;
  last_handshake: string | null;
  has_handshake: boolean;
  transmit_bytes: number;
  receive_bytes: number;
}

export interface RouteItem {
  profile_id: string;
  peer: number;
  cidr: string;
  mode: string;
  applied: boolean;
}
