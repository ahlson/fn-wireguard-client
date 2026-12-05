package main

import (
	"errors"
	"fmt"
	"net"
	"strings"

	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
)

func parseCIDRHost(cidr string) (string, *net.IPNet, error) {
	ip, ipnet, err := net.ParseCIDR(cidr)
	if err != nil {
		return "", nil, err
	}
	if ip.To4() == nil {
		return "", nil, errors.New("仅支持 IPv4")
	}
	return ip.String(), ipnet, nil
}

// validateServerConfigInput 校验来自 API 的服务端配置更新。
func validateServerConfigInput(cfg *ServerConfig) error {
	if _, err := wgtypes.ParseKey(cfg.PrivateKey); err != nil {
		return errors.New("私钥格式不正确")
	}
	if cfg.ListenPort < 1 || cfg.ListenPort > 65535 {
		return errors.New("监听端口必须在 1-65535 之间")
	}
	if _, _, err := parseNetwork(cfg.Address); err != nil {
		return fmt.Errorf("隧道地址必须是 IPv4 /24 CIDR: %w", err)
	}
	if cfg.MTU < 576 || cfg.MTU > 9000 {
		return errors.New("MTU 必须在 576-9000 之间")
	}
	for _, dns := range cfg.DNS {
		if net.ParseIP(dns) == nil {
			return fmt.Errorf("DNS 不是合法 IP: %s", dns)
		}
	}
	if cfg.Endpoint != "" {
		if _, _, err := net.SplitHostPort(cfg.Endpoint); err != nil {
			return errors.New("Endpoint 必须是 主机:端口 格式")
		}
	}
	if cfg.NATInterface != "" && !safeIface(cfg.NATInterface) {
		return errors.New("NAT 接口名包含非法字符")
	}
	return nil
}

func safeIface(s string) bool {
	if s == "" || len(s) > 15 {
		return false
	}
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') || r == '_' || r == '.' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func validateClientInput(name, address string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 64 {
		return errors.New("名称不能为空且不超过 64 字符")
	}
	if _, _, err := parseCIDRHost(address); err != nil {
		return errors.New("客户端地址必须是 IPv4 CIDR")
	}
	return nil
}

// renderClientConfig 生成标准 WireGuard .conf 文本。
// 只使用本应用生成的密钥，不执行任何配置里的命令。
func renderClientConfig(cfg *ServerConfig, client *Client) (string, error) {
	if cfg.Endpoint == "" {
		return "", errors.New("请先在服务端设置中填写 Endpoint（公网地址:端口）再下载配置")
	}
	serverPub, err := wgtypes.ParseKey(cfg.PrivateKey)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("[Interface]\n")
	fmt.Fprintf(&b, "PrivateKey = %s\n", client.PrivateKey)
	fmt.Fprintf(&b, "Address = %s\n", client.Address)
	if len(cfg.DNS) > 0 {
		fmt.Fprintf(&b, "DNS = %s\n", strings.Join(cfg.DNS, ", "))
	}
	fmt.Fprintf(&b, "MTU = %d\n", cfg.MTU)
	b.WriteString("\n[Peer]\n")
	fmt.Fprintf(&b, "PublicKey = %s\n", serverPub.PublicKey().String())
	if client.PresharedKey != "" {
		fmt.Fprintf(&b, "PresharedKey = %s\n", client.PresharedKey)
	}
	fmt.Fprintf(&b, "Endpoint = %s\n", cfg.Endpoint)
	// 下发给客户端的 AllowedIPs 表示"哪些流量走 VPN"，核心版默认全部走隧道。
	// 这与 Client.AllowedIPs（内核服务端 Peer 的回程路由）是两个不同概念。
	if len(client.ClientRoutes) > 0 {
		fmt.Fprintf(&b, "AllowedIPs = %s\n", strings.Join(client.ClientRoutes, ", "))
	} else {
		b.WriteString("AllowedIPs = 0.0.0.0/0, ::/0\n")
	}
	b.WriteString("PersistentKeepalive = 25\n")
	return b.String(), nil
}
