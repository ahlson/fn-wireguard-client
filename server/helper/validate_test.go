package main

import (
	"strings"
	"testing"
)

const validKey = "hcmhCYiqdtVDyN5/ZHA6Uygl+q3LXzldMC8XkYvK7+c="

func validConfig() *ServerConfigRequest {
	return &ServerConfigRequest{
		PrivateKey: validKey,
		ListenPort: 51820,
		Address:    "10.100.0.1/24",
		MTU:        1420,
	}
}

func TestValidateServerConfig(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*ServerConfigRequest)
		wantErr bool
	}{
		{"valid", func(*ServerConfigRequest) {}, false},
		{"bad key", func(c *ServerConfigRequest) { c.PrivateKey = "short" }, true},
		{"port zero", func(c *ServerConfigRequest) { c.ListenPort = 0 }, true},
		{"port too big", func(c *ServerConfigRequest) { c.ListenPort = 70000 }, true},
		{"bad address", func(c *ServerConfigRequest) { c.Address = "10.100.0.1" }, true},
		{"mtu too small", func(c *ServerConfigRequest) { c.MTU = 100 }, true},
		{"bad iface", func(c *ServerConfigRequest) { c.NATInterface = "eth0; rm -rf /" }, true},
		{"iface injection", func(c *ServerConfigRequest) { c.NATInterface = "$(id)" }, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := validConfig()
			tc.mutate(c)
			err := validateServerConfig(c)
			if (err != nil) != tc.wantErr {
				t.Fatalf("wantErr=%v got=%v", tc.wantErr, err)
			}
		})
	}
}

func TestValidatePeers(t *testing.T) {
	req := &ApplyPeersRequest{Peers: []PeerRequest{{
		PublicKey:  validKey,
		AllowedIPs: []string{"10.100.0.2/32"},
	}}}
	if err := validatePeers(req); err != nil {
		t.Fatalf("valid peers rejected: %v", err)
	}

	// 重复公钥
	req.Peers = append(req.Peers, req.Peers[0])
	if err := validatePeers(req); err == nil {
		t.Fatal("duplicate public key should be rejected")
	}

	// 非法 CIDR
	req = &ApplyPeersRequest{Peers: []PeerRequest{{
		PublicKey:  validKey,
		AllowedIPs: []string{"0.0.0.0/0"},
	}}}
	// 0.0.0.0/0 作为 Peer AllowedIPs 在服务端语义非法（会把所有流量指向该客户端）
	if err := validatePeers(req); err == nil {
		t.Fatal("default route in peer allowed_ips should be rejected")
	}
}

func TestIsSafeInterfaceName(t *testing.T) {
	for _, s := range []string{"eth0", "ens33", "br-abc", "bond0.1"} {
		if !isSafeInterfaceName(s) {
			t.Fatalf("%s should be safe", s)
		}
	}
	for _, s := range []string{"", "eth0;ls", "../../etc", "a b", strings.Repeat("a", 20)} {
		if isSafeInterfaceName(s) {
			t.Fatalf("%q should be unsafe", s)
		}
	}
}
