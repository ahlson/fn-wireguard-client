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

func TestTunnelDead(t *testing.T) {
	now := time.Date(2026, 12, 31, 8, 22, 0, 0, time.UTC)
	mk := func(keepalive int, age time.Duration, tx, rx int64) *helperStatus {
		return &helperStatus{Exists: true, Up: true, TotalTransmit: tx, TotalReceive: rx,
			Peers: []helperPeerRuntime{{HasHandshake: true, PersistentKeepalive: keepalive,
				LastHandshake: now.Add(-age).Format(time.RFC3339)}}}
	}
	// 无 keepalive 空闲：握手过期但无流量增长，不判死（防反复拆隧道）。
	if tunnelDead(mk(0, 4*time.Hour, 100, 100), &trafficSample{tx: 100, rx: 100}, now) {
		t.Fatal("idle no-keepalive tunnel should be alive")
	}
	// 无 keepalive 但发送增长、接收不增长：判死。
	if !tunnelDead(mk(0, 4*time.Hour, 200, 100), &trafficSample{tx: 100, rx: 100}, now) {
		t.Fatal("tx growing rx flat should be dead")
	}
	// 有 keepalive 握手过期：判死。
	if !tunnelDead(mk(25, 4*time.Minute, 100, 100), nil, now) {
		t.Fatal("keepalive stale handshake should be dead")
	}
	// 握手新鲜：活。
	if tunnelDead(mk(25, time.Minute, 100, 100), nil, now) {
		t.Fatal("fresh handshake should be alive")
	}
	if !tunnelDead(&helperStatus{Exists: false}, nil, now) {
		t.Fatal("missing interface should be dead")
	}
}

func TestReconnectBackoff(t *testing.T) {
	if reconnectBackoff(30*time.Second, 1) != 30*time.Second ||
		reconnectBackoff(30*time.Second, 2) != time.Minute ||
		reconnectBackoff(30*time.Second, 10) != 5*time.Minute {
		t.Fatal("backoff wrong")
	}
}

func TestLatestHandshake(t *testing.T) {
	now := time.Date(2026, 12, 31, 8, 22, 0, 0, time.UTC)
	s := &helperStatus{Peers: []helperPeerRuntime{
		{HasHandshake: true, LastHandshake: now.Add(-time.Hour).Format(time.RFC3339)},
		{HasHandshake: true, LastHandshake: now.Add(-time.Minute).Format(time.RFC3339)},
	}}
	if latestHandshake(s) != now.Add(-time.Minute).Format(time.RFC3339) {
		t.Fatal("latest handshake not picked")
	}
}
