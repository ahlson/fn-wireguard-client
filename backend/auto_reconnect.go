package main

import (
	"context"
	"time"
)

// autoReconnectLoop 负责两项自动化，均由用户设置独立控制：
//   - 开机自动连接（auto_connect）：服务启动后自动连接上次使用的配置。
//   - 掉线自动恢复（auto_reconnect）：运行中每 interval 检查一次，隧道掉线则重连。
//
// Helper 晚启动/重启时不退出循环，每轮现查可用性；只记录配置 ID 与结果，不记录密钥。
func autoReconnectLoop(ctx context.Context, api *API, store *Store, logger *Logger, interval time.Duration) {
	if api == nil || api.helper == nil {
		return
	}
	select {
	case <-time.After(3 * time.Second):
	case <-ctx.Done():
		return
	}

	bootDone := false
	var prev *trafficSample
	failures := 0
	var nextTry time.Time

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			settings, err := store.Settings()
			if err != nil || settings.ActiveProfile == "" {
				continue
			}
			if !api.helper.available() {
				continue
			}
			if !bootDone {
				bootDone = true
				if settings.AutoConnect {
					connectActive(store, api, logger, "开机自动连接")
					prev = nil
					continue
				}
			}
			if !settings.AutoReconnect {
				continue
			}
			status, err := api.helper.status()
			if err != nil {
				logger.Warn("掉线检测：读取状态失败", map[string]any{"error": err.Error()})
				continue
			}
			if !tunnelDead(status, prev, now) {
				failures = 0
				prev = sampleTraffic(status)
				continue
			}
			if now.Before(nextTry) {
				continue
			}
			if status.Exists {
				_ = api.helper.disconnect()
			}
			if connectActive(store, api, logger, "掉线自动恢复") {
				failures = 0
				nextTry = time.Time{}
			} else {
				failures++
				nextTry = now.Add(reconnectBackoff(interval, failures))
			}
			prev = nil
		}
	}
}

// reconnectBackoff 连续失败间隔翻倍，上限 5 分钟。
func reconnectBackoff(interval time.Duration, failures int) time.Duration {
	delay := interval
	for i := 1; i < failures && delay < 5*time.Minute; i++ {
		delay *= 2
	}
	if delay > 5*time.Minute {
		delay = 5 * time.Minute
	}
	return delay
}

type trafficSample struct{ tx, rx int64 }

func sampleTraffic(status *helperStatus) *trafficSample {
	return &trafficSample{tx: status.TotalTransmit, rx: status.TotalReceive}
}

// tunnelDead 判断隧道是否已死：
//   - 接口不存在/未启用：死。
//   - 任一 Peer 握手新鲜（≤3 分钟）：活。
//   - 配了 PersistentKeepalive 的 Peer 握手过期：死。
//   - 无 keepalive 的 Peer 空闲时本就不握手；只有发送增长、接收不增长
//     且握手过期，才判死，避免空闲隧道被反复拆掉。
func tunnelDead(status *helperStatus, prev *trafficSample, now time.Time) bool {
	if !status.Exists || !status.Up {
		return true
	}
	if handshakeFresh(status, now) {
		return false
	}
	for _, peer := range status.Peers {
		if peer.PersistentKeepalive > 0 {
			return true
		}
	}
	if prev != nil && status.TotalTransmit > prev.tx && status.TotalReceive <= prev.rx {
		return true
	}
	return false
}

// connectActive 幂等地应用当前活动配置，返回是否成功。
func connectActive(store *Store, api *API, logger *Logger, reason string) bool {
	settings, err := store.Settings()
	if err != nil || settings.ActiveProfile == "" {
		return false
	}
	profile, err := store.Get(settings.ActiveProfile)
	if err != nil || profile == nil {
		return false
	}
	if err := api.helper.apply(profile); err != nil {
		logger.Warn(reason+"：连接失败", map[string]any{"profile_id": profile.ID, "error": err.Error()})
		return false
	}
	logger.Info(reason+"：已连接", map[string]any{"profile_id": profile.ID})
	return true
}

const handshakeStaleAfter = 3 * time.Minute

// handshakeFresh 判断任一 Peer 的最新握手是否在 handshakeStaleAfter 内。
func handshakeFresh(status *helperStatus, now time.Time) bool {
	for _, peer := range status.Peers {
		if !peer.HasHandshake || peer.LastHandshake == "" {
			continue
		}
		t, err := time.Parse(time.RFC3339, peer.LastHandshake)
		if err == nil && now.Sub(t) <= handshakeStaleAfter {
			return true
		}
	}
	return false
}

// latestHandshake 返回所有 Peer 中最新的握手时间（RFC3339），无则空串。
func latestHandshake(status *helperStatus) string {
	latest := ""
	var latestT time.Time
	for _, peer := range status.Peers {
		if !peer.HasHandshake || peer.LastHandshake == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339, peer.LastHandshake); err == nil && t.After(latestT) {
			latest, latestT = peer.LastHandshake, t
		}
	}
	return latest
}
