package main

import (
	"testing"
	"time"
)

func TestHandshakeFresh(t *testing.T) {
	now := time.Date(2026, 12, 31, 8, 22, 0, 0, time.UTC)
	mk := func(age time.Duration) *helperStatus {
		return &helperStatus{Peers: []helperPeerRuntime{{HasHandshake: true, LastHandshake: now.Add(-age).Format(time.RFC3339)}}}
	}
	if !handshakeFresh(mk(time.Minute), now) {
		t.Fatal("1 分钟前握手应判健康")
	}
	if handshakeFresh(mk(4*time.Hour), now) {
		t.Fatal("4 小时前握手应判掉线")
	}
	if handshakeFresh(&helperStatus{AnyHandshake: true}, now) {
		t.Fatal("无 Peer 握手时间应判掉线")
	}
}
