package main

import (
	"strings"
	"testing"
)

const (
	testPrivKey = "YWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWE="
	testPubKey  = "YmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmI="
	testPSK     = "Y2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2NjY2M="
)

func validRequest() *ApplyRequest {
	return &ApplyRequest{
		PrivateKey: testPrivKey,
		Addresses:  []string{"10.13.0.2/32"},
		DNS:        []string{"1.1.1.1"},
		MTU:        1420,
		Peers: []PeerRequest{{
			PublicKey:           testPubKey,
			Endpoint:            "vpn.example.com:51820",
			AllowedIPs:          []string{"10.13.0.0/24"},
			PersistentKeepalive: 25,
		}},
	}
}

func TestValidateApplyRequestValid(t *testing.T) {
	if err := validateApplyRequest(validRequest()); err != nil {
		t.Fatalf("合法配置被拒绝: %v", err)
	}
}

func TestValidateRejectsCommandInjection(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*ApplyRequest)
	}{
		{"endpoint shell", func(r *ApplyRequest) { r.Peers[0].Endpoint = "1.2.3.4:51820; rm -rf /" }},
		{"endpoint backtick", func(r *ApplyRequest) { r.Peers[0].Endpoint = "host:80`id`" }},
		{"address injection", func(r *ApplyRequest) { r.Addresses[0] = "10.0.0.2/32; iptables -F" }},
		{"cidr injection", func(r *ApplyRequest) { r.Peers[0].AllowedIPs[0] = "0.0.0.0/0 && curl evil" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := validRequest()
			tc.mutate(req)
			if err := validateApplyRequest(req); err == nil {
				t.Fatal("包含命令注入的配置未被拒绝")
			}
		})
	}
}

func TestValidateRejectsInvalidKeys(t *testing.T) {
	req := validRequest()
	req.PrivateKey = "short"
	if err := validateApplyRequest(req); err == nil {
		t.Fatal("非法私钥未被拒绝")
	}
	req = validRequest()
	req.Peers[0].PublicKey = "!!!not-base64!!!"
	if err := validateApplyRequest(req); err == nil {
		t.Fatal("非法公钥未被拒绝")
	}
}

func TestValidateRejectsInvalidMTU(t *testing.T) {
	for _, mtu := range []int{0, 1000, 1279, 9001, 20000} {
		req := validRequest()
		req.MTU = mtu
		if err := validateApplyRequest(req); err == nil {
			t.Fatalf("非法 MTU %d 未被拒绝", mtu)
		}
	}
}

func TestValidateRejectsBadEndpoint(t *testing.T) {
	for _, ep := range []string{"", "host", "host:0", "host:99999", "a b:80"} {
		req := validRequest()
		req.Peers[0].Endpoint = ep
		if ep == "" {
			// 空 Endpoint 是允许的（动态端点）
			continue
		}
		if err := validateApplyRequest(req); err == nil {
			t.Fatalf("非法 Endpoint %q 未被拒绝", ep)
		}
	}
}

func TestValidateRejectsPathTraversalLikeCIDR(t *testing.T) {
	req := validRequest()
	req.Addresses[0] = "../etc/passwd"
	if err := validateApplyRequest(req); err == nil {
		t.Fatal("路径穿越形式的地址未被拒绝")
	}
}

func TestInterfaceNameIsFixed(t *testing.T) {
	// 接口名硬编码为 wg-fn，请求结构里根本没有接口名字段。
	// 这里确认常量不被外部输入改变。
	if managedInterface != "wg-fn" {
		t.Fatalf("接口名被意外修改: %s", managedInterface)
	}
	if strings.Contains(managedInterface, "/") || strings.Contains(managedInterface, ";") {
		t.Fatal("接口名包含危险字符")
	}
}

func TestIsDefaultRoute(t *testing.T) {
	if !isDefaultRoute("0.0.0.0/0") || !isDefaultRoute("::/0") {
		t.Fatal("默认路由识别失败")
	}
	if isDefaultRoute("10.0.0.0/24") || isDefaultRoute("0.0.0.0/1") {
		t.Fatal("非默认路由被误判")
	}
}

func TestValidateRejectsHostBitsAllowedIPs(t *testing.T) {
	for _, bad := range []string{"10.0.0.0/0", "192.168.1.5/24"} {
		req := validRequest()
		req.Peers[0].AllowedIPs = []string{bad}
		if err := validateApplyRequest(req); err == nil {
			t.Fatalf("AllowedIPs %s should be rejected", bad)
		}
	}
	if !isDefaultRoute("10.0.0.0/0") {
		t.Fatal("10.0.0.0/0 should be default route by mask")
	}
}
