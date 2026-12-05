package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
)

const version = "0.1.0"

type API struct {
	store       *Store
	logger      *Logger
	prefix      string
	staticDir   string
	helper      *helperClient
	csrfToken   string
	running     bool
}

func NewAPI(store *Store, logger *Logger, prefix, staticDir string, helper *helperClient) *API {
	tokenBytes := make([]byte, 24)
	_, _ = rand.Read(tokenBytes)
	return &API{
		store: store, logger: logger, prefix: prefix,
		staticDir: staticDir, helper: helper,
		csrfToken: hex.EncodeToString(tokenBytes),
	}
}

func (a *API) log(level, msg string, r *http.Request, fields map[string]any) {
	if fields == nil {
		fields = map[string]any{}
	}
	fields["method"] = r.Method
	fields["path"] = r.URL.Path
	if uid := r.Header.Get("X-Trim-Userid"); uid != "" {
		fields["uid"] = uid
	}
	a.logger.Log(level, msg, fields)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": code, "message": message})
}

// gatewayAuth 校验 fnOS 统一网关注入的身份头；模拟网关身份需管理员。
func gatewayAuth(r *http.Request) (string, bool) {
	uid := r.Header.Get("X-Trim-Userid")
	if uid == "" {
		return "", false
	}
	return uid, true
}

func isAdmin(r *http.Request) bool {
	v := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Trim-Isadmin")))
	return v == "true" || v == "1"
}

func (a *API) validCSRF(r *http.Request) bool {
	header := r.Header.Get("X-CSRF-Token")
	cookie := r.Header.Get("Cookie")
	inCookie := strings.Contains(cookie, "fnwg_csrf="+a.csrfToken)
	return (header != "" && header == a.csrfToken) || inCookie
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	apiPath := strings.TrimPrefix(path, a.prefix)
	if !strings.HasPrefix(path, a.prefix+"/api/") {
		a.serveStatic(w, r)
		return
	}

	uid, ok := gatewayAuth(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "UNAUTHORIZED", "缺少网关用户身份")
		return
	}
	_ = uid

	// 写操作需要管理员 + CSRF。
	if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodDelete {
		if !isAdmin(r) {
			writeErr(w, http.StatusForbidden, "FORBIDDEN", "需要管理员权限")
			return
		}
		if !a.validCSRF(r) {
			writeErr(w, http.StatusForbidden, "CSRF_FAILED", "CSRF 校验失败")
			return
		}
	}

	switch {
	case apiPath == "/api/v1/system" && r.Method == http.MethodGet:
		a.system(w, r)
	case apiPath == "/api/v1/status" && r.Method == http.MethodGet:
		a.status(w, r)
	case apiPath == "/api/v1/server" && r.Method == http.MethodGet:
		a.getServer(w, r)
	case apiPath == "/api/v1/server" && r.Method == http.MethodPut:
		a.updateServer(w, r)
	case apiPath == "/api/v1/server/start" && r.Method == http.MethodPost:
		a.startServer(w, r)
	case apiPath == "/api/v1/server/stop" && r.Method == http.MethodPost:
		a.stopServer(w, r)
	case apiPath == "/api/v1/clients" && r.Method == http.MethodGet:
		a.listClients(w, r)
	case apiPath == "/api/v1/clients" && r.Method == http.MethodPost:
		a.createClient(w, r)
	case strings.HasPrefix(apiPath, "/api/v1/clients/") && r.Method == http.MethodPut:
		a.updateClient(w, r, strings.TrimPrefix(apiPath, "/api/v1/clients/"))
	case strings.HasPrefix(apiPath, "/api/v1/clients/") && r.Method == http.MethodDelete:
		a.deleteClient(w, r, strings.TrimPrefix(apiPath, "/api/v1/clients/"))
	case strings.HasPrefix(apiPath, "/api/v1/clients/") && strings.HasSuffix(apiPath, "/config") && r.Method == http.MethodGet:
		a.downloadConfig(w, r, strings.TrimSuffix(strings.TrimPrefix(apiPath, "/api/v1/clients/"), "/config"))
	case apiPath == "/api/v1/diagnostics" && r.Method == http.MethodGet:
		a.diagnostics(w, r)
	default:
		writeErr(w, http.StatusNotFound, "NOT_FOUND", "接口不存在")
	}
}

