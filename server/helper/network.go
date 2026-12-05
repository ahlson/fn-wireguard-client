package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/vishvananda/netlink"
	"golang.zx2c4.com/wireguard/wgctrl"
	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
)

// natComment 是本应用 MASQUERADE 规则的唯一标记。
// 只增删带此标记的规则，绝不 flush 整张 nat 表。
const natComment = "fnwgsrv_nat"

// networkManager 封装所有需要 root 权限的操作。接口名固定 wg-srv。
type networkManager struct {
	statePath string
}

func newNetworkManager(dataDir string) *networkManager {
	return &networkManager{statePath: filepath.Join(dataDir, "server-state.json")}
}

func kernelModuleLoaded() bool {
	data, err := os.ReadFile("/proc/modules")
	if err != nil {
		return false
	}
	return strings.Contains(string(data), "wireguard")
}

// start 创建/重建 wg-srv，配置服务端、Peer，启用接口，并按配置开启 NAT。
// 任何一步失败都会回滚到干净状态。
func (m *networkManager) start(req *ServerConfigRequest, peers *ApplyPeersRequest) error {
	if err := validateServerConfig(req); err != nil {
		return fmt.Errorf("服务端参数校验失败: %w", err)
	}
	if err := validatePeers(peers); err != nil {
		return fmt.Errorf("Peer 参数校验失败: %w", err)
	}

	// 先清理旧状态（含 NAT 回滚），保证幂等。
	if err := m.teardown(); err != nil {
		return fmt.Errorf("清理旧状态失败: %w", err)
	}

	committed := false
	defer func() {
		if !committed {
			_ = m.teardown()
		}
	}()

	link := &netlink.GenericLink{
		LinkAttrs: netlink.LinkAttrs{Name: managedInterface},
		LinkType:  "wireguard",
	}
	if err := netlink.LinkAdd(link); err != nil {
		return fmt.Errorf("创建 %s 失败: %w", managedInterface, err)
	}
	current, err := netlink.LinkByName(managedInterface)
	if err != nil {
		return fmt.Errorf("查找 %s 失败: %w", managedInterface, err)
	}

	client, err := wgctrl.New()
	if err != nil {
		return fmt.Errorf("打开 wgctrl 失败: %w", err)
	}
	defer client.Close()

	privateKey, err := wgtypes.ParseKey(req.PrivateKey)
	if err != nil {
		return fmt.Errorf("PrivateKey 解析失败: %w", err)
	}
	peerConfigs, err := buildPeerConfigs(peers)
	if err != nil {
		return err
	}
	deviceCfg := wgtypes.Config{
		PrivateKey:   &privateKey,
		ListenPort:   &req.ListenPort,
		ReplacePeers: true,
		Peers:        peerConfigs,
	}
	if err := client.ConfigureDevice(managedInterface, deviceCfg); err != nil {
		return fmt.Errorf("配置 WireGuard 失败: %w", err)
	}

	if err := netlink.LinkSetMTU(current, req.MTU); err != nil {
		return fmt.Errorf("设置 MTU 失败: %w", err)
	}
	addr, err := netlink.ParseAddr(req.Address)
	if err != nil {
		return fmt.Errorf("Address 解析失败: %w", err)
	}
	if err := netlink.AddrAdd(current, addr); err != nil {
		return fmt.Errorf("添加 Address 失败: %w", err)
	}
	if err := netlink.LinkSetUp(current); err != nil {
		return fmt.Errorf("启用接口失败: %w", err)
	}

	// 记录状态（含 ip_forward 原值），再做 NAT，保证 teardown 能精确恢复。
	state := managedState{
		Interface:    managedInterface,
		NATEnabled:   req.NATEnabled,
		NATInterface: req.NATInterface,
		IPForwardWas: ipForwardEnabled(),
	}
	if req.NATEnabled {
		if err := enableNAT(req.Address, req.NATInterface); err != nil {
			return fmt.Errorf("启用 NAT 失败: %w", err)
		}
	}
	if err := m.saveState(state); err != nil {
		return fmt.Errorf("保存状态失败: %w", err)
	}

	committed = true
	return nil
}

// applyPeers 全量替换 Peer 列表，不重建接口，不影响 NAT 与其他配置。
func (m *networkManager) applyPeers(req *ApplyPeersRequest) error {
	if err := validatePeers(req); err != nil {
		return fmt.Errorf("Peer 参数校验失败: %w", err)
	}
	client, err := wgctrl.New()
	if err != nil {
		return fmt.Errorf("打开 wgctrl 失败: %w", err)
	}
	defer client.Close()
	peerConfigs, err := buildPeerConfigs(req)
	if err != nil {
		return err
	}
	cfg := wgtypes.Config{ReplacePeers: true, Peers: peerConfigs}
	if err := client.ConfigureDevice(managedInterface, cfg); err != nil {
		return fmt.Errorf("更新 Peer 失败: %w", err)
	}
	return nil
}

