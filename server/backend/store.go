package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
)

// 服务端配置与客户端列表持久化到数据目录，文件权限 0600。
// 私钥只在磁盘保存，任何 API 响应都不返回私钥。

const (
	serverConfigFile = "server.json"
	clientsFile      = "clients.json"
)

var idPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

type ServerConfig struct {
	PrivateKey   string   `json:"private_key"`
	ListenPort   int      `json:"listen_port"`
	Address      string   `json:"address"`
	MTU          int      `json:"mtu"`
	DNS          []string `json:"dns"`
	Endpoint     string   `json:"endpoint"`
	NATEnabled   bool     `json:"nat_enabled"`
	NATInterface string   `json:"nat_interface"`
	AutoStart    bool     `json:"auto_start"`
}

type Client struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	PrivateKey     string   `json:"private_key"`
	PublicKey      string   `json:"public_key"`
	PresharedKey   string   `json:"preshared_key,omitempty"`
	Address        string   `json:"address"`
	AllowedIPs     []string `json:"allowed_ips"`   // 服务端 Peer 视角：客户端隧道地址
	ClientRoutes   []string `json:"client_routes"` // 下发给客户端的 AllowedIPs（走 VPN 的流量），空表示全部
	Enabled        bool     `json:"enabled"`
	CreatedAt      string   `json:"created_at"`
}

// ClientView 是回给前端的脱敏视图，绝不含私钥。
type ClientView struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	PublicKey    string   `json:"public_key"`
	Address      string   `json:"address"`
	AllowedIPs   []string `json:"allowed_ips"`
	Enabled      bool     `json:"enabled"`
	CreatedAt    string   `json:"created_at"`
	HasPreshared bool     `json:"has_preshared_key"`
}

func (c Client) View() ClientView {
	return ClientView{
		ID: c.ID, Name: c.Name, PublicKey: c.PublicKey,
		Address: c.Address, AllowedIPs: c.AllowedIPs,
		Enabled: c.Enabled, CreatedAt: c.CreatedAt,
		HasPreshared: c.PresharedKey != "",
	}
}

type Store struct {
	dir string
	mu  sync.Mutex
}

func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir}
	// 首次运行时生成默认服务端配置与密钥。
	cfg, err := s.LoadServerConfig()
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		priv, err := wgtypes.GeneratePrivateKey()
		if err != nil {
			return nil, err
		}
		cfg = &ServerConfig{
			PrivateKey: priv.String(),
			ListenPort: 51820,
			Address:    "10.100.0.1/24",
			MTU:        1420,
			DNS:        []string{"8.8.8.8"},
			Endpoint:   "",
			NATEnabled: true,
		}
		if err := s.SaveServerConfig(cfg); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) path(name string) string { return filepath.Join(s.dir, name) }

func validID(id string) bool { return idPattern.MatchString(id) }

func (s *Store) LoadServerConfig() (*ServerConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.path(serverConfigFile))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cfg ServerConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (s *Store) SaveServerConfig(cfg *ServerConfig) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return s.writePrivate(s.path(serverConfigFile), data)
}

func (s *Store) LoadClients() ([]Client, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.path(clientsFile))
	if os.IsNotExist(err) {
		return []Client{}, nil
	}
	if err != nil {
		return nil, err
	}
	var clients []Client
	if err := json.Unmarshal(data, &clients); err != nil {
		return nil, err
	}
	if clients == nil {
		clients = []Client{}
	}
	return clients, nil
}

func (s *Store) SaveClients(clients []Client) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := json.MarshalIndent(clients, "", "  ")
	if err != nil {
		return err
	}
	return s.writePrivate(s.path(clientsFile), data)
}

func (s *Store) writePrivate(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}

func newID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// nextAddress 分配下一个可用的隧道地址（10.100.0.2 起）。
func nextAddress(clients []Client, network string) (string, error) {
	base, _, err := parseNetwork(network)
	if err != nil {
		return "", err
	}
	used := map[string]bool{}
	for _, c := range clients {
		ip, _, err := parseCIDRHost(c.Address)
		if err == nil {
			used[ip] = true
		}
	}
	// 在 /24 内找第一个未用地址（从 .2 到 .254）。
	for i := 2; i <= 254; i++ {
		addr := fmt.Sprintf("%s.%d/32", base, i)
		host := strings.Split(addr, "/")[0]
		if !used[host] {
			return addr, nil
		}
	}
	return "", errors.New("可用地址已耗尽")
}

// parseNetwork 从 "10.100.0.1/24" 取出 "10.100.0" 前缀。
func parseNetwork(network string) (string, string, error) {
	ip, ipnet, err := parseCIDRHost(network)
	if err != nil {
		return "", "", err
	}
	parts := strings.Split(ip, ".")
	if len(parts) != 4 {
		return "", "", errors.New("仅支持 IPv4 /24")
	}
	ones, bits := ipnet.Mask.Size()
	if ones != 24 || bits != 32 {
		return "", "", errors.New("仅支持 IPv4 /24 网段")
	}
	return strings.Join(parts[:3], "."), ipnet.String(), nil
}

func sortClients(clients []Client) {
	sort.Slice(clients, func(i, j int) bool { return clients[i].CreatedAt < clients[j].CreatedAt })
}

// 供 config.go 使用的时间戳工具。
func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
