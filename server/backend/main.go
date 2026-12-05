package main

import (
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func main() {
	socket := flag.String("socket", "", "网关 Unix Socket 路径（必填）")
	dataDir := flag.String("data-dir", "", "应用数据目录（必填）")
	staticDir := flag.String("static-dir", "", "前端静态目录")
	prefix := flag.String("prefix", "/app/fn-wireguard-server", "网关前缀")
	helperSocket := flag.String("helper-socket", "", "root Helper Unix Socket 路径")
	flag.Parse()

	if *socket == "" || *dataDir == "" {
		log.Fatal("server: -socket 和 -data-dir 为必填参数")
	}

	store, err := NewStore(*dataDir)
	if err != nil {
		log.Fatalf("server: 初始化存储失败: %v", err)
	}
	logger := NewLogger(filepath.Join(*dataDir, "logs"))
	defer logger.Close()

	helper := newHelperClient(*helperSocket)
	api := NewAPI(store, logger, *prefix, *staticDir, helper)

	// 开机自动启动：若用户开启 auto_start，等待 Helper 就绪后恢复服务端。
	cfg, _ := store.LoadServerConfig()
	if cfg != nil && cfg.AutoStart && helper.available() {
		clients, _ := store.LoadClients()
		if err := helper.start(cfg, clients); err != nil {
			logger.Log("warn", "开机自动启动失败", map[string]any{"error": err.Error()})
		} else {
			api.running = true
			logger.Log("info", "开机自动启动成功", nil)
		}
	}

	_ = os.Remove(*socket)
	listener, err := net.Listen("unix", *socket)
	if err != nil {
		log.Fatalf("server: 监听 Socket 失败: %v", err)
	}
	if err := os.Chmod(*socket, 0o660); err != nil {
		log.Fatalf("server: 设置 Socket 权限失败: %v", err)
	}
	// 网关以包用户身份访问，设置属组。
	if gid := os.Getgid(); gid >= 0 {
		_ = os.Chown(*socket, os.Geteuid(), gid)
	}

	httpServer := &http.Server{
		Handler:           api,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	logger.Log("info", "Web 后端已就绪", map[string]any{"socket": *socket})
	if err := httpServer.Serve(listener); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server: 服务异常退出: %v", err)
	}
}
