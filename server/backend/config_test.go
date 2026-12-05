package main

import (
	"encoding/json"
	"strings"
	"testing"

	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
)

func genKey(t *testing.T) (string, string) {
	t.Helper()
	priv, err := wgtypes.GeneratePrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	return priv.String(), priv.PublicKey().String()
}

func TestValidateServerConfigInput(t *testing.T) {
	priv, _ := genKey(t)
	base := func() *ServerConfig {
		return &ServerConfig{
			PrivateKey: priv, ListenPort: 51820, Address: "10.100.0.1/24",
			MTU: 1420, DNS: []string{"8.8.8.8"},
		}
	}
	if err := validateServerConfigInput(base()); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(*ServerConfig)
	}{
		{"bad key", func(c *ServerConfig) { c.PrivateKey = "bad" }},
		{"port 0", func(c *ServerConfig) { c.ListenPort = 0 }},
		{"bad address", func(c *ServerConfig) { c.Address = "10.100.0.1" }},
		{"not /24", func(c *ServerConfig) { c.Address = "10.100.0.1/16" }},
		{"bad dns", func(c *ServerConfig) { c.DNS = []string{"not-an-ip"} }},
		{"bad endpoint", func(c *ServerConfig) { c.Endpoint = "garbage" }},
		{"iface injection", func(c *ServerConfig) { c.NATInterface = "eth0;id" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := base()
			tc.mutate(c)
			if err := validateServerConfigInput(c); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestRenderClientConfig(t *testing.T) {
	priv, pub := genKey(t)
	cpriv, _ := genKey(t)
	cfg := &ServerConfig{
		PrivateKey: priv, Endpoint: "1.2.3.4:51820", DNS: []string{"8.8.8.8"}, MTU: 1420,
	}
	client := &Client{PrivateKey: cpriv, Address: "10.100.0.2/32", AllowedIPs: []string{"0.0.0.0/0"}}
	text, err := renderClientConfig(cfg, client)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"[Interface]", "[Peer]", "PrivateKey = " + cpriv, "PublicKey = " + pub,
		"Address = 10.100.0.2/32", "Endpoint = 1.2.3.4:51820", "PersistentKeepalive = 25",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("config missing %q\n%s", want, text)
		}
	}
	// 服务端私钥绝不能出现在客户端配置里。
	if strings.Contains(text, priv) {
		t.Fatal("server private key leaked into client config")
	}
}

func TestRenderClientConfigRequiresEndpoint(t *testing.T) {
	priv, _ := genKey(t)
	cpriv, _ := genKey(t)
	cfg := &ServerConfig{PrivateKey: priv, Endpoint: ""}
	client := &Client{PrivateKey: cpriv, Address: "10.100.0.2/32"}
	if _, err := renderClientConfig(cfg, client); err == nil {
		t.Fatal("empty endpoint should be rejected")
	}
}

func TestClientViewRedactsSecrets(t *testing.T) {
	_, pub := genKey(t)
	c := Client{ID: "0123456789abcdef", Name: "phone", PublicKey: pub, PrivateKey: "SECRET", PresharedKey: "PSK"}
	v := c.View()
	if v.PublicKey != pub || !v.HasPreshared {
		t.Fatal("view fields incorrect")
	}
	data, _ := json.Marshal(v)
	if strings.Contains(string(data), "SECRET") || strings.Contains(string(data), "PSK") {
		t.Fatal("client view leaked secrets")
	}
}

func TestNextAddress(t *testing.T) {
	clients := []Client{{Address: "10.100.0.2/32"}, {Address: "10.100.0.3/32"}}
	addr, err := nextAddress(clients, "10.100.0.1/24")
	if err != nil {
		t.Fatal(err)
	}
	if addr != "10.100.0.4/32" {
		t.Fatalf("got %s", addr)
	}
}

func TestNormalizePeerAllowedIPs(t *testing.T) {
	// 旧数据：AllowedIPs 存成了默认路由，应修正为客户端隧道地址。
	old := &Client{Address: "10.100.0.5/32", AllowedIPs: []string{"0.0.0.0/0", "::/0"}}
	got := normalizePeerAllowedIPs(old)
	if len(got) != 1 || got[0] != "10.100.0.5/32" {
		t.Fatalf("old data not normalized: %v", got)
	}
	// 新数据：保持隧道地址。
	neu := &Client{Address: "10.100.0.6/32", AllowedIPs: []string{"10.100.0.6/32"}}
	got = normalizePeerAllowedIPs(neu)
	if len(got) != 1 || got[0] != "10.100.0.6/32" {
		t.Fatalf("new data changed: %v", got)
	}
	// 空 AllowedIPs 回退到 Address。
	empty := &Client{Address: "10.100.0.7/32"}
	got = normalizePeerAllowedIPs(empty)
	if len(got) != 1 || got[0] != "10.100.0.7/32" {
		t.Fatalf("empty not defaulted: %v", got)
	}
}
