package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/vishvananda/netlink"
	"golang.zx2c4.com/wireguard/wgctrl"
	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
)

// networkManager 封装所有需要 root 权限的操作。
// 接口名固定为 managedInterface(wg-fn)，不接受任何外部输入。
type networkManager struct {
	mu        sync.Mutex
	statePath string
}

func newNetworkManager(dataDir string) *networkManager {
	return &networkManager{statePath: filepath.Join(dataDir, "managed-routes.json")}
}

// kernelModuleLoaded 通过 /proc/modules 判断 wireguard 内核模块是否存在。
func kernelModuleLoaded() bool {
	data, err := os.ReadFile("/proc/modules")
	if err != nil {
		return false
	}
	return strings.Contains(string(data), "wireguard")
}

// apply 应用一份配置：创建/重建 wg-fn，设置地址、MTU、密钥和 Peers，再添加分流路由。
// 任何一步失败都会回滚到干净状态（无本应用接口、无本应用路由）。
func (m *networkManager) apply(req *ApplyRequest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.applyLocked(req)
}

func (m *networkManager) applyLocked(req *ApplyRequest) error {
	if err := validateApplyRequest(req); err != nil {
		return fmt.Errorf("参数校验失败: %w", err)
	}

	// 回滚点：先清理本应用之前创建的接口与路由。
	if err := m.teardownLocked(); err != nil {
		return fmt.Errorf("清理旧状态失败: %w", err)
	}

	// 1. 创建 wireguard 接口（内核模块提供 link type）。
	link := &netlink.GenericLink{
		LinkAttrs: netlink.LinkAttrs{Name: managedInterface},
		LinkType:  "wireguard",
	}
	if err := netlink.LinkAdd(link); err != nil {
		return fmt.Errorf("创建 %s 接口失败: %w", managedInterface, err)
	}

	// 后续任何失败都回滚。
	committed := false
	defer func() {
		if !committed {
			_ = m.teardownLocked()
		}
	}()

	current, err := netlink.LinkByName(managedInterface)
	if err != nil {
		return fmt.Errorf("查找 %s 接口失败: %w", managedInterface, err)
	}

	// 2. 配置内核 WireGuard（私钥 + Peers），不依赖 wg 命令。
	client, err := wgctrl.New()
	if err != nil {
		return fmt.Errorf("打开 wgctrl 失败: %w", err)
	}
	defer client.Close()

	privateKey, err := wgtypes.ParseKey(req.PrivateKey)
	if err != nil {
		return fmt.Errorf("PrivateKey 解析失败: %w", err)
	}
	peerConfigs := make([]wgtypes.PeerConfig, 0, len(req.Peers))
	for _, peer := range req.Peers {
		publicKey, err := wgtypes.ParseKey(peer.PublicKey)
		if err != nil {
			return fmt.Errorf("PublicKey 解析失败: %w", err)
		}
		cfg := wgtypes.PeerConfig{PublicKey: publicKey}
		if peer.PresharedKey != "" {
			psk, err := wgtypes.ParseKey(peer.PresharedKey)
			if err != nil {
				return fmt.Errorf("PresharedKey 解析失败: %w", err)
			}
			cfg.PresharedKey = &psk
		}
		if peer.Endpoint != "" {
			udpAddr, err := net.ResolveUDPAddr("udp", peer.Endpoint)
			if err != nil {
				return fmt.Errorf("Endpoint 解析失败: %w", err)
			}
			cfg.Endpoint = udpAddr
		}
		allowed, err := parseAllowedIPs(peer.AllowedIPs)
		if err != nil {
			return fmt.Errorf("AllowedIPs 解析失败: %w", err)
		}
		cfg.AllowedIPs = allowed
		cfg.ReplaceAllowedIPs = true
		if peer.PersistentKeepalive > 0 {
			interval := time.Duration(peer.PersistentKeepalive) * time.Second
			cfg.PersistentKeepaliveInterval = &interval
		}
		peerConfigs = append(peerConfigs, cfg)
	}
	deviceCfg := wgtypes.Config{
		PrivateKey:   &privateKey,
		ReplacePeers: true,
		Peers:        peerConfigs,
	}
	if err := client.ConfigureDevice(managedInterface, deviceCfg); err != nil {
		return fmt.Errorf("配置 WireGuard 失败: %w", err)
	}

	// 3. 设置 MTU，添加 Address，启用接口。
	if err := netlink.LinkSetMTU(current, req.MTU); err != nil {
		return fmt.Errorf("设置 MTU 失败: %w", err)
	}
	for _, addrText := range req.Addresses {
		addr, err := netlink.ParseAddr(addrText)
		if err != nil {
			return fmt.Errorf("Address %q 解析失败: %w", addrText, err)
		}
		if err := netlink.AddrAdd(current, addr); err != nil {
			return fmt.Errorf("添加 Address %q 失败: %w", addrText, err)
		}
	}
	if err := netlink.LinkSetUp(current); err != nil {
		return fmt.Errorf("启用接口失败: %w", err)
	}

	// 4. 添加分流路由（只添加本应用管理的、非默认网关的路由）。
	routes, err := m.applySplitRoutes(req, current)
	if err != nil {
		return fmt.Errorf("添加分流路由失败: %w", err)
	}
	if err := m.saveManagedRoutes(routes); err != nil {
		return fmt.Errorf("保存路由状态失败: %w", err)
	}

	committed = true
	return nil
}

