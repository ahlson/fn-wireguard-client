package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

const helperVersion = "0.1.0"

// Helper 是一个以 root 运行的、权限受限的网络操作代理。
// 安全约束：
//   - 只监听 Unix Socket，不监听任何 TCP 端口
//   - Socket 权限 0660，属主 root:fnwg_client（由启动脚本设置 group）
//   - 只接受预定义 RPC 路径，不提供任意命令或任意文件读写
//   - 所有参数在 validate.go 中独立严格校验
//   - 接口名固定 wg-fn，不接受外部输入
func main() {
	socket := flag.String("socket", "", "Helper Unix Socket 路径（必填）")
	dataDir := flag.String("data-dir", "", "应用数据目录（必填）")
	gid := flag.Int("gid", -1, "Socket 所属组 GID（fnwg_client）")
	flag.Parse()

	if *socket == "" || *dataDir == "" {
		log.Fatal("helper: -socket 和 -data-dir 为必填参数")
	}
	if err := os.MkdirAll(*dataDir, 0o700); err != nil {
		log.Fatalf("helper: 创建数据目录失败: %v", err)
	}

	manager := newNetworkManager(*dataDir)
	handler := newRPCHandler(manager)

	if err := os.Remove(*socket); err != nil && !os.IsNotExist(err) {
		log.Printf("helper: 清理旧 Socket 失败: %v", err)
	}
	listener, err := net.Listen("unix", *socket)
	if err != nil {
		log.Fatalf("helper: 监听 Socket 失败: %v", err)
	}
	// 0660：只有 root 和指定组（fnwg_client）可以连接。
	if err := os.Chmod(*socket, 0o660); err != nil {
		log.Fatalf("helper: 设置 Socket 权限失败: %v", err)
	}
	if *gid >= 0 {
		if err := os.Chown(*socket, os.Geteuid(), *gid); err != nil {
			log.Fatalf("helper: 设置 Socket 属组失败: %v", err)
		}
	}

	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-signals
		log.Printf("helper: 收到停止信号，清理本应用接口与路由")
		// 停止时断开隧道：只清理本应用创建的接口和路由。
		if err := manager.teardown(); err != nil {
			log.Printf("helper: 停止清理失败: %v", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
		_ = os.Remove(*socket)
	}()

	log.Printf("helper: 已就绪 socket=%s gid=%d", *socket, *gid)
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("helper: 服务异常退出: %v", err)
	}
}

func newRPCHandler(manager *networkManager) http.Handler {
	mux := http.NewServeMux()

	// apply：应用配置（连接）。
	mux.HandleFunc("/rpc/apply", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "仅支持 POST")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		var req ApplyRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_JSON", "请求体不是合法 JSON")
			return
		}
		if err := manager.apply(&req); err != nil {
			writeError(w, http.StatusBadRequest, "APPLY_FAILED", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, OkResponse{OK: true, Message: "已连接 " + managedInterface})
	})

	// disconnect：断开并清理本应用接口与路由。
	mux.HandleFunc("/rpc/disconnect", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "仅支持 POST")
			return
		}
		if err := manager.teardown(); err != nil {
			writeError(w, http.StatusInternalServerError, "DISCONNECT_FAILED", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, OkResponse{OK: true, Message: "已断开"})
	})

	// status：只读状态。
	mux.HandleFunc("/rpc/status", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "仅支持 GET")
			return
		}
		status, err := manager.status()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "STATUS_FAILED", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, status)
	})

	// ping：健康检查。
	mux.HandleFunc("/rpc/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok": true, "helper_version": helperVersion,
			"interface": managedInterface, "kernel_module": kernelModuleLoaded(),
		})
	})

	return mux
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, ErrorResponse{Code: code, Message: message})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// unused guard（保持 filepath 引用，便于将来扩展状态文件路径）。
var _ = filepath.Join