func (a *API) serveStatic(w http.ResponseWriter, r *http.Request) {
	if a.staticDir == "" {
		http.NotFound(w, r)
		return
	}
	path := r.URL.Path
	rel := strings.TrimPrefix(path, a.prefix)
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" {
		rel = "index.html"
	}
	clean := filepath.Clean(rel)
	if strings.HasPrefix(clean, "..") || filepath.IsAbs(clean) {
		http.NotFound(w, r)
		return
	}
	full := filepath.Join(a.staticDir, clean)
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		// SPA 回退到 index.html。
		full = filepath.Join(a.staticDir, "index.html")
	}
	http.ServeFile(w, r, full)
}

func (a *API) system(w http.ResponseWriter, r *http.Request) {
	cfg, _ := a.store.LoadServerConfig()
	pub := ""
	if cfg != nil {
		if key, err := wgtypes.ParseKey(cfg.PrivateKey); err == nil {
			pub = key.PublicKey().String()
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version": version, "server_public_key": pub,
		"csrf_token": a.csrfToken, "gateway_prefix": a.prefix,
		"network_control": map[string]any{"available": a.helper.available(), "mode": "root-helper"},
	})
}

func (a *API) status(w http.ResponseWriter, r *http.Request) {
	st, err := a.helper.status()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "STATUS_FAILED", err.Error())
		return
	}
	cfg, _ := a.store.LoadServerConfig()
	pub := ""
	if cfg != nil {
		if key, err := wgtypes.ParseKey(cfg.PrivateKey); err == nil {
			pub = key.PublicKey().String()
		}
	}
	// 把内核 Peer 状态按公钥关联到客户端名称。
	clients, _ := a.store.LoadClients()
	nameByKey := map[string]string{}
	for _, c := range clients {
		nameByKey[c.PublicKey] = c.Name
	}
	peers := make([]map[string]any, 0, len(st.Peers))
	for _, p := range st.Peers {
		peers = append(peers, map[string]any{
			"public_key": p.PublicKey, "name": nameByKey[p.PublicKey],
			"allowed_ips": p.AllowedIPs, "has_handshake": p.HasHandshake,
			"last_handshake": p.LastHandshake,
			"transmit_bytes": p.TransmitBytes, "receive_bytes": p.ReceiveBytes,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"interface": st.Interface, "exists": st.Exists, "up": st.Up,
		"address": st.Address, "mtu": st.MTU, "public_key": pub,
		"listen_port": st.ListenPort, "kernel_module": st.KernelModule,
		"nat_enabled": st.NATEnabled, "nat_rule_active": st.NATRuleActive,
		"ip_forward_on": st.IPForwardOn,
		"peers": peers, "any_handshake": st.AnyHandshake,
		"total_transmit_bytes": st.TotalTransmit, "total_receive_bytes": st.TotalReceive,
	})
}

func (a *API) getServer(w http.ResponseWriter, r *http.Request) {
	cfg, _ := a.store.LoadServerConfig()
	if cfg == nil {
		writeErr(w, http.StatusInternalServerError, "CONFIG_MISSING", "服务端配置不存在")
		return
	}
	pub := ""
	if key, err := wgtypes.ParseKey(cfg.PrivateKey); err == nil {
		pub = key.PublicKey().String()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"public_key": pub, "listen_port": cfg.ListenPort, "address": cfg.Address,
		"mtu": cfg.MTU, "dns": cfg.DNS, "endpoint": cfg.Endpoint,
		"nat_enabled": cfg.NATEnabled, "nat_interface": cfg.NATInterface,
		"auto_start": cfg.AutoStart,
	})
}

