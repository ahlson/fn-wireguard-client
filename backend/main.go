package main

import (
	"context"
	"flag"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

const version = "0.1.0"

func main() {
	socket := flag.String("socket", envOr("FNWG_SOCKET", filepath.Join(envOr("TRIM_APPDEST", "."), "app.sock")), "Unix Socket 路径")
	dataDir := flag.String("data-dir", envOr("FNWG_DATA_DIR", filepath.Join(envOr("TRIM_PKGVAR", "./data"))), "应用数据目录")
	staticDir := flag.String("static-dir", envOr("FNWG_STATIC_DIR", filepath.Join(envOr("TRIM_APPDEST", "."), "ui")), "前端静态目录")
	prefix := flag.String("prefix", envOr("GATEWAY_PREFIX", "/app/fn-wireguard-client"), "统一网关前缀")
	devListen := flag.String("dev-listen", "", "本地开发 TCP 监听地址，仅用于开发")
	flag.Parse()

	store, err := NewStore(*dataDir)
	if err != nil {
		panic(err)
	}
	logger, err := NewLogger(filepath.Join(*dataDir, "logs"))
	if err != nil {
		panic(err)
	}
	api := NewAPI(store, logger, *prefix, version, *staticDir, *dataDir)
	logger.Info("service started", map[string]any{"version": version, "data_dir": *dataDir})

	server := &http.Server{
		Handler:           api,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	if *devListen != "" {
		go func() {
			logger.Info("dev listener started", map[string]any{"addr": *devListen})
			if err := http.ListenAndServe(*devListen, api); err != nil {
				logger.Error("dev listener failed", map[string]any{"error": err.Error()})
			}
		}()
	}

	if err := os.Remove(*socket); err != nil && !os.IsNotExist(err) {
		logger.Warn("cannot remove stale socket", map[string]any{"error": err.Error()})
	}
	listener, err := net.Listen("unix", *socket)
	if err != nil {
		logger.Error("cannot listen unix socket", map[string]any{"error": err.Error()})
		panic(err)
	}
	if err := os.Chmod(*socket, 0o660); err != nil {
		logger.Warn("cannot set socket mode", map[string]any{"error": err.Error()})
	}

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			logger.Error("server stopped", map[string]any{"error": err.Error()})
		}
	}()

	<-signals
	logger.Info("service stopping", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	server.Shutdown(ctx)
	os.Remove(*socket)
	logger.Close()
}
