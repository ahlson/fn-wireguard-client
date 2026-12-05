export interface SystemInfo {
  version: string;
  server_public_key: string;
  csrf_token: string;
  gateway_prefix: string;
  network_control: { available: boolean; mode: string };
}

export interface ServerView {
  public_key: string;
  listen_port: number;
  address: string;
  mtu: number;
  dns: string[];
  endpoint: string;
  nat_enabled: boolean;
  nat_interface: string;
  auto_start: boolean;
}

export interface ClientView {
  id: string;
  name: string;
  public_key: string;
  address: string;
  allowed_ips: string[];
  enabled: boolean;
  created_at: string;
  has_preshared_key: boolean;
}

export interface PeerRuntime {
  public_key: string;
  name: string;
  allowed_ips: string[];
  has_handshake: boolean;
  last_handshake: string;
  transmit_bytes: number;
  receive_bytes: number;
}

export interface StatusView {
  interface: string;
  exists: boolean;
  up: boolean;
  address: string;
  mtu: number;
  public_key: string;
  listen_port: number;
  kernel_module: boolean;
  nat_enabled: boolean;
  nat_rule_active: boolean;
  ip_forward_on: boolean;
  peers: PeerRuntime[];
  any_handshake: boolean;
  total_transmit_bytes: number;
  total_receive_bytes: number;
}

export interface CheckItem {
  name: string;
  ok: boolean;
}
