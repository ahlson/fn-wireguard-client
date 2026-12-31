package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
)

const defaultMTU = 1420

var (
	errCommandHook = errors.New("配置中包含命令钩子，出于安全原因拒绝执行")
	hostnameRE     = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
	hookKeys       = map[string]bool{
		"preup": true, "postup": true, "predown": true, "postdown": true,
	}
	ignoredInterfaceKeys = map[string]bool{
		"listenport": true, "table": true, "fwmark": true, "saveconfig": true,
	}
)

// Peer 是配置中的一个 Peer。PresharedKey 只在持久化时使用，API 响应会脱敏。
type Peer struct {
	PublicKey               string   `json:"public_key"`
	PublicKeyFingerprint    string   `json:"public_key_fingerprint,omitempty"`
	PresharedKey            string   `json:"preshared_key,omitempty"`
	PresharedKeySet         bool     `json:"preshared_key_set"`
	PresharedKeyFingerprint string   `json:"preshared_key_fingerprint,omitempty"`
	Endpoint                string   `json:"endpoint"`
	AllowedIPs              []string `json:"allowed_ips"`
	PersistentKeepalive     int      `json:"persistent_keepalive"`
}

// Profile 是一份独立的 WireGuard 客户端配置。
type Profile struct {
	ID                    string   `json:"id"`
	Name                  string   `json:"name"`
	Interface             string   `json:"interface"`
	PrivateKey            string   `json:"private_key,omitempty"`
	PrivateKeySet         bool     `json:"private_key_set"`
	PrivateKeyFingerprint string   `json:"private_key_fingerprint,omitempty"`
	Addresses             []string `json:"addresses"`
	DNS                   []string `json:"dns"`
	MTU                   int      `json:"mtu"`
	PersistentKeepalive   int      `json:"persistent_keepalive"`
	Peers                 []Peer   `json:"peers"`
	CreatedAt             string   `json:"created_at"`
	UpdatedAt             string   `json:"updated_at"`
}

// ParseWireGuardConf 解析 wg-quick 风格 .conf，只接受结构化字段。
// 任何命令钩子都会被拒绝；解析结果不会被交给 Shell。
func ParseWireGuardConf(input string) (*Profile, error) {
	p := &Profile{
		Interface: "wg-fn",
		MTU:       defaultMTU,
		Addresses: []string{},
		DNS:       []string{},
		Peers:     []Peer{},
	}

	section := ""
	peerIdx := -1
	scanner := bufio.NewScanner(strings.NewReader(input))
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			switch section {
			case "interface":
				peerIdx = -1
			case "peer":
				p.Peers = append(p.Peers, Peer{AllowedIPs: []string{}})
				peerIdx = len(p.Peers) - 1
			default:
				return nil, fmt.Errorf("第 %d 行：不支持的配置段 %q", lineNo, section)
			}
			continue
		}

		idx := strings.Index(line, "=")
		if idx < 1 {
			return nil, fmt.Errorf("第 %d 行：不是合法的 key=value", lineNo)
		}
		key := strings.ToLower(strings.TrimSpace(line[:idx]))
		value := strings.TrimSpace(line[idx+1:])

		if hookKeys[key] {
			return nil, fmt.Errorf("第 %d 行：%w（%s）", lineNo, errCommandHook, key)
		}

		switch section {
		case "":
			return nil, fmt.Errorf("第 %d 行：字段 %q 不在任何配置段内", lineNo, key)
		case "interface":
			if err := applyInterfaceField(p, key, value, lineNo); err != nil {
				return nil, err
			}
		case "peer":
			if peerIdx < 0 {
				return nil, fmt.Errorf("第 %d 行：Peer 字段缺失 [Peer] 段", lineNo)
			}
			if err := applyPeerField(&p.Peers[peerIdx], key, value, lineNo); err != nil {
				return nil, err
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	if err := p.Validate(); err != nil {
		return nil, err
	}
	return p, nil
}

func applyInterfaceField(p *Profile, key, value string, lineNo int) error {
	switch key {
	case "privatekey":
		k, err := normalizeKey(value, "PrivateKey")
		if err != nil {
			return fmt.Errorf("第 %d 行：%w", lineNo, err)
		}
		p.PrivateKey = k
	case "address":
		p.Addresses = append(p.Addresses, splitList(value)...)
	case "dns":
		p.DNS = append(p.DNS, splitList(value)...)
	case "mtu":
		n, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("第 %d 行：MTU 必须是整数", lineNo)
		}
		p.MTU = n
	case "persistentkeepalive":
		n, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("第 %d 行：PersistentKeepalive 必须是整数", lineNo)
		}
		p.PersistentKeepalive = n
	default:
		if !ignoredInterfaceKeys[key] {
			return fmt.Errorf("第 %d 行：暂不支持 Interface 字段 %q", lineNo, key)
		}
	}
	return nil
}

