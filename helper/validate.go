package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
)

// 接口名固定为 wg-fn，不接受任何外部传入的接口名。
const managedInterface = "wg-fn"

var (
	hostnameRE = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
	keyRE      = regexp.MustCompile(`^[A-Za-z0-9+/]{43}=$`)
)

// validateApplyRequest 在 Helper 内独立、严格地重新校验所有参数。
// 这是 root 进程的最后一道防线：任何非法输入都必须在这里被拒绝。
func validateApplyRequest(req *ApplyRequest) error {
	if req == nil {
		return errors.New("请求不能为空")
	}
	if _, err := normalizeWireGuardKey(req.PrivateKey); err != nil {
		return fmt.Errorf("PrivateKey: %w", err)
	}
	if len(req.Addresses) == 0 {
		return errors.New("至少需要一个 Address")
	}
	for _, addr := range req.Addresses {
		if err := validateCIDR(addr); err != nil {
			return fmt.Errorf("Address %q: %w", addr, err)
		}
	}
	for _, dns := range req.DNS {
		if net.ParseIP(dns) == nil {
			return fmt.Errorf("DNS %q 不是合法 IP", dns)
		}
	}
	if req.MTU < 1280 || req.MTU > 9000 {
		return fmt.Errorf("MTU 必须在 1280 到 9000 之间，当前 %d", req.MTU)
	}
	if len(req.Peers) == 0 {
		return errors.New("至少需要一个 Peer")
	}
	for i := range req.Peers {
		peer := &req.Peers[i]
		if _, err := normalizeWireGuardKey(peer.PublicKey); err != nil {
			return fmt.Errorf("Peer %d PublicKey: %w", i+1, err)
		}
		if peer.PresharedKey != "" {
			if _, err := normalizeWireGuardKey(peer.PresharedKey); err != nil {
				return fmt.Errorf("Peer %d PresharedKey: %w", i+1, err)
			}
		}
		if peer.Endpoint != "" {
			if err := validateEndpoint(peer.Endpoint); err != nil {
				return fmt.Errorf("Peer %d Endpoint: %w", i+1, err)
			}
		}
		if len(peer.AllowedIPs) == 0 {
			return fmt.Errorf("Peer %d 至少需要一个 AllowedIP", i+1)
		}
		for _, cidr := range peer.AllowedIPs {
			if err := validateNetworkCIDR(cidr); err != nil {
				return fmt.Errorf("Peer %d AllowedIP %q: %w", i+1, cidr, err)
			}
		}
		if peer.PersistentKeepalive < 0 || peer.PersistentKeepalive > 65535 {
			return fmt.Errorf("Peer %d PersistentKeepalive 超出范围", i+1)
		}
	}
	return nil
}

// normalizeWireGuardKey 校验并返回标准的 32 字节 Base64 WireGuard 密钥。
func normalizeWireGuardKey(value string) (string, error) {
	value = strings.TrimSpace(value)
	if !keyRE.MatchString(value) {
		return "", errors.New("必须是 32 字节 Base64 密钥")
	}
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(raw) != 32 {
		return "", errors.New("必须是 32 字节 Base64 密钥")
	}
	return value, nil
}

func validateCIDR(value string) error {
	if _, _, err := net.ParseCIDR(value); err != nil {
		return fmt.Errorf("不是合法 CIDR")
	}
	return nil
}

// validateNetworkCIDR 要求 AllowedIPs 是网络地址，拒绝 10.0.0.0/0、192.168.1.5/24
// 这类带主机位的写法，避免归一化后绕过默认路由保护或与冲突检测对不上。
func validateNetworkCIDR(value string) error {
	ip, ipnet, err := net.ParseCIDR(value)
	if err != nil {
		return fmt.Errorf("不是合法 CIDR")
	}
	if !ip.Equal(ipnet.IP) {
		return fmt.Errorf("必须是网络地址（如 %s）", ipnet.String())
	}
	return nil
}

func validateEndpoint(value string) error {
	value = strings.TrimSpace(value)
	host, portText, err := net.SplitHostPort(value)
	if err != nil {
		return errors.New("格式必须为主机:端口")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return errors.New("端口必须在 1 到 65535 之间")
	}
	host = strings.Trim(host, "[]")
	if net.ParseIP(host) != nil {
		return nil
	}
	if len(host) > 253 || !hostnameRE.MatchString(host) || strings.Contains(host, "..") {
		return errors.New("主机名不合法")
	}
	return nil
}

// parseAllowedIPs 把 CIDR 字符串解析为 net.IPNet，供 wgctrl 使用。
func parseAllowedIPs(values []string) ([]net.IPNet, error) {
	out := make([]net.IPNet, 0, len(values))
	for _, value := range values {
		_, ipnet, err := net.ParseCIDR(value)
		if err != nil {
			return nil, fmt.Errorf("CIDR %q 非法: %w", value, err)
		}
		out = append(out, *ipnet)
	}
	return out, nil
}
