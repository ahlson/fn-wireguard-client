package main

import (
	"context"
	"time"
)

// autoReconnectLoop 负责两项自动化，均由用户设置独立控制：
//   - 开机自动连接（auto_connect）：服务启动后自动连接上次使用的配置。
//   - 掉线自动恢复（auto_reconnect）：运行中每 interval 检查一次，隧道掉线则重连。
//
// 两项都只在 Network Control Helper 可用时生效；只记录配置 ID 与结果，不记录密钥。
func autoReconnectLoop(ctx context.Context, api *API, store *Store, logger *Logger, interval time.Duration) {
	if api == nil || api.helper == nil || !api.networkOK {
		return
	}
	// 延迟启动，避免与 Helper 初始化竞争。
	select {
	case <-time.After(3 * time.Second):
	case <-ctx.Done():
		return
	}

	// 开机自动连接：只做一次；即使关闭掉线恢复也生效。
	if settings, err := store.Settings(); err == nil && settings.AutoConnect && settings.ActiveProfile != "" {
		connectActive(store, api, logger, "开机自动连接")
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			settings, err := store.Settings()
			if err != nil || !settings.AutoReconnect || settings.ActiveProfile == "" {
				continue
			}
			// 接口存在、已启用且已握手，认为隧道健康，不打扰。
			status, err := api.helper.status()
			if err != nil {
				logger.Warn("掉线检测：读取状态失败", map[string]any{"error": err.Error()})
				continue
			}
			if status.Exists && status.Up && handshakeFresh(status, time.Now()) {
				continue
			}
			// 握手过期（>3 分钟）或接口异常：先断开再重连，强制重新握手。
			if status.Exists {
				_ = api.helper.disconnect()
			}
			connectActive(store, api, logger, "掉线自动恢复")
		}
	}
}

// connectActive 幂等地应用当前活动配置。
func connectActive(store *Store, api *API, logger *Logger, reason string) {
	settings, err := store.Settings()
	if err != nil || settings.ActiveProfile == "" {
		return
	}
	profile, err := store.Get(settings.ActiveProfile)
	if err != nil || profile == nil {
		return
	}
	if err := api.helper.apply(profile); err != nil {
		logger.Warn(reason+"：连接失败", map[string]any{"profile_id": profile.ID, "error": err.Error()})
		return
	}
	logger.Info(reason+"：已连接", map[string]any{"profile_id": profile.ID})
}

// handshakeStaleAfter 最新握手超过此时长即判定掉线，触发断开重连。
const handshakeStaleAfter = 3 * time.Minute

// handshakeFresh 判断任一 Peer 的最新握手是否在 handshakeStaleAfter 内。
// 只看 AnyHandshake 不够：握手过一次后该标志永远为 true，隧道死了也测不出来。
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
