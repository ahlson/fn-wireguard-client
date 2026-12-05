package main

// Helper 与 Web 后端之间的数据结构。Helper 只处理结构化数据，
// 接口名固定为 wg-srv，不接受任何外部传入的接口名或命令字符串。

const (
	managedInterface = "wg-srv"
	helperVersion    = "0.1.0"
)

type ErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type OkResponse struct {
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
}

// ServerConfigRequest 启动/更新服务端所需的全部参数。
// 所有字段在 Helper 内独立校验，不信任 Web 层。
type ServerConfigRequest struct {
	PrivateKey string `json:"private_key"`
	ListenPort int    `json:"listen_port"`
	Address    string `json:"address"`      // 服务端隧道地址，如 10.100.0.1/24
	MTU        int    `json:"mtu"`
	// NAT 出口接口留空表示由系统路由决定（推荐）；也可显式指定物理接口。
	NATEnabled bool   `json:"nat_enabled"`
	NATInterface string `json:"nat_interface,omitempty"`
}

// PeerRequest 表示一个客户端 Peer。
type PeerRequest struct {
	PublicKey    string `json:"public_key"`
	PresharedKey string `json:"preshared_key,omitempty"`
	AllowedIPs   []string `json:"allowed_ips"` // 客户端隧道 IP，如 10.100.0.2/32
}

// ApplyPeersRequest 全量替换 Peer 列表（声明式，Helper 内与内核状态对齐）。
type ApplyPeersRequest struct {
	Peers []PeerRequest `json:"peers"`
}

// PeerRuntime 是单个客户端的实时运行状态。
type PeerRuntime struct {
	PublicKey     string   `json:"public_key"`
	AllowedIPs    []string `json:"allowed_ips"`
	LastHandshake string   `json:"last_handshake,omitempty"`
	HasHandshake  bool     `json:"has_handshake"`
	TransmitBytes int64    `json:"transmit_bytes"`
	ReceiveBytes  int64    `json:"receive_bytes"`
}

// StatusResponse 区分接口状态、握手状态、流量状态、NAT 状态。
type StatusResponse struct {
	OK            bool          `json:"ok"`
	Interface     string        `json:"interface"`
	Exists        bool          `json:"exists"`
	Up            bool          `json:"up"`
	Address       string        `json:"address,omitempty"`
	MTU           int           `json:"mtu,omitempty"`
	PublicKey     string        `json:"public_key,omitempty"`
	ListenPort    int           `json:"listen_port,omitempty"`
	KernelModule  bool          `json:"kernel_module"`
	NATEnabled    bool          `json:"nat_enabled"`
	NATRuleActive bool          `json:"nat_rule_active"`
	IPForwardOn   bool          `json:"ip_forward_on"`
	Peers         []PeerRuntime `json:"peers"`
	AnyHandshake  bool          `json:"any_handshake"`
	TotalTransmit int64         `json:"total_transmit_bytes"`
	TotalReceive  int64         `json:"total_receive_bytes"`
	HelperVersion string        `json:"helper_version"`
}

type managedState struct {
	Interface    string `json:"interface"`
	NATEnabled   bool   `json:"nat_enabled"`
	NATInterface string `json:"nat_interface,omitempty"`
	IPForwardWas bool   `json:"ip_forward_was"` // 启动前的 ip_forward 值，用于精确恢复
}
