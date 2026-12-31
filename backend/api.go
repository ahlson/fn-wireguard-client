package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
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
	helper    *helperClient
}

func NewAPI(store *Store, logger *Logger, prefix, version, staticDir, dataDir, helperSocket string) *API {
	absolute, err := filepath.Abs(staticDir)
	if err != nil {
		absolute = staticDir
	}
	helper := newHelperClient(helperSocket)
	return &API{
		store: store, logger: logger, prefix: prefix, version: version,
		staticDir: absolute, dataDir: dataDir, helper: helper,
	}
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

	// 除健康检查（system）外，全部接口（含 GET 配置/日志/路由）都要管理员。
	if path != "/api/v1/system" && r.Header.Get("X-Trim-Isadmin") != "true" {
		a.log("warn", "拒绝非管理员访问", r, map[string]any{"path": path, "uid": uid})
		writeJSON(w, http.StatusForbidden, map[string]any{"code": "ADMIN_REQUIRED", "message": "此操作需要管理员身份"})
		return
	}
	mutation := r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions
	if mutation {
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
	case path == "/api/v1/connect" && r.Method == http.MethodPost:
		a.handleConnect(w, r, uid)
	case path == "/api/v1/disconnect" && r.Method == http.MethodPost:
		a.handleDisconnect(w, r, uid)
	case path == "/api/v1/reconnect" && r.Method == http.MethodPost:
		a.handleReconnect(w, r, uid)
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
		"appname":         "com.ahlson.wireguard.client",
		"version":         a.version,
		"platform":        "x86_64",
		"interface":       "wg-fn",
		"gateway_prefix":  a.prefix,
		"csrf_token":      token,
		"network_control": networkControlInfo(a.helper.available()),
	})
}