func (a *API) updateServer(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_JSON", "请求体不是合法 JSON")
		return
	}
	cfg, _ := a.store.LoadServerConfig()
	if cfg == nil {
		writeErr(w, http.StatusInternalServerError, "CONFIG_MISSING", "服务端配置不存在")
		return
	}
	if v, ok := body["listen_port"]; ok {
		cfg.ListenPort = toInt(v)
	}
	if v, ok := body["address"]; ok {
		cfg.Address, _ = v.(string)
	}
	if v, ok := body["mtu"]; ok {
		cfg.MTU = toInt(v)
	}
	if v, ok := body["dns"].([]any); ok {
		cfg.DNS = []string{}
		for _, d := range v {
			if s, ok := d.(string); ok {
				cfg.DNS = append(cfg.DNS, s)
			}
		}
	}
	if v, ok := body["endpoint"]; ok {
		cfg.Endpoint, _ = v.(string)
	}
	if v, ok := body["nat_enabled"]; ok {
		cfg.NATEnabled, _ = v.(bool)
	}
	if v, ok := body["nat_interface"]; ok {
		cfg.NATInterface, _ = v.(string)
	}
	if v, ok := body["auto_start"]; ok {
		cfg.AutoStart, _ = v.(bool)
	}
	if v, ok := body["private_key"].(string); ok && v != "" {
		cfg.PrivateKey = v
	}
	if err := validateServerConfigInput(cfg); err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_CONFIG", err.Error())
		return
	}
	if err := a.store.SaveServerConfig(cfg); err != nil {
		writeErr(w, http.StatusInternalServerError, "SAVE_FAILED", err.Error())
		return
	}
	a.log("info", "更新服务端设置", r, nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) startServer(w http.ResponseWriter, r *http.Request) {
	cfg, _ := a.store.LoadServerConfig()
	clients, _ := a.store.LoadClients()
	if err := a.helper.start(cfg, clients); err != nil {
		writeErr(w, http.StatusBadRequest, "START_FAILED", err.Error())
		return
	}
	a.running = true
	a.log("info", "启动服务端", r, map[string]any{"port": cfg.ListenPort})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "服务端已启动"})
}

func (a *API) stopServer(w http.ResponseWriter, r *http.Request) {
	if err := a.helper.stop(); err != nil {
		writeErr(w, http.StatusInternalServerError, "STOP_FAILED", err.Error())
		return
	}
	a.running = false
	a.log("info", "停止服务端", r, nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "服务端已停止"})
}

func (a *API) listClients(w http.ResponseWriter, r *http.Request) {
	clients, err := a.store.LoadClients()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "LOAD_FAILED", err.Error())
		return
	}
	views := make([]ClientView, 0, len(clients))
	for _, c := range clients {
		views = append(views, c.View())
	}
	writeJSON(w, http.StatusOK, views)
}

func (a *API) createClient(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_JSON", "请求体不是合法 JSON")
		return
	}
	cfg, _ := a.store.LoadServerConfig()
	clients, _ := a.store.LoadClients()
	address, err := nextAddress(clients, cfg.Address)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "NO_ADDRESS", err.Error())
		return
	}
	if err := validateClientInput(body.Name, address); err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_NAME", err.Error())
		return
	}
	priv, err := wgtypes.GeneratePrivateKey()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "KEY_FAILED", err.Error())
		return
	}
	id, err := newID()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "ID_FAILED", err.Error())
		return
	}
	client := Client{
		ID: id, Name: strings.TrimSpace(body.Name),
		PrivateKey: priv.String(), PublicKey: priv.PublicKey().String(),
		// AllowedIPs 存的是服务端 Peer 视角的客户端隧道地址（内核据此把回程流量路由到该 Peer）。
		// 下发给客户端 .conf 里的 AllowedIPs（0.0.0.0/0）由 renderClientConfig 单独生成。
		Address: address, AllowedIPs: []string{address},
		Enabled: true, CreatedAt: nowRFC3339(),
	}
	clients = append(clients, client)
	if err := a.store.SaveClients(clients); err != nil {
		writeErr(w, http.StatusInternalServerError, "SAVE_FAILED", err.Error())
		return
	}
	// 若服务端正在运行，同步 Peer。
	if a.running {
		if err := a.helper.applyPeers(clients); err != nil {
			a.log("warn", "同步 Peer 失败", r, map[string]any{"error": err.Error()})
		}
	}
	a.log("info", "创建客户端", r, map[string]any{"client_id": id})
	writeJSON(w, http.StatusOK, client.View())
}

