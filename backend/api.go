package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const maxRequestBody = 1 << 20 // 1 MiB

var secretLikeRE = regexp.MustCompile(`[A-Za-z0-9+/]{43}=|[A-Za-z0-9_-]{32,}`)

// API 承载管理接口。所有修改请求都必须来自统一网关，且带管理员身份与 CSRF Token。
type API struct {
	store     *Store
	logger    *Logger
	prefix    string
	version   string
	staticDir string
	dataDir   string
}

func NewAPI(store *Store, logger *Logger, prefix, version, staticDir, dataDir string) *API {
	absolute, err := filepath.Abs(staticDir)
	if err != nil {
		absolute = staticDir
	}
	return &API{store: store, logger: logger, prefix: prefix, version: version, staticDir: absolute, dataDir: dataDir}
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if a.prefix != "" && strings.HasPrefix(path, a.prefix) {
		path = strings.TrimPrefix(path, a.prefix)
		if path == "" {
			path = "/"
		}
	}
	clone := r.Clone(r.Context())
	urlCopy := *r.URL
	urlCopy.Path = path
	clone.URL = &urlCopy

	if !strings.HasPrefix(path, "/api/") {
		a.serveStatic(w, clone, path)
		return
	}

	uid := r.Header.Get("X-Trim-Userid")
	if uid == "" {
		a.log("warn", "拒绝未认证请求", r, map[string]any{"path": path})
		writeJSON(w, http.StatusUnauthorized, map[string]any{"code": "UNAUTHENTICATED", "message": "缺少网关用户身份"})
		return
	}

	mutation := r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions
	if mutation {
		if r.Header.Get("X-Trim-Isadmin") != "true" {
			a.log("warn", "拒绝非管理员修改", r, map[string]any{"path": path, "uid": uid})
			writeJSON(w, http.StatusForbidden, map[string]any{"code": "ADMIN_REQUIRED", "message": "此操作需要管理员身份"})
			return
		}
		cookie, err := r.Cookie("fnwg_csrf")
		if err != nil || len(cookie.Value) < 32 || cookie.Value != r.Header.Get("X-CSRF-Token") {
			writeJSON(w, http.StatusForbidden, map[string]any{"code": "CSRF_INVALID", "message": "CSRF Token 无效"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
	}

	a.route(w, clone, path, uid)
}

func (a *API) route(w http.ResponseWriter, r *http.Request, path, uid string) {
	switch {
	case path == "/api/v1/system" && r.Method == http.MethodGet:
		a.handleSystem(w, r)
	case path == "/api/v1/status" && r.Method == http.MethodGet:
		a.handleStatus(w, r)
	case path == "/api/v1/connect" && r.Method == http.MethodPost,
		path == "/api/v1/disconnect" && r.Method == http.MethodPost,
		path == "/api/v1/reconnect" && r.Method == http.MethodPost:
		a.log("warn", "网络控制请求被拒绝", r, map[string]any{"path": path, "uid": uid})
		networkUnavailable(w)
	case path == "/api/v1/profiles" && r.Method == http.MethodGet:
		a.handleListProfiles(w)
	case path == "/api/v1/profiles" && r.Method == http.MethodPost:
		a.handleCreateProfile(w, r, uid)
	case path == "/api/v1/profiles/import" && r.Method == http.MethodPost:
		a.handleImportProfile(w, r, uid)
	case strings.HasPrefix(path, "/api/v1/profiles/"):
		a.handleProfileByID(w, r, strings.TrimPrefix(path, "/api/v1/profiles/"), uid)
	case path == "/api/v1/peers" && r.Method == http.MethodGet:
		a.handlePeers(w)
	case path == "/api/v1/metrics" && r.Method == http.MethodGet:
		a.handleMetrics(w)
	case path == "/api/v1/routes" && r.Method == http.MethodGet:
		a.handleRoutes(w)
	case path == "/api/v1/logs" && r.Method == http.MethodGet:
		a.handleLogs(w)
	case path == "/api/v1/settings" && r.Method == http.MethodGet:
		a.handleGetSettings(w)
	case path == "/api/v1/settings" && r.Method == http.MethodPut:
		a.handlePutSettings(w, r, uid)
	case path == "/api/v1/diagnostics" && r.Method == http.MethodPost:
		a.handleDiagnostics(w, r, uid)
	default:
		writeJSON(w, http.StatusNotFound, map[string]any{"code": "NOT_FOUND", "message": "接口不存在"})
	}
}

func (a *API) handleSystem(w http.ResponseWriter, r *http.Request) {
	token := a.ensureCSRF(w, r)
	writeJSON(w, http.StatusOK, map[string]any{
		"appname":         "fn-wireguard-client",
		"version":         a.version,
		"platform":        "x86_64",
		"interface":       "wg-fn",
		"gateway_prefix":  a.prefix,
		"csrf_token":      token,
		"network_control": networkControlInfo(),
	})
}

func (a *API) handleStatus(w http.ResponseWriter, r *http.Request) {
	settings, err := a.store.Settings()
	if err != nil {
		writeError(w, err)
		return
	}
	reason := "网络控制未启用：官方 FPK 权限模型未提供受支持的宿主网络接口管理能力"
	status := map[string]any{
		"interface":       "wg-fn",
		"route_mode":      settings.RouteMode,
		"network_control": networkControlInfo(),
		"states": map[string]any{
			"interface_created": stateInfo("接口已创建", reason),
			"peer_handshake":    stateInfo("Peer 已握手", reason),
			"traffic_ok":        stateInfo("流量正常", reason),
			"route_reachable":   stateInfo("路由可达", reason),
		},
		"active_profile": nil,
	}
	if settings.ActiveProfile != "" {
		if p, err := a.store.Get(settings.ActiveProfile); err == nil {
			view := p.PublicView()
			status["active_profile"] = map[string]any{
				"id": view.ID, "name": view.Name, "endpoint": firstEndpoint(view),
			}
		}
	}
	writeJSON(w, http.StatusOK, status)
}

func (a *API) handleListProfiles(w http.ResponseWriter) {
	profiles, err := a.store.List()
	if err != nil {
		writeError(w, err)
		return
	}
	views := make([]Profile, 0, len(profiles))
	for i := range profiles {
		views = append(views, profiles[i].PublicView())
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": views})
}

func (a *API) handleCreateProfile(w http.ResponseWriter, r *http.Request, uid string) {
	var p Profile
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "INVALID_JSON", "message": "请求体不是合法 JSON"})
		return
	}
	p.ID = ""
	p.Interface = "wg-fn"
	p.CreatedAt = ""
	p.UpdatedAt = ""
	if err := p.Validate(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "INVALID_PROFILE", "message": err.Error()})
		return
	}
	if p.Name == "" {
		p.Name = "未命名配置"
	}
	if err := a.store.Save(&p); err != nil {
		writeError(w, err)
		return
	}
	a.log("info", "创建配置", r, map[string]any{"uid": uid, "profile_id": p.ID})
	writeJSON(w, http.StatusCreated, p.PublicView())
}