func applyPeerField(peer *Peer, key, value string, lineNo int) error {
	switch key {
	case "publickey":
		k, err := normalizeKey(value, "PublicKey")
		if err != nil {
			return fmt.Errorf("第 %d 行：%w", lineNo, err)
		}
		peer.PublicKey = k
	case "presharedkey":
		k, err := normalizeKey(value, "PresharedKey")
		if err != nil {
			return fmt.Errorf("第 %d 行：%w", lineNo, err)
		}
		peer.PresharedKey = k
	case "endpoint":
		if err := validateEndpoint(value); err != nil {
			return fmt.Errorf("第 %d 行：Endpoint %w", lineNo, err)
		}
		peer.Endpoint = value
	case "allowedips":
		peer.AllowedIPs = append(peer.AllowedIPs, splitList(value)...)
	case "persistentkeepalive":
		n, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("第 %d 行：PersistentKeepalive 必须是整数", lineNo)
		}
		peer.PersistentKeepalive = n
	default:
		return fmt.Errorf("第 %d 行：暂不支持 Peer 字段 %q", lineNo, key)
	}
	return nil
}

// Validate 检查结构化配置是否满足最低安全与格式要求。
func (p *Profile) Validate() error {
	if _, err := normalizeKey(p.PrivateKey, "PrivateKey"); err != nil {
		return err
	}
	if p.Interface != "wg-fn" {
		return fmt.Errorf("接口名必须为 wg-fn")
	}
	if len(p.Addresses) == 0 {
		return fmt.Errorf("至少需要一个 Address")
	}
	if err := validateCIDRList(p.Addresses, "Address"); err != nil {
		return err
	}
	if err := validateCIDRList(p.DNS, "DNS"); err != nil && !isIPList(p.DNS) {
		return err
	}
	if p.MTU < 1280 || p.MTU > 9000 {
		return fmt.Errorf("MTU 必须在 1280 到 9000 之间")
	}
	if err := validateKeepalive(p.PersistentKeepalive); err != nil {
		return err
	}
	if len(p.Peers) == 0 {
		return fmt.Errorf("至少需要一个 Peer")
	}
	for i := range p.Peers {
		peer := &p.Peers[i]
		if _, err := normalizeKey(peer.PublicKey, "PublicKey"); err != nil {
			return fmt.Errorf("Peer %d：%w", i+1, err)
		}
		if peer.PresharedKey != "" {
			if _, err := normalizeKey(peer.PresharedKey, "PresharedKey"); err != nil {
				return fmt.Errorf("Peer %d：%w", i+1, err)
			}
		}
		if peer.Endpoint != "" {
			if err := validateEndpoint(peer.Endpoint); err != nil {
				return fmt.Errorf("Peer %d：Endpoint %w", i+1, err)
			}
		}
		if len(peer.AllowedIPs) == 0 {
			return fmt.Errorf("Peer %d：至少需要一个 AllowedIPs", i+1)
		}
		if err := validateNetworkCIDRList(peer.AllowedIPs, "AllowedIPs"); err != nil {
			return fmt.Errorf("Peer %d：%w", i+1, err)
		}
		if err := validateKeepalive(peer.PersistentKeepalive); err != nil {
			return fmt.Errorf("Peer %d：%w", i+1, err)
		}
	}
	return nil
}