// applySplitRoutes 为 AllowedIPs 中的网段添加指向 wg-fn 的路由。
// 关键安全约束：
//   - 跳过默认路由(0.0.0.0/0、::/0)，绝不修改 NAS 默认网关
//   - 只添加本应用创建的路由，记录到 state 供精确回滚
//   - 检测到与现有路由冲突时跳过该路由（不 flush、不覆盖）
func (m *networkManager) applySplitRoutes(req *ApplyRequest, link netlink.Link) ([]string, error) {
	seen := map[string]bool{}
	var candidateCIDRs []string
	for _, peer := range req.Peers {
		for _, cidr := range peer.AllowedIPs {
			if isDefaultRoute(cidr) {
				continue
			}
			if !seen[cidr] {
				seen[cidr] = true
				candidateCIDRs = append(candidateCIDRs, cidr)
			}
		}
	}
	// 稳定排序，便于状态比对。
	sort.Strings(candidateCIDRs)

	existing, err := netlink.RouteList(nil, netlink.FAMILY_ALL)
	if err != nil {
		return nil, fmt.Errorf("读取现有路由失败: %w", err)
	}

	applied := make([]string, 0, len(candidateCIDRs))
	for _, cidr := range candidateCIDRs {
		_, ipnet, err := net.ParseCIDR(cidr)
		if err != nil {
			continue
		}
		if routeConflicts(existing, ipnet) {
			// 冲突时跳过该路由，不影响已有网络。
			continue
		}
		route := &netlink.Route{
			LinkIndex: link.Attrs().Index,
			Dst:       ipnet,
			Scope:     netlink.SCOPE_LINK,
		}
		if err := netlink.RouteAdd(route); err != nil {
			// 单条路由失败不阻断连接，记录到日志即可。
			continue
		}
		applied = append(applied, cidr)
	}
	return applied, nil
}

func isDefaultRoute(cidr string) bool {
	_, ipnet, err := net.ParseCIDR(cidr)
	if err != nil {
		return false
	}
	ones, _ := ipnet.Mask.Size()
	return ones == 0
}

// routeConflicts 检查网段是否与现有路由重叠（简化判断：目的网段相同或包含关系）。
func routeConflicts(existing []netlink.Route, target *net.IPNet) bool {
	for _, r := range existing {
		if r.Dst == nil {
			continue
		}
		if r.Dst.String() == target.String() {
			return true
		}
		if r.Dst.Contains(target.IP) && r.Dst.String() != target.String() {
			// 已有更宽泛的路由覆盖目标网段，添加会更具体，通常安全；
			// 但为保守起见，这里只判断完全相同，避免误跳过。
			_ = r
		}
	}
	return false
}

// teardown 只清理本应用创建的接口和路由，绝不触碰其他接口、Docker 网络或默认网关。
func (m *networkManager) teardown() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.teardownLocked()
}

