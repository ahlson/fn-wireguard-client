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

type helperServerConfig struct {
	PrivateKey   string `json:"private_key"`
	ListenPort   int    `json:"listen_port"`
	Address      string `json:"address"`
	MTU          int    `json:"mtu"`
	NATEnabled   bool   `json:"nat_enabled"`
	NATInterface string `json:"nat_interface,omitempty"`
}

type helperPeer struct {
	PublicKey    string   `json:"public_key"`
	PresharedKey string   `json:"preshared_key,omitempty"`
	AllowedIPs   []string `json:"allowed_ips"`
}

type helperStatus struct {
	OK            bool `json:"ok"`
	Interface     string `json:"interface"`
	Exists        bool `json:"exists"`
	Up            bool `json:"up"`
	Address       string `json:"address"`
	MTU           int  `json:"mtu"`
	PublicKey     string `json:"public_key"`
	ListenPort    int  `json:"listen_port"`
	KernelModule  bool `json:"kernel_module"`
	NATEnabled    bool `json:"nat_enabled"`
	NATRuleActive bool `json:"nat_rule_active"`
	IPForwardOn   bool `json:"ip_forward_on"`
	Peers         []helperPeerRuntime `json:"peers"`
	AnyHandshake  bool `json:"any_handshake"`
	TotalTransmit int64 `json:"total_transmit_bytes"`
	TotalReceive  int64 `json:"total_receive_bytes"`
}

type helperPeerRuntime struct {
	PublicKey     string   `json:"public_key"`
	AllowedIPs    []string `json:"allowed_ips"`
	LastHandshake string   `json:"last_handshake"`
	HasHandshake  bool     `json:"has_handshake"`
	TransmitBytes int64    `json:"transmit_bytes"`
	ReceiveBytes  int64    `json:"receive_bytes"`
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

func (c *helperClient) start(cfg *ServerConfig, peers []Client) error {
	body := struct {
		Server helperServerConfig `json:"server"`
		Peers  struct {
			Peers []helperPeer `json:"peers"`
		} `json:"peers"`
	}{
		Server: helperServerConfig{
			PrivateKey: cfg.PrivateKey, ListenPort: cfg.ListenPort,
			Address: cfg.Address, MTU: cfg.MTU,
			NATEnabled: cfg.NATEnabled, NATInterface: cfg.NATInterface,
		},
	}
	for _, cl := range peers {
		if !cl.Enabled {
			continue
		}
		body.Peers.Peers = append(body.Peers.Peers, helperPeer{
			PublicKey: cl.PublicKey, PresharedKey: cl.PresharedKey,
			AllowedIPs: normalizePeerAllowedIPs(&cl),
		})
	}
	return c.call(http.MethodPost, "/rpc/start", body, nil)
}

// normalizePeerAllowedIPs 保证传给 Helper 的服务端 Peer AllowedIPs 是该客户端的隧道地址。
// 对旧数据（曾把 0.0.0.0/0 存进 AllowedIPs）做兼容修正，避免升级后启动失败。
func normalizePeerAllowedIPs(cl *Client) []string {
	for _, cidr := range cl.AllowedIPs {
		if cidr == "0.0.0.0/0" || cidr == "::/0" {
			if cl.Address != "" {
				return []string{cl.Address}
			}
		}
	}
	if len(cl.AllowedIPs) == 0 && cl.Address != "" {
		return []string{cl.Address}
	}
	return cl.AllowedIPs
}

func (c *helperClient) applyPeers(peers []Client) error {
	body := struct {
		Peers []helperPeer `json:"peers"`
	}{}
	for _, cl := range peers {
		if !cl.Enabled {
			continue
		}
		body.Peers = append(body.Peers, helperPeer{
			PublicKey: cl.PublicKey, PresharedKey: cl.PresharedKey,
			AllowedIPs: normalizePeerAllowedIPs(&cl),
		})
	}
	return c.call(http.MethodPost, "/rpc/peers", body, nil)
}

func (c *helperClient) stop() error {
	return c.call(http.MethodPost, "/rpc/stop", struct{}{}, nil)
}

func (c *helperClient) status() (*helperStatus, error) {
	var status helperStatus
	if err := c.call(http.MethodGet, "/rpc/status", nil, &status); err != nil {
		return nil, err
	}
	return &status, nil
}
