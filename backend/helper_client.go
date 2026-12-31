package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"
)

// helperClient 是 Web 后端访问 root Helper 的客户端。
// Web 后端本身以非特权用户运行，所有网络操作都通过这个受限 Unix Socket 完成。
type helperClient struct {
	socket     string
	httpClient *http.Client
}

func newHelperClient(socket string) *helperClient {
	return &helperClient{
		socket: socket,
		httpClient: &http.Client{
			Timeout: 25 * time.Second,
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					var dialer net.Dialer
					return dialer.DialContext(ctx, "unix", socket)
				},
			},
		},
	}
}

func (c *helperClient) available() bool {
	if c == nil || c.socket == "" {
		return false
	}
	info, err := os.Stat(c.socket)
	return err == nil && info.Mode()&os.ModeSocket != 0
}

// helperApplyRequest 与 Helper 的 ApplyRequest 字段对应。
type helperApplyRequest struct {
	PrivateKey string              `json:"private_key"`
	Addresses  []string            `json:"addresses"`
	MTU        int                 `json:"mtu"`
	Peers      []helperPeerRequest `json:"peers"`
}

type helperPeerRequest struct {
	PublicKey           string   `json:"public_key"`
	PresharedKey        string   `json:"preshared_key,omitempty"`
	Endpoint            string   `json:"endpoint,omitempty"`
	AllowedIPs          []string `json:"allowed_ips"`
	PersistentKeepalive int      `json:"persistent_keepalive,omitempty"`
}

// helperStatus 与 Helper 的 StatusResponse 对应（只取需要的字段）。
type helperStatus struct {
	OK            bool                `json:"ok"`
	Interface     string              `json:"interface"`
	Exists        bool                `json:"exists"`
	Up            bool                `json:"up"`
	Addresses     []string            `json:"addresses"`
	MTU           int                 `json:"mtu"`
	PublicKey     string              `json:"public_key"`
	ListenPort    int                 `json:"listen_port"`
	Peers         []helperPeerRuntime `json:"peers"`
	AnyHandshake  bool                `json:"any_handshake"`
	TotalTransmit int64               `json:"total_transmit_bytes"`
	TotalReceive  int64               `json:"total_receive_bytes"`
	RoutesApplied bool                `json:"routes_applied"`
	ManagedRoutes []string            `json:"managed_routes"`
	KernelModule  bool                `json:"kernel_module"`
}

type helperPeerRuntime struct {
	PublicKey           string   `json:"public_key"`
	Endpoint            string   `json:"endpoint"`
	AllowedIPs          []string `json:"allowed_ips"`
	LastHandshake       string   `json:"last_handshake"`
	HasHandshake        bool     `json:"has_handshake"`
	TransmitBytes       int64    `json:"transmit_bytes"`
	ReceiveBytes        int64    `json:"receive_bytes"`
	PersistentKeepalive int      `json:"persistent_keepalive"`
}

func (c *helperClient) call(method, rpcPath string, body any, out any) error {
	if !c.available() {
		return errors.New("网络控制 Helper 不可用")
	}
	var reader *bytes.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("序列化请求失败: %w", err)
		}
		reader = bytes.NewReader(data)
	} else {
		reader = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, "http://unix"+rpcPath, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("调用 Helper 失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		var errResp struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&errResp)
		if errResp.Message != "" {
			return fmt.Errorf("%s: %s", errResp.Code, errResp.Message)
		}
		return fmt.Errorf("Helper 返回 %d", resp.StatusCode)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

func (c *helperClient) apply(profile *Profile) error {
	req := helperApplyRequest{
		PrivateKey: profile.PrivateKey,
		Addresses:  profile.Addresses,
		MTU:        profile.MTU,
		Peers:      make([]helperPeerRequest, 0, len(profile.Peers)),
	}
	for _, peer := range profile.Peers {
		req.Peers = append(req.Peers, helperPeerRequest{
			PublicKey:           peer.PublicKey,
			PresharedKey:        peer.PresharedKey,
			Endpoint:            peer.Endpoint,
			AllowedIPs:          peer.AllowedIPs,
			PersistentKeepalive: peer.PersistentKeepalive,
		})
	}
	return c.call(http.MethodPost, "/rpc/apply", req, nil)
}

func (c *helperClient) disconnect() error {
	return c.call(http.MethodPost, "/rpc/disconnect", struct{}{}, nil)
}

func (c *helperClient) status() (*helperStatus, error) {
	var status helperStatus
	if err := c.call(http.MethodGet, "/rpc/status", nil, &status); err != nil {
		return nil, err
	}
	return &status, nil
}
