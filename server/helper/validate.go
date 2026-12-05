package main

import (
	"errors"
	"net"
	"strconv"
	"strings"

	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
)

// 所有来自 Web 层的参数都在这里重新校验，纵深防御。
// 接口名不接受外部输入，固定为 managedInterface。

func validateServerConfig(req *ServerConfigRequest) error {
	if req == nil {
		return errors.New("请求为空")
	}
	if _, err := wgtypes.ParseKey(req.PrivateKey); err != nil {
		return errors.New("PrivateKey 不是合法的 WireGuard 私钥")
	}
	if req.ListenPort < 1 || req.ListenPort > 65535 {
		return errors.New("ListenPort 必须在 1-65535 之间")
	}
	ip, _, err := net.ParseCIDR(req.Address)
	if err != nil || ip.To4() == nil {
		return errors.New("Address 必须是合法的 IPv4 CIDR")
	}
	if req.MTU < 576 || req.MTU > 9000 {
		return errors.New("MTU 必须在 576-9000 之间")
	}
	if req.NATInterface != "" && !isSafeInterfaceName(req.NATInterface) {
		return errors.New("NATInterface 包含非法字符")
	}
	return nil
}

func validatePeers(req *ApplyPeersRequest) error {
	if req == nil {
		return errors.New("请求为空")
	}
	seen := map[string]bool{}
	for _, peer := range req.Peers {
		key, err := wgtypes.ParseKey(peer.PublicKey)
		if err != nil {
			return errors.New("PublicKey 不是合法的 WireGuard 公钥")
		}
		k := key.String()
		if seen[k] {
			return errors.New("PublicKey 重复")
		}
		seen[k] = true
		if peer.PresharedKey != "" {
			if _, err := wgtypes.ParseKey(peer.PresharedKey); err != nil {
				return errors.New("PresharedKey 不是合法的 WireGuard 密钥")
			}
		}
		if len(peer.AllowedIPs) == 0 {
			return errors.New("AllowedIPs 不能为空")
		}
		for _, cidr := range peer.AllowedIPs {
			ip, _, err := net.ParseCIDR(cidr)
			if err != nil || ip.To4() == nil {
				return errors.New("AllowedIPs 必须是 IPv4 CIDR")
			}
			// 服务端 Peer 的 AllowedIPs 只能是该客户端的隧道地址，
			// 默认路由在这里语义错误（会把全部流量引向单个客户端）。
			if cidr == "0.0.0.0/0" {
				return errors.New("客户端 AllowedIPs 不能是默认路由")
			}
		}
	}
	return nil
}

// isSafeInterfaceName 只允许字母、数字、下划线、点、短横线，长度受限。
// 防止任何命令注入或路径穿越。
func isSafeInterfaceName(s string) bool {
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

// parsePort 保留给未来扩展，当前校验已内联。
func parsePort(s string) (int, error) {
	return strconv.Atoi(strings.TrimSpace(s))
}
