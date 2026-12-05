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
	"syscall"
	"time"
)

// 服务端 root Helper：
//   - 只监听 Unix Socket，不监听任何 TCP 端口
//   - Socket 权限 0660 root:应用组
//   - 只接受预定义 RPC，接口名固定 wg-srv
//   - 所有参数独立校验，不执行任何外部传入的命令
func main() {
	socket := flag.String("socket", "", "Helper Unix Socket 路径（必填）")
	dataDir := flag.String("data-dir", "", "应用数据目录（必填）")
	gid := flag.Int("gid", -1, "Socket 所属组 GID")
	flag.Parse()

	if *socket == "" || *dataDir == "" {
		log.Fatal("helper: -socket 和 -data-dir 为必填参数")
	}
	if err := os.MkdirAll(*dataDir, 0o700); err != nil {
		log.Fatalf("helper: 创建数据目录失败: %v", err)
	}

	manager := newNetworkManager(*dataDir)
	handler := newRPCHandler(manager)

	_ = os.Remove(*socket)
	listener, err := net.Listen("unix", *socket)
	if err != nil {
		log.Fatalf("helper: 监听 Socket 失败: %v", err)
	}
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
		log.Printf("helper: 收到停止信号，清理 wg-srv 与本应用 NAT 规则")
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

	mux.HandleFunc("/rpc/start", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "仅支持 POST")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		var body struct {
			Server ServerConfigRequest `json:"server"`
			Peers  ApplyPeersRequest   `json:"peers"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_JSON", "请求体不是合法 JSON")
			return
		}
		if err := manager.start(&body.Server, &body.Peers); err != nil {
			writeError(w, http.StatusBadRequest, "START_FAILED", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, OkResponse{OK: true, Message: "服务端已启动 " + managedInterface})
	})

	mux.HandleFunc("/rpc/peers", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "仅支持 POST")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		var req ApplyPeersRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeError(w, http.StatusBadRequest, "INVALID_JSON", "请求体不是合法 JSON")
			return
		}
		if err := manager.applyPeers(&req); err != nil {
			writeError(w, http.StatusBadRequest, "PEERS_FAILED", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, OkResponse{OK: true, Message: "客户端列表已更新"})
	})

	mux.HandleFunc("/rpc/stop", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "仅支持 POST")
			return
		}
		if err := manager.teardown(); err != nil {
			writeError(w, http.StatusInternalServerError, "STOP_FAILED", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, OkResponse{OK: true, Message: "服务端已停止"})
	})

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