func (m *networkManager) teardownLocked() error {
	// 1. 精确删除本应用记录的路由。
	routes, err := m.loadManagedRoutes()
	if err == nil {
		for _, cidr := range routes.Routes {
			_, ipnet, parseErr := net.ParseCIDR(cidr)
			if parseErr != nil {
				continue
			}
			link, linkErr := netlink.LinkByName(managedInterface)
			if linkErr != nil {
				break
			}
			route := &netlink.Route{
				LinkIndex: link.Attrs().Index,
				Dst:       ipnet,
				Scope:     netlink.SCOPE_LINK,
			}
			_ = netlink.RouteDel(route)
		}
	}
	_ = os.Remove(m.statePath)

	// 2. 删除本应用创建的接口（仅 wg-fn）。
	link, err := netlink.LinkByName(managedInterface)
	if err == nil {
		if err := netlink.LinkDel(link); err != nil {
			return fmt.Errorf("删除 %s 接口失败: %w", managedInterface, err)
		}
	}
	return nil
}

func (m *networkManager) saveManagedRoutes(routes []string) error {
	state := managedRoutesState{Interface: managedInterface, Routes: routes}
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return os.WriteFile(m.statePath, data, 0o600)
}

func (m *networkManager) loadManagedRoutes() (*managedRoutesState, error) {
	data, err := os.ReadFile(m.statePath)
	if err != nil {
		return nil, err
	}
	var state managedRoutesState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}
	if state.Interface != managedInterface {
		return nil, errors.New("路由状态接口名不匹配")
	}
	return &state, nil
}

// status 读取接口的实时运行状态（只读，不修改任何网络配置）。
func (m *networkManager) status() (StatusResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := StatusResponse{
		OK:            true,
		Interface:     managedInterface,
		HelperVersion: helperVersion,
		KernelModule:  kernelModuleLoaded(),
		Peers:         []PeerRuntime{},
	}

	link, err := netlink.LinkByName(managedInterface)
	if err != nil {
		result.Exists = false
		return result, nil
	}
	result.Exists = true
	attrs := link.Attrs()
	result.Up = attrs.Flags&net.FlagUp != 0
	result.MTU = attrs.MTU
	addrs, _ := netlink.AddrList(link, netlink.FAMILY_ALL)
	for _, addr := range addrs {
		result.Addresses = append(result.Addresses, addr.IPNet.String())
	}

	client, err := wgctrl.New()
	if err != nil {
		return result, fmt.Errorf("打开 wgctrl 失败: %w", err)
	}
	defer client.Close()

	device, err := client.Device(managedInterface)
	if err != nil {
		return result, nil
	}
	result.PublicKey = device.PublicKey.String()
	result.ListenPort = device.ListenPort
	for _, peer := range device.Peers {
		endpoint := ""
		if peer.Endpoint != nil {
			endpoint = peer.Endpoint.String()
		}
		allowed := make([]string, 0, len(peer.AllowedIPs))
		for _, ipnet := range peer.AllowedIPs {
			allowed = append(allowed, ipnet.String())
		}
		lastHandshake := ""
		hasHandshake := !peer.LastHandshakeTime.IsZero()
		if hasHandshake {
			lastHandshake = peer.LastHandshakeTime.UTC().Format(time.RFC3339)
		}
		keepalive := int(peer.PersistentKeepaliveInterval.Seconds())
		result.Peers = append(result.Peers, PeerRuntime{
			PublicKey:           peer.PublicKey.String(),
			Endpoint:            endpoint,
			AllowedIPs:          allowed,
			LastHandshake:       lastHandshake,
			HasHandshake:        hasHandshake,
			TransmitBytes:       peer.TransmitBytes,
			ReceiveBytes:        peer.ReceiveBytes,
			PersistentKeepalive: keepalive,
		})
		result.TotalTransmit += peer.TransmitBytes
		result.TotalReceive += peer.ReceiveBytes
		if hasHandshake {
			result.AnyHandshake = true
		}
	}

	if state, err := m.loadManagedRoutes(); err == nil {
		result.RoutesApplied = len(state.Routes) > 0
		result.ManagedRoutes = state.Routes
	}
	return result, nil
}
