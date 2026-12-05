package main

// 本文件定义 Helper 与 Web 后端之间、以及 Helper 内部的状态数据结构。
// Helper 只处理结构化数据，绝不接收或执行任何命令字符串。

// ApplyRequest 是连接操作的完整请求。所有字段都必须在 Helper 内重新校验，
// 不信任调用方（Web 层）已经校验过——这是纵深防御。
type ApplyRequest struct {
	PrivateKey string        `json:"private_key"`
	Addresses  []string      `json:"addresses"`
	DNS        []string      `json:"dns"`
	MTU        int           `json:"mtu"`
	Peers      []PeerRequest `json:"peers"`
}

type PeerRequest struct {
	PublicKey           string   `json:"public_key"`
	PresharedKey        string   `json:"preshared_key,omitempty"`
	Endpoint            string   `json:"endpoint,omitempty"`
	AllowedIPs          []string `json:"allowed_ips"`
	PersistentKeepalive int      `json:"persistent_keepalive,omitempty"`
}

type ErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type OkResponse struct {
	OK      bool   `json:"ok"`
	Message string `json:"message,omitempty"`
}

// PeerRuntime 是单个 Peer 的实时运行状态。
type PeerRuntime struct {
	PublicKey           string `json:"public_key"`
	Endpoint            string `json:"endpoint,omitempty"`
	AllowedIPs          []string `json:"allowed_ips"`
	LastHandshake       string `json:"last_handshake,omitempty"`
	HasHandshake        bool   `json:"has_handshake"`
	TransmitBytes       int64  `json:"transmit_bytes"`
	ReceiveBytes        int64  `json:"receive_bytes"`
	PersistentKeepalive int    `json:"persistent_keepalive,omitempty"`
}

// StatusResponse 区分接口状态、握手状态、流量状态、路由状态，
// 绝不把"接口存在"等同于"连接成功"。
type StatusResponse struct {
	OK               bool         `json:"ok"`
	Interface        string       `json:"interface"`
	Exists           bool         `json:"exists"`
	Up               bool         `json:"up"`
	Addresses        []string     `json:"addresses,omitempty"`
	MTU              int          `json:"mtu,omitempty"`
	PublicKey        string       `json:"public_key,omitempty"`
	ListenPort       int          `json:"listen_port,omitempty"`
	Peers            []PeerRuntime `json:"peers"`
	AnyHandshake     bool         `json:"any_handshake"`
	TotalTransmit    int64        `json:"total_transmit_bytes"`
	TotalReceive     int64        `json:"total_receive_bytes"`
	RoutesApplied    bool         `json:"routes_applied"`
	ManagedRoutes    []string     `json:"managed_routes,omitempty"`
	HelperVersion    string       `json:"helper_version"`
	KernelModule     bool         `json:"kernel_module"`
}

// managedRoutesState 持久化本应用添加的路由，用于精确回滚。
// 只记录本应用创建的路由，绝不 flush 系统路由表。
type managedRoutesState struct {
	Interface string   `json:"interface"`
	Routes    []string `json:"routes"`
}