func (a *API) updateClient(w http.ResponseWriter, r *http.Request, id string) {
	if !validID(id) {
		writeErr(w, http.StatusBadRequest, "INVALID_ID", "客户端 ID 非法")
		return
	}
	id = strings.TrimSuffix(id, "/config")
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var body struct {
		Name    *string `json:"name"`
		Enabled *bool   `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_JSON", "请求体不是合法 JSON")
		return
	}
	clients, _ := a.store.LoadClients()
	found := false
	for i := range clients {
		if clients[i].ID == id {
			if body.Name != nil {
				if err := validateClientInput(*body.Name, clients[i].Address); err != nil {
					writeErr(w, http.StatusBadRequest, "INVALID_NAME", err.Error())
					return
				}
				clients[i].Name = strings.TrimSpace(*body.Name)
			}
			if body.Enabled != nil {
				clients[i].Enabled = *body.Enabled
			}
			found = true
			break
		}
	}
	if !found {
		writeErr(w, http.StatusNotFound, "NOT_FOUND", "客户端不存在")
		return
	}
	if err := a.store.SaveClients(clients); err != nil {
		writeErr(w, http.StatusInternalServerError, "SAVE_FAILED", err.Error())
		return
	}
	if a.running {
		if err := a.helper.applyPeers(clients); err != nil {
			a.log("warn", "同步 Peer 失败", r, map[string]any{"error": err.Error()})
		}
	}
	a.log("info", "更新客户端", r, map[string]any{"client_id": id})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) deleteClient(w http.ResponseWriter, r *http.Request, id string) {
	if !validID(id) {
		writeErr(w, http.StatusBadRequest, "INVALID_ID", "客户端 ID 非法")
		return
	}
	clients, _ := a.store.LoadClients()
	kept := clients[:0]
	found := false
	for _, c := range clients {
		if c.ID == id {
			found = true
			continue
		}
		kept = append(kept, c)
	}
	if !found {
		writeErr(w, http.StatusNotFound, "NOT_FOUND", "客户端不存在")
		return
	}
	if err := a.store.SaveClients(kept); err != nil {
		writeErr(w, http.StatusInternalServerError, "SAVE_FAILED", err.Error())
		return
	}
	if a.running {
		if err := a.helper.applyPeers(kept); err != nil {
			a.log("warn", "同步 Peer 失败", r, map[string]any{"error": err.Error()})
		}
	}
	a.log("info", "删除客户端", r, map[string]any{"client_id": id})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *API) downloadConfig(w http.ResponseWriter, r *http.Request, id string) {
	if !validID(id) {
		writeErr(w, http.StatusBadRequest, "INVALID_ID", "客户端 ID 非法")
		return
	}
	clients, _ := a.store.LoadClients()
	var target *Client
	for i := range clients {
		if clients[i].ID == id {
			target = &clients[i]
			break
		}
	}
	if target == nil {
		writeErr(w, http.StatusNotFound, "NOT_FOUND", "客户端不存在")
		return
	}
	cfg, _ := a.store.LoadServerConfig()
	text, err := renderClientConfig(cfg, target)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "RENDER_FAILED", err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%s.conf", safeFilename(target.Name)))
	_, _ = io.WriteString(w, text)
	a.log("info", "下载客户端配置", r, map[string]any{"client_id": id})
}

func safeFilename(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "client"
	}
	var b strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "client"
	}
	return b.String()
}

func (a *API) diagnostics(w http.ResponseWriter, r *http.Request) {
	st, err := a.helper.status()
	helperOK := err == nil
	checks := []map[string]any{
		{"name": "WireGuard 内核模块", "ok": helperOK && st.KernelModule},
		{"name": "网络控制 Helper", "ok": a.helper.available() && helperOK},
		{"name": "IP 转发", "ok": helperOK && st.IPForwardOn},
		{"name": "NAT 规则", "ok": helperOK && st.NATRuleActive},
	}
	writeJSON(w, http.StatusOK, map[string]any{"checks": checks})
}

func toInt(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		i, _ := strconv.Atoi(string(n))
		return i
	case string:
		i, _ := strconv.Atoi(n)
		return i
	}
	return 0
}

var _ = time.Second