// PublicView 返回可安全展示给前端的副本：私钥与预共享密钥被移除，只保留指纹。
func (p *Profile) PublicView() Profile {
	view := *p
	view.Addresses = append([]string{}, p.Addresses...)
	view.DNS = append([]string{}, p.DNS...)
	view.Peers = make([]Peer, len(p.Peers))
	for i, peer := range p.Peers {
		v := peer
		v.AllowedIPs = append([]string{}, peer.AllowedIPs...)
		v.PresharedKey = ""
		v.PresharedKeySet = peer.PresharedKey != ""
		v.PresharedKeyFingerprint = ""
		if v.PresharedKeySet {
			v.PresharedKeyFingerprint = fingerprint(peer.PresharedKey)
		}
		v.PublicKeyFingerprint = fingerprint(peer.PublicKey)
		view.Peers[i] = v
	}
	view.PrivateKey = ""
	view.PrivateKeySet = p.PrivateKey != ""
	view.PrivateKeyFingerprint = ""
	if view.PrivateKeySet {
		view.PrivateKeyFingerprint = fingerprint(p.PrivateKey)
	}
	return view
}

func normalizeKey(value, field string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", fmt.Errorf("%s 不能为空", field)
	}
	raw, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(value)
	}
	if err != nil || len(raw) != 32 {
		return "", fmt.Errorf("%s 必须是 32 字节 Base64 密钥", field)
	}
	return base64.StdEncoding.EncodeToString(raw), nil
}

func validateCIDRList(values []string, field string) error {
	for _, v := range values {
		if v == "" {
			return fmt.Errorf("%s 包含空值", field)
		}
		if _, _, err := net.ParseCIDR(v); err != nil {
			return fmt.Errorf("%s %q 不是合法 CIDR", field, v)
		}
	}
	return nil
}

func isIPList(values []string) bool {
	for _, v := range values {
		if net.ParseIP(v) == nil {
			return false
		}
	}
	return len(values) > 0
}

func validateEndpoint(value string) error {
	host, portText, err := net.SplitHostPort(value)
	if err != nil {
		if strings.Count(value, ":") == 1 {
			idx := strings.LastIndex(value, ":")
			host, portText = value[:idx], value[idx+1:]
		} else {
			return fmt.Errorf("格式必须为主机:端口")
		}
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("端口必须在 1 到 65535 之间")
	}
	host = strings.Trim(host, "[]")
	if net.ParseIP(host) != nil {
		return nil
	}
	if len(host) > 253 || !hostnameRE.MatchString(host) || strings.Contains(host, "..") {
		return fmt.Errorf("主机名不合法")
	}
	return nil
}

func validateKeepalive(value int) error {
	if value < 0 || value > 65535 {
		return fmt.Errorf("PersistentKeepalive 必须在 0 到 65535 之间")
	}
	return nil
}

func splitList(value string) []string {
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func fingerprint(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:8])
}

// validateNetworkCIDRList 要求 AllowedIPs 是网络地址，拒绝带主机位的写法
// （如 10.0.0.0/0、192.168.1.5/24），与 Helper 侧校验一致。
func validateNetworkCIDRList(values []string, field string) error {
	for _, v := range values {
		ip, ipnet, err := net.ParseCIDR(v)
		if err != nil {
			return fmt.Errorf("%s %q 不是合法 CIDR", field, v)
		}
		if !ip.Equal(ipnet.IP) {
			return fmt.Errorf("%s %q 必须是网络地址（如 %s）", field, v, ipnet.String())
		}
	}
	return nil
}