func (a *API) handleStatus(w http.ResponseWriter, r *http.Request) {
	settings, err := a.store.Settings()
	if err != nil {
		writeError(w, err)
		return
	}

	var hs *helperStatus
	if a.helper.available() {
		hs, _ = a.helper.status()
	}

	// 四态独立判断：接口存在、Peer 握手、流量正常、路由可达。
	ifaceOK := hs != nil && hs.Exists && hs.Up
	handshakeOK := hs != nil && handshakeFresh(hs, time.Now())
	trafficOK := hs != nil && (hs.TotalTransmit > 0 || hs.TotalReceive > 0)
	routeOK := hs != nil && hs.RoutesApplied

	stateReason := func(ok bool, okText, badText string) string {
		if ok {
			return okText
		}
		return badText
	}
	status := map[string]any{
		"interface":       "wg-fn",
		"network_control": networkControlInfo(a.helper.available()),
		"states": map[string]any{
			"interface_created": stateBool("接口已创建", ifaceOK, stateReason(ifaceOK, "wg-fn 接口已创建并启用", "未连接或 Helper 不可用")),
			"peer_handshake":    stateBool("Peer 已握手", handshakeOK, stateReason(handshakeOK, "已完成密钥交换", "尚未完成握手")),
			"traffic_ok":        stateBool("流量正常", trafficOK, stateReason(trafficOK, "检测到收发流量", "暂无收发流量")),
			"route_reachable":   stateBool("路由可达", routeOK, stateReason(routeOK, "分流路由已应用", "未应用分流路由")),
		},
		"active_profile": nil,
		"runtime":        nil,
	}
	if hs != nil {
		status["runtime"] = map[string]any{
			"exists": hs.Exists, "up": hs.Up, "addresses": hs.Addresses,
			"mtu": hs.MTU, "public_key": hs.PublicKey, "listen_port": hs.ListenPort,
			"any_handshake": hs.AnyHandshake, "total_transmit_bytes": hs.TotalTransmit,
			"total_receive_bytes": hs.TotalReceive, "routes_applied": hs.RoutesApplied,
			"managed_routes": hs.ManagedRoutes, "kernel_module": hs.KernelModule,
		}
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

// resolveConnectProfile 确定要连接的配置：优先请求体里的 profile_id，其次活动配置，最后唯一配置。
func (a *API) resolveConnectProfile(r *http.Request) (*Profile, error) {
	var body struct {
		ProfileID string `json:"profile_id"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	if body.ProfileID != "" {
		if !a.store.validID(body.ProfileID) {
			return nil, errors.New("配置 ID 格式错误")
		}
		p, err := a.store.Get(body.ProfileID)
		if err != nil {
			return nil, errors.New("配置不存在")
		}
		return p, nil
	}
	return a.activeProfile()
}

func (a *API) handleConnect(w http.ResponseWriter, r *http.Request, uid string) {
	if !a.helper.available() {
		networkUnavailable(w)
		return
	}
	profile, err := a.resolveConnectProfile(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "INVALID_PROFILE", "message": err.Error()})
		return
	}
	if profile == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "NO_PROFILE", "message": "没有可连接的配置，请先导入配置"})
		return
	}
	if err := a.helper.apply(profile); err != nil {
		a.log("error", "连接失败", r, map[string]any{"uid": uid, "profile_id": profile.ID, "error": err.Error()})
		writeJSON(w, http.StatusBadGateway, map[string]any{"code": "CONNECT_FAILED", "message": err.Error()})
		return
	}
	settings, _ := a.store.Settings()
	settings.ActiveProfile = profile.ID
	if err := a.store.SaveSettings(settings); err != nil {
		a.log("error", "保存活动配置失败", r, map[string]any{"uid": uid, "error": err.Error()})
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": "SAVE_SETTINGS_FAILED", "message": "已连接但保存活动配置失败：" + err.Error()})
		return
	}
	a.log("info", "连接成功", r, map[string]any{"uid": uid, "profile_id": profile.ID})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "interface": "wg-fn", "profile_id": profile.ID, "message": "已连接 " + profile.Name})
}

func (a *API) handleDisconnect(w http.ResponseWriter, r *http.Request, uid string) {
	if !a.helper.available() {
		networkUnavailable(w)
		return
	}
	if err := a.helper.disconnect(); err != nil {
		a.log("error", "断开失败", r, map[string]any{"uid": uid, "error": err.Error()})
		writeJSON(w, http.StatusBadGateway, map[string]any{"code": "DISCONNECT_FAILED", "message": err.Error()})
		return
	}
	settings, _ := a.store.Settings()
	settings.ActiveProfile = ""
	if err := a.store.SaveSettings(settings); err != nil {
		a.log("error", "保存活动配置失败", r, map[string]any{"uid": uid, "error": err.Error()})
		writeJSON(w, http.StatusInternalServerError, map[string]any{"code": "SAVE_SETTINGS_FAILED", "message": "已断开但保存活动配置失败：" + err.Error()})
		return
	}
	a.log("info", "已断开", r, map[string]any{"uid": uid})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "已断开"})
}

func (a *API) handleReconnect(w http.ResponseWriter, r *http.Request, uid string) {
	if !a.helper.available() {
		networkUnavailable(w)
		return
	}
	profile, err := a.activeProfile()
	if err != nil || profile == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"code": "NO_PROFILE", "message": "没有活动配置可重连"})
		return
	}
	if err := a.helper.apply(profile); err != nil {
		a.log("error", "重连失败", r, map[string]any{"uid": uid, "error": err.Error()})
		writeJSON(w, http.StatusBadGateway, map[string]any{"code": "RECONNECT_FAILED", "message": err.Error()})
		return
	}
	a.log("info", "重连成功", r, map[string]any{"uid": uid, "profile_id": profile.ID})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "interface": "wg-fn", "message": "已重连"})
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
		settings, _ := a.store.Settings()
		if settings.ActiveProfile == id && a.helper.available() {
			if err := a.helper.disconnect(); err != nil {
				writeJSON(w, http.StatusBadGateway, map[string]any{"code": "DISCONNECT_FAILED", "message": "删除活动配置前断开失败：" + err.Error()})
				return
			}
		}
		if err := a.store.Delete(id); err != nil {
			writeError(w, err)
			return
		}
		if settings.ActiveProfile == id {
			settings.ActiveProfile = ""
			if err := a.store.SaveSettings(settings); err != nil {
				writeError(w, err)
				return
			}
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
	// 修改的是活动配置且隧道在跑：立即 re-apply，避免界面与实际配置不一致。
	if settings, err := a.store.Settings(); err == nil && settings.ActiveProfile == id && a.helper.available() {
		if hs, err := a.helper.status(); err == nil && hs.Exists {
			if err := a.helper.apply(&incoming); err != nil {
				a.log("error", "更新活动配置后重连失败", r, map[string]any{"uid": uid, "profile_id": id, "error": err.Error()})
				writeJSON(w, http.StatusBadGateway, map[string]any{"code": "REAPPLY_FAILED", "message": "配置已保存，但重新应用失败：" + err.Error()})
				return
			}
		}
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
	var hs *helperStatus
	if a.helper.available() {
		hs, _ = a.helper.status()
	}
	// 以 Helper 实时 Peer 数据为准建立公钥索引。
	runtimeByKey := map[string]helperPeerRuntime{}
	if hs != nil {
		for _, rp := range hs.Peers {
			runtimeByKey[rp.PublicKey] = rp
		}
	}
	items := []map[string]any{}
	if p != nil {
		view := p.PublicView()
		for i, peer := range view.Peers {
			rt, hasRuntime := runtimeByKey[peer.PublicKey]
			lastHandshake := any(nil)
			endpoint := peer.Endpoint
			if hasRuntime {
				if rt.LastHandshake != "" {
					lastHandshake = rt.LastHandshake
				}
				if rt.Endpoint != "" {
					endpoint = rt.Endpoint
				}
			}
			items = append(items, map[string]any{
				"index": i + 1, "profile_id": view.ID, "public_key": peer.PublicKey,
				"fingerprint": peer.PublicKeyFingerprint, "endpoint": endpoint,
				"allowed_ips": peer.AllowedIPs, "persistent_keepalive": peer.PersistentKeepalive,
				"preshared_key_set": peer.PresharedKeySet, "last_handshake": lastHandshake,
				"has_handshake":  hasRuntime && rt.HasHandshake,
				"transmit_bytes": rxIf(hasRuntime, rt.TransmitBytes),
				"receive_bytes":  rxIf(hasRuntime, rt.ReceiveBytes),
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "runtime_available": hs != nil && hs.Exists})
}

func rxIf(has bool, value int64) int64 {
	if has {
		return value
	}
	return 0
}

func (a *API) handleMetrics(w http.ResponseWriter) {
	var hs *helperStatus
	if a.helper.available() {
		hs, _ = a.helper.status()
	}
	if hs == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"available": false, "interface": "wg-fn", "rx_bytes": 0, "tx_bytes": 0,
			"last_handshake": nil, "reason": "网络控制 Helper 不可用",
		})
		return
	}
	var lastHandshake any
	if latest := latestHandshake(hs); latest != "" {
		lastHandshake = latest
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"available": true, "interface": "wg-fn", "exists": hs.Exists, "up": hs.Up,
		"rx_bytes": hs.TotalReceive, "tx_bytes": hs.TotalTransmit,
		"last_handshake": lastHandshake, "peers": len(hs.Peers),
	})
}

func (a *API) handleRoutes(w http.ResponseWriter) {
	var hs *helperStatus
	if a.helper.available() {
		hs, _ = a.helper.status()
	}
	appliedCIDRs := map[string]bool{}
	if hs != nil {
		for _, cidr := range hs.ManagedRoutes {
			appliedCIDRs[cidr] = true
		}
	}
	items := []map[string]any{}
	if p, err := a.activeProfile(); err == nil && p != nil {
		for i, peer := range p.Peers {
			for _, cidr := range peer.AllowedIPs {
				if isDefaultRoute(cidr) {
					continue // 分流模式不展示默认路由
				}
				items = append(items, map[string]any{
					"profile_id": p.ID, "peer": i + 1, "cidr": cidr,
					"applied": appliedCIDRs[cidr],
				})
			}
		}
	}
	applied := hs != nil && hs.RoutesApplied
	reason := ""
	if !applied {
		reason = "尚未连接或分流路由未应用"
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "applied": applied, "reason": reason})
}

func isDefaultRoute(cidr string) bool {
	_, ipnet, err := net.ParseCIDR(cidr)
	if err != nil {
		return false
	}
	ones, _ := ipnet.Mask.Size()
	return ones == 0
}

func (a *API) handleLogs(w http.ResponseWriter) {
	data, err := readFileTail(a.logger.path, 256<<10)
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
		"settings": settings, "network_control": networkControlInfo(a.helper.available()),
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
	a.log("info", "更新设置", r, map[string]any{
		"uid": uid, "auto_connect": settings.AutoConnect, "auto_reconnect": settings.AutoReconnect,
	})
	note := "设置已保存"
	if !a.helper.available() {
		note = "设置已保存；网络控制 Helper 不可用"
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": settings, "note": note})
}

func (a *API) handleDiagnostics(w http.ResponseWriter, r *http.Request, uid string) {
	items := runDiagnostics(a.dataDir, a.helper)
	a.log("info", "执行环境诊断", r, map[string]any{"uid": uid, "count": len(items)})
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items, "network_control": networkControlInfo(a.helper.available()),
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

func stateBool(label string, ok bool, reason string) map[string]any {
	return map[string]any{"label": label, "ok": ok, "reason": reason}
}

func networkControlInfo(available bool) map[string]any {
	if available {
		return map[string]any{
			"available": true,
			"mode":      "root-helper",
			"interface": "wg-fn",
			"reference": "docs/permissions.md",
		}
	}
	return map[string]any{
		"available": false,
		"code":      "NETWORK_CONTROL_UNAVAILABLE",
		"reason":    "网络控制 Helper 不可用，请确认 Helper 已启动",
		"reference": "docs/permissions.md",
	}
}

func networkUnavailable(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotImplemented, map[string]any{
		"code": "NETWORK_CONTROL_UNAVAILABLE", "available": false,
		"message": "网络控制 Helper 不可用，请确认 Helper 已启动。",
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

// readFileTail 只读文件尾部最多 max 字节，避免日志过大时全量读入内存。
func readFileTail(path string, max int64) ([]byte, error) {
	if path == "" {
		return nil, os.ErrNotExist
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > max {
		if _, err := f.Seek(info.Size()-max, 0); err != nil {
			return nil, err
		}
	}
	buf := make([]byte, 0, max)
	tmp := make([]byte, 32<<10)
	for {
		n, err := f.Read(tmp)
		buf = append(buf, tmp[:n]...)
		if err != nil {
			break
		}
	}
	// 丢弃可能被截断的首行。
	if info.Size() > max {
		if idx := strings.IndexByte(string(buf), '\n'); idx >= 0 {
			buf = buf[idx+1:]
		}
	}
	return buf, nil
}
