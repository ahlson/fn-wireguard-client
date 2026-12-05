package main

import (
	"context"
	"time"
)

// autoReconnectLoop 实现"开机自动连接"和"连接失败自动恢复"。
// 语义：
//   - 服务启动后延迟 startDelay 再开始，避免与 Helper 启动竞争。
//   - 每 interval 检查一次：仅当 auto_connect 开启且存在活动配置时行动。
//   - 若接口不存在或无握手，则重新 apply 活动配置（幂等，Helper 会先清理再重建）。
//   - 不记录私钥等敏感信息，只记录配置 ID 与结果。
func autoReconnectLoop(ctx context.Context, api *API, store *Store, logger *Logger, interval time.Duration) {
	if api == nil || api.helper == nil || !api.networkOK {
		return
	}
	startDelay := 3 * time.Second
	select {
	case <-time.After(startDelay):
	case <-ctx.Done():
		return
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			reconcile(api, store, logger)
		}
	}
}

func reconcile(api *API, store *Store, logger *Logger) {
	settings, err := store.Settings()
	if err != nil || !settings.AutoConnect || settings.ActiveProfile == "" {
		return
	}
	profile, err := store.Get(settings.ActiveProfile)
	if err != nil || profile == nil {
		return
	}
	status, err := api.helper.status()
	if err != nil {
		logger.Warn("自动恢复：读取状态失败", map[string]any{"error": err.Error()})
		return
	}
	// 接口存在且已握手，认为连接健康，不打扰。
	if status.Exists && status.Up && status.AnyHandshake {
		return
	}
	// 否则尝试重连。
	if err := api.helper.apply(profile); err != nil {
		logger.Warn("自动恢复：重连失败", map[string]any{"profile_id": profile.ID, "error": err.Error()})
		return
	}
	logger.Info("自动恢复：已重连", map[string]any{"profile_id": profile.ID})
}