func (a *API) handleImportProfile(w http.ResponseWriter, r *http.Request, uid string) {
	var body struct {
		Name    string `json:"name"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "INVALID_JSON", "message": "请求体不是合法 JSON"})
		return
	}
	if len(body.Content) > maxRequestBody/2 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "TOO_LARGE", "message": "配置内容过大"})
		return
	}
	p, err := ParseWireGuardConf(body.Content)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "INVALID_CONFIG", "message": err.Error()})
		return
	}
	if body.Name != "" {
		p.Name = body.Name
	} else {
		p.Name = "导入配置"
	}
	if err := a.store.Save(p); err != nil {
		writeError(w, err)
		return
	}
	a.log("info", "导入配置", r, map[string]any{"uid": uid, "profile_id": p.ID})
	writeJSON(w, http.StatusCreated, p.PublicView())
}

func (a *API) handleProfileByID(w http.ResponseWriter, r *http.Request, id, uid string) {
	if !a.store.validID(id) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "INVALID_ID", "message": "配置 ID 格式错误"})
		return
	}
	switch r.Method {
	case http.MethodGet:
		p, err := a.store.Get(id)
		if errors.Is(err, errNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]any{"code": "NOT_FOUND", "message": "配置不存在"})
			return
		}
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, p.PublicView())
	case http.MethodPut:
		a.handleUpdateProfile(w, r, id, uid)
	case http.MethodDelete:
		if err := a.store.Delete(id); err != nil {
			writeError(w, err)
			return
		}
		settings, _ := a.store.Settings()
		if settings.ActiveProfile == id {
			settings.ActiveProfile = ""
			a.store.SaveSettings(settings)
		}
		a.log("info", "删除配置", r, map[string]any{"uid": uid, "profile_id": id})
		writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"code": "METHOD_NOT_ALLOWED"})
	}
}

func (a *API) handleUpdateProfile(w http.ResponseWriter, r *http.Request, id, uid string) {
	old, err := a.store.Get(id)
	if errors.Is(err, errNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]any{"code": "NOT_FOUND", "message": "配置不存在"})
		return
	}
	if err != nil {
		writeError(w, err)
		return
	}
	var incoming Profile
	if err := json.NewDecoder(r.Body).Decode(&incoming); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "INVALID_JSON", "message": "请求体不是合法 JSON"})
		return
	}
	// 空私钥表示保留原私钥；私钥永远不会通过 GET 返回给前端。
	if incoming.PrivateKey == "" {
		incoming.PrivateKey = old.PrivateKey
	}
	if incoming.Name == "" {
		incoming.Name = old.Name
	}
	if len(incoming.Addresses) == 0 {
		incoming.Addresses = old.Addresses
	}
	if incoming.DNS == nil {
		incoming.DNS = old.DNS
	}
	if incoming.MTU == 0 {
		incoming.MTU = old.MTU
	}
	if len(incoming.Peers) == 0 {
		incoming.Peers = old.Peers
	}
	if incoming.Interface == "" {
		incoming.Interface = old.Interface
	}
	incoming.ID = old.ID
	incoming.CreatedAt = old.CreatedAt
	incoming.UpdatedAt = ""
	if err := incoming.Validate(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "INVALID_PROFILE", "message": err.Error()})
		return
	}
	if err := a.store.Save(&incoming); err != nil {
		writeError(w, err)
		return
	}
	a.log("info", "更新配置", r, map[string]any{"uid": uid, "profile_id": id})
	writeJSON(w, http.StatusOK, incoming.PublicView())
}

func (a *API) activeProfile() (*Profile, error) {
	settings, err := a.store.Settings()
	if err != nil {
		return nil, err
	}
	if settings.ActiveProfile != "" {
		return a.store.Get(settings.ActiveProfile)
	}
	profiles, err := a.store.List()
	if err != nil {
		return nil, err
	}
	if len(profiles) == 0 {
		return nil, nil
	}
	return &profiles[0], nil
}

func (a *API) handlePeers(w http.ResponseWriter) {
	p, err := a.activeProfile()
	if err != nil {
		writeError(w, err)
		return
	}
	items := []map[string]any{}
	if p != nil {
		view := p.PublicView()
		for i, peer := range view.Peers {
			items = append(items, map[string]any{
				"index": i + 1, "profile_id": view.ID, "public_key": peer.PublicKey,
				"fingerprint": peer.PublicKeyFingerprint, "endpoint": peer.Endpoint,
				"allowed_ips": peer.AllowedIPs, "persistent_keepalive": peer.PersistentKeepalive,
				"preshared_key_set": peer.PresharedKeySet, "last_handshake": nil,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "runtime_available": false})
}

func (a *API) handleMetrics(w http.ResponseWriter) {
	writeJSON(w, http.StatusOK, map[string]any{
		"available": false, "interface": "wg-fn", "rx_bytes": 0, "tx_bytes": 0,
		"last_handshake": nil, "reason": "网络控制未启用，无法读取真实运行时数据",
	})
}

func (a *API) handleRoutes(w http.ResponseWriter) {
	settings, err := a.store.Settings()
	if err != nil {
		writeError(w, err)
		return
	}
	items := []map[string]any{}
	if p, err := a.activeProfile(); err == nil && p != nil {
		for i, peer := range p.Peers {
			for _, cidr := range peer.AllowedIPs {
				items = append(items, map[string]any{
					"profile_id": p.ID, "peer": i + 1, "cidr": cidr,
					"mode": settings.RouteMode, "applied": false,
				})
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "applied": false, "reason": "仅为配置期望值，未写入系统路由表"})
}

func (a *API) handleLogs(w http.ResponseWriter) {
	data, err := os.ReadFile(a.logger.path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		writeError(w, err)
		return
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > 200 {
		lines = lines[len(lines)-200:]
	}
	safe := make([]string, 0, len(lines))
	for _, line := range lines {
		safe = append(safe, secretLikeRE.ReplaceAllString(line, "[REDACTED]"))
	}
	writeJSON(w, http.StatusOK, map[string]any{"lines": safe, "redacted": true})
}

func (a *API) handleGetSettings(w http.ResponseWriter) {
	settings, err := a.store.Settings()
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"settings": settings, "network_control": networkControlInfo(),
	})
}

func (a *API) handlePutSettings(w http.ResponseWriter, r *http.Request, uid string) {
	var settings Settings
	if err := json.NewDecoder(r.Body).Decode(&settings); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "INVALID_JSON", "message": "请求体不是合法 JSON"})
		return
	}
	if err := a.store.SaveSettings(settings); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "INVALID_SETTINGS", "message": err.Error()})
		return
	}
	a.log("info", "更新设置", r, map[string]any{"uid": uid, "auto_connect": settings.AutoConnect})
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings, "note": "自动连接仅为偏好设置；网络控制不可用，不会触发连接"})
}

func (a *API) handleDiagnostics(w http.ResponseWriter, r *http.Request, uid string) {
	items := runDiagnostics(a.dataDir)
	a.log("info", "执行环境诊断", r, map[string]any{"uid": uid, "count": len(items)})
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "network_control": networkControlInfo(),
	})
}

func (a *API) serveStatic(w http.ResponseWriter, r *http.Request, path string) {
	clean := filepath.Clean(strings.TrimPrefix(path, "/"))
	if clean == "." || clean == "" {
		clean = "index.html"
	}
	full := filepath.Join(a.staticDir, clean)
	if full != a.staticDir && !strings.HasPrefix(full, a.staticDir+string(os.PathSeparator)) {
		http.NotFound(w, r)
		return
	}
	if info, err := os.Stat(full); err != nil || info.IsDir() {
		full = filepath.Join(a.staticDir, "index.html")
	}
	if _, err := os.Stat(full); err != nil {
		http.Error(w, "前端资源缺失", http.StatusNotFound)
		return
	}
	http.ServeFile(w, r, full)
}

func (a *API) ensureCSRF(w http.ResponseWriter, r *http.Request) string {
	if cookie, err := r.Cookie("fnwg_csrf"); err == nil && len(cookie.Value) >= 32 {
		return cookie.Value
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return ""
	}
	token := hex.EncodeToString(buf)
	http.SetCookie(w, &http.Cookie{
		Name: "fnwg_csrf", Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: 86400,
	})
	w.Header().Set("X-CSRF-Token", token)
	return token
}

func (a *API) log(level, msg string, r *http.Request, fields map[string]any) {
	if fields == nil {
		fields = map[string]any{}
	}
	fields["method"] = r.Method
	fields["path"] = r.URL.Path
	a.logger.write(level, msg, fields)
}

func stateInfo(label, reason string) map[string]any {
	return map[string]any{"label": label, "ok": false, "reason": reason}
}

func networkControlInfo() map[string]any {
	return map[string]any{
		"available": false,
		"code":      "NETWORK_CONTROL_UNAVAILABLE",
		"reason":    "官方 FPK 权限模型未提供受支持的宿主网络接口管理能力",
		"reference": "docs/permissions.md",
	}
}

func networkUnavailable(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotImplemented, map[string]any{
		"code": "NETWORK_CONTROL_UNAVAILABLE", "available": false,
		"message": "网络控制未启用：等待官方受支持的能力声明。详见 docs/permissions.md。",
	})
}

func firstEndpoint(p Profile) string {
	if len(p.Peers) > 0 {
		return p.Peers[0].Endpoint
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusInternalServerError, map[string]any{
		"code": "INTERNAL_ERROR", "message": fmt.Sprintf("操作失败：%s", err.Error()),
	})
}