func buildPeerConfigs(req *ApplyPeersRequest) ([]wgtypes.PeerConfig, error) {
	configs := make([]wgtypes.PeerConfig, 0, len(req.Peers))
	for _, peer := range req.Peers {
		pub, err := wgtypes.ParseKey(peer.PublicKey)
		if err != nil {
			return nil, fmt.Errorf("PublicKey 解析失败: %w", err)
		}
		cfg := wgtypes.PeerConfig{PublicKey: pub}
		if peer.PresharedKey != "" {
			psk, err := wgtypes.ParseKey(peer.PresharedKey)
			if err != nil {
				return nil, fmt.Errorf("PresharedKey 解析失败: %w", err)
			}
			cfg.PresharedKey = &psk
		}
		allowed := make([]net.IPNet, 0, len(peer.AllowedIPs))
		for _, cidr := range peer.AllowedIPs {
			_, ipnet, err := net.ParseCIDR(cidr)
			if err != nil {
				return nil, fmt.Errorf("AllowedIPs 解析失败: %w", err)
			}
			allowed = append(allowed, *ipnet)
		}
		cfg.AllowedIPs = allowed
		cfg.ReplaceAllowedIPs = true
		configs = append(configs, cfg)
	}
	return configs, nil
}

// teardown 精确清理：只删除本应用的接口、标记过的 NAT 规则；
// 并把 ip_forward 恢复到启动前的值。绝不 flush 任何系统规则表。
func (m *networkManager) teardown() error {
	state, _ := m.loadState()
	if state != nil && state.NATEnabled {
		removeNAT()
	}
	if state != nil && !state.IPForwardWas {
		// 启动前是关闭的，停止后恢复关闭，避免留下全局副作用。
		_ = setIPForward(false)
	}

	link, err := netlink.LinkByName(managedInterface)
	if err == nil {
		if err := netlink.LinkDel(link); err != nil {
			return fmt.Errorf("删除 %s 失败: %w", managedInterface, err)
		}
	}
	_ = os.Remove(m.statePath)
	return nil
}

func (m *networkManager) saveState(state managedState) error {
	data, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return os.WriteFile(m.statePath, data, 0o600)
}

func (m *networkManager) loadState() (*managedState, error) {
	data, err := os.ReadFile(m.statePath)
	if err != nil {
		return nil, err
	}
	var state managedState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}
	if state.Interface != managedInterface {
		return nil, errors.New("状态接口名不匹配")
	}
	return &state, nil
}

// status 读取实时运行状态，只读，不修改任何网络配置。
func (m *networkManager) status() (StatusResponse, error) {
	result := StatusResponse{
		OK:            true,
		Interface:     managedInterface,
		KernelModule:  kernelModuleLoaded(),
		IPForwardOn:   ipForwardEnabled(),
		NATRuleActive: natRuleExists(),
		Peers:         []PeerRuntime{},
		HelperVersion: helperVersion,
	}
	if state, err := m.loadState(); err == nil {
		result.NATEnabled = state.NATEnabled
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
	if len(addrs) > 0 {
		result.Address = addrs[0].IPNet.String()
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
		allowed := make([]string, 0, len(peer.AllowedIPs))
		for _, ipnet := range peer.AllowedIPs {
			allowed = append(allowed, ipnet.String())
		}
		handshake := ""
		has := !peer.LastHandshakeTime.IsZero()
		if has {
			handshake = peer.LastHandshakeTime.UTC().Format(time.RFC3339)
		}
		result.Peers = append(result.Peers, PeerRuntime{
			PublicKey:     peer.PublicKey.String(),
			AllowedIPs:    allowed,
			LastHandshake: handshake,
			HasHandshake:  has,
			TransmitBytes: peer.TransmitBytes,
			ReceiveBytes:  peer.ReceiveBytes,
		})
		result.TotalTransmit += peer.TransmitBytes
		result.TotalReceive += peer.ReceiveBytes
		if has {
			result.AnyHandshake = true
		}
	}
	return result, nil
}

// ---------- NAT / ip_forward ----------

func ipForwardEnabled() bool {
	data, err := os.ReadFile("/proc/sys/net/ipv4/ip_forward")
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(data)) == "1"
}

func setIPForward(on bool) error {
	value := "0"
	if on {
		value = "1"
	}
	cmd := exec.Command("sysctl", "-w", "net.ipv4.ip_forward="+value)
	return cmd.Run()
}

// enableNAT 添加一条带 comment 标记的 MASQUERADE 规则。
// 先确保 ip_forward 开启，再添加规则；规则以 comment 精确标识，便于回滚。
func enableNAT(address, natInterface string) error {
	if err := setIPForward(true); err != nil {
		return fmt.Errorf("开启 ip_forward 失败: %w", err)
	}
	_, ipnet, err := net.ParseCIDR(address)
	if err != nil {
		return err
	}
	args := []string{"-t", "nat", "-A", "POSTROUTING", "-s", ipnet.String()}
	if natInterface != "" {
		args = append(args, "-o", natInterface)
	}
	args = append(args, "-j", "MASQUERADE", "-m", "comment", "--comment", natComment)
	if out, err := exec.Command("iptables", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("iptables 添加规则失败: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// removeNAT 只删除带本应用 comment 标记的规则，绝不 flush nat 表。
// iptables 的 -D 需要完整规则规格，仅靠 comment 参数无法匹配删除，
// 因此先从 -S 读出完整规则（形如 -A POSTROUTING ...），把 -A 换成 -D 后删除。
func removeNAT() {
	out, err := exec.Command("iptables", "-t", "nat", "-S", "POSTROUTING").CombinedOutput()
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(out), "\n") {
		if !strings.Contains(line, natComment) {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "-A" {
			continue
		}
		delArgs := append([]string{"-t", "nat"}, fields...)
		delArgs[2] = "-D"
		_ = exec.Command("iptables", delArgs...).Run()
	}
}

func natRuleExists() bool {
	out, err := exec.Command("iptables", "-t", "nat", "-S", "POSTROUTING").CombinedOutput()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), natComment)
}
