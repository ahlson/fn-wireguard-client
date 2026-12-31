package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const testKey = "YWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWE="
const testPublicKey = "YmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmJiYmI="

func validConf() string {
	return "[Interface]\n" +
		"PrivateKey = " + testKey + "\n" +
		"Address = 10.9.0.2/32\n" +
		"DNS = 10.9.0.1\n" +
		"MTU = 1420\n\n" +
		"[Peer]\n" +
		"PublicKey = " + testPublicKey + "\n" +
		"Endpoint = vpn.example.com:51820\n" +
		"AllowedIPs = 10.9.0.0/24\n" +
		"PersistentKeepalive = 25\n"
}

func newTestAPI(t *testing.T) (*API, *Store, string) {
	t.Helper()
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	staticDir := filepath.Join(dir, "ui")
	if err := os.MkdirAll(staticDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "index.html"), []byte("<html>test</html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	logger := NewLogger(filepath.Join(dir, "logs"))
	t.Cleanup(func() { logger.Close() })
	// 传一个不存在的 helper socket，测试环境预期 Helper 不可用。
	api := NewAPI(store, logger, "/app/com-ahlson-wireguard-client", "test", staticDir, dataDir, filepath.Join(dir, "nonexistent-helper.sock"))
	return api, store, dir
}

func setIdentity(req *http.Request, admin bool) {
	req.Header.Set("X-Trim-Userid", "1000")
	if admin {
		req.Header.Set("X-Trim-Isadmin", "true")
	}
}

func csrfContext(t *testing.T, api *API) (string, *http.Cookie) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/app/com-ahlson-wireguard-client/api/v1/system", nil)
	setIdentity(req, false)
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("system status = %d", rec.Code)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("csrf cookie missing")
	}
	return rec.Header().Get("X-CSRF-Token"), cookies[0]
}

func request(t *testing.T, api *API, method, path string, body any, admin bool, token string, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	setIdentity(req, admin)
	if token != "" {
		req.Header.Set("X-CSRF-Token", token)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	return rec
}

func TestParseValidConf(t *testing.T) {
	p, err := ParseWireGuardConf(validConf())
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if p.Interface != "wg-fn" || p.MTU != 1420 || len(p.Peers) != 1 {
		t.Fatalf("unexpected profile: %+v", p)
	}
	if p.Peers[0].Endpoint != "vpn.example.com:51820" || p.Peers[0].PersistentKeepalive != 25 {
		t.Fatalf("unexpected peer: %+v", p.Peers[0])
	}
}

func TestParseRejectsCommandHooks(t *testing.T) {
	for _, hook := range []string{"PreUp", "PostUp", "PreDown", "PostDown"} {
		conf := strings.Replace(validConf(), "MTU = 1420", "MTU = 1420\n"+hook+" = touch /tmp/pwned", 1)
		if _, err := ParseWireGuardConf(conf); err == nil {
			t.Fatalf("%s should be rejected", hook)
		}
	}
}

func TestParseRejectsInvalidValues(t *testing.T) {
	cases := map[string]string{
		"invalid private key": strings.Replace(validConf(), testKey, "not-a-key", 1),
		"invalid port":        strings.Replace(validConf(), "vpn.example.com:51820", "vpn.example.com:99999", 1),
		"command injection":   strings.Replace(validConf(), "vpn.example.com:51820", "127.0.0.1:51820; id", 1),
		"subshell endpoint":   strings.Replace(validConf(), "vpn.example.com:51820", "$(id):51820", 1),
		"invalid cidr":        strings.Replace(validConf(), "10.9.0.0/24", "10.9.0.0", 1),
		"invalid mtu":         strings.Replace(validConf(), "MTU = 1420", "MTU = 100", 1),
		"invalid keepalive":   strings.Replace(validConf(), "PersistentKeepalive = 25", "PersistentKeepalive = 99999", 1),
	}
	for name, conf := range cases {
		if _, err := ParseWireGuardConf(conf); err == nil {
			t.Fatalf("%s should be rejected", name)
		}
	}
}

func TestPublicViewRedactsSecrets(t *testing.T) {
	p, err := ParseWireGuardConf(validConf())
	if err != nil {
		t.Fatal(err)
	}
	view := p.PublicView()
	data, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), testKey) {
		t.Fatalf("private key leaked: %s", data)
	}
	if !view.PrivateKeySet || len(view.PrivateKeyFingerprint) != 16 {
		t.Fatal("fingerprint missing")
	}
	raw, _ := base64.StdEncoding.DecodeString(testKey)
	if len(raw) != 32 {
		t.Fatal("test key should be 32 bytes")
	}
}

func TestStoreRejectsPathTraversal(t *testing.T) {
	api, store, _ := newTestAPI(t)
	_ = api
	for _, id := range []string{"../manifest", "../../etc/passwd", "a/b", "..", "settings"} {
		if store.validID(id) {
			t.Fatalf("invalid id accepted: %s", id)
		}
		if _, err := store.Get(id); err == nil {
			t.Fatalf("Get should fail for %s", id)
		}
	}
}

func TestStoreFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX mode bits are not meaningful on Windows")
	}
	_, store, _ := newTestAPI(t)
	p, err := ParseWireGuardConf(validConf())
	if err != nil {
		t.Fatal(err)
	}
	p.Name = "mode-test"
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(store.dir, p.ID+".json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("profile mode = %o, want 600", info.Mode().Perm())
	}
}

func TestAPIRequiresGatewayAuth(t *testing.T) {
	api, _, _ := newTestAPI(t)
	req := httptest.NewRequest(http.MethodGet, "/app/com-ahlson-wireguard-client/api/v1/status", nil)
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status without identity = %d", rec.Code)
	}
}

func TestAPIRequiresAdminAndCSRF(t *testing.T) {
	api, _, _ := newTestAPI(t)
	path := "/app/com-ahlson-wireguard-client/api/v1/profiles/import"
	body := map[string]string{"name": "test", "content": validConf()}

	rec := request(t, api, http.MethodPost, path, body, false, "", nil)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "ADMIN_REQUIRED") {
		t.Fatalf("non-admin mutation = %d %s", rec.Code, rec.Body.String())
	}

	token, cookie := csrfContext(t, api)
	rec = request(t, api, http.MethodPost, path, body, true, "", cookie)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "CSRF_INVALID") {
		t.Fatalf("missing csrf = %d %s", rec.Code, rec.Body.String())
	}
	_ = token
}

func TestNetworkControlEndpointsUnavailable(t *testing.T) {
	api, _, _ := newTestAPI(t)
	token, cookie := csrfContext(t, api)
	for _, endpoint := range []string{"connect", "disconnect", "reconnect"} {
		rec := request(t, api, http.MethodPost, "/app/com-ahlson-wireguard-client/api/v1/"+endpoint, map[string]any{}, true, token, cookie)
		if rec.Code != http.StatusNotImplemented || !strings.Contains(rec.Body.String(), "NETWORK_CONTROL_UNAVAILABLE") {
			t.Fatalf("%s = %d %s", endpoint, rec.Code, rec.Body.String())
		}
	}
}

func TestProfileCRUDAndImport(t *testing.T) {
	api, _, _ := newTestAPI(t)
	token, cookie := csrfContext(t, api)
	base := "/app/com-ahlson-wireguard-client/api/v1/profiles"

	rec := request(t, api, http.MethodPost, base+"/import", map[string]string{"name": "办公室", "content": validConf()}, true, token, cookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("import = %d %s", rec.Code, rec.Body.String())
	}
	var created Profile
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.PrivateKeySet == false {
		t.Fatalf("bad created profile: %+v", created)
	}
	if strings.Contains(rec.Body.String(), testKey) {
		t.Fatal("import response leaked private key")
	}

	rec = request(t, api, http.MethodGet, base, nil, true, "", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "办公室") {
		t.Fatalf("list = %d %s", rec.Code, rec.Body.String())
	}
	rec = request(t, api, http.MethodGet, base+"/"+created.ID, nil, true, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("get = %d", rec.Code)
	}

	update := created
	update.Name = "已重命名"
	rec = request(t, api, http.MethodPut, base+"/"+created.ID, update, true, token, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("update = %d %s", rec.Code, rec.Body.String())
	}

	rec = request(t, api, http.MethodDelete, base+"/"+created.ID, nil, true, token, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete = %d", rec.Code)
	}
	rec = request(t, api, http.MethodGet, base+"/"+created.ID, nil, true, "", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete = %d", rec.Code)
	}
}

func TestImportRejectsHooksAndTraversalID(t *testing.T) {
	api, _, _ := newTestAPI(t)
	token, cookie := csrfContext(t, api)
	conf := strings.Replace(validConf(), "MTU = 1420", "MTU = 1420\nPostUp = curl evil.example", 1)
	rec := request(t, api, http.MethodPost, "/app/com-ahlson-wireguard-client/api/v1/profiles/import", map[string]string{"content": conf}, true, token, cookie)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "命令钩子") {
		t.Fatalf("hook import = %d %s", rec.Code, rec.Body.String())
	}
	rec = request(t, api, http.MethodGet, "/app/com-ahlson-wireguard-client/api/v1/profiles/../../manifest", nil, false, "", nil)
	if rec.Code == http.StatusOK {
		t.Fatal("path traversal unexpectedly succeeded")
	}
}

func TestDiagnosticsAndStatusStates(t *testing.T) {
	api, _, _ := newTestAPI(t)
	token, cookie := csrfContext(t, api)
	rec := request(t, api, http.MethodPost, "/app/com-ahlson-wireguard-client/api/v1/diagnostics", map[string]any{}, true, token, cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "NETWORK_CONTROL_UNAVAILABLE") {
		t.Fatalf("diagnostics = %d %s", rec.Code, rec.Body.String())
	}
	rec = request(t, api, http.MethodGet, "/app/com-ahlson-wireguard-client/api/v1/status", nil, true, "", nil)
	for _, key := range []string{"interface_created", "peer_handshake", "traffic_ok", "route_reachable"} {
		if !strings.Contains(rec.Body.String(), key) {
			t.Fatalf("status missing %s", key)
		}
	}
}

func TestNonAdminGETForbiddenExceptSystem(t *testing.T) {
	api, _, _ := newTestAPI(t)
	for _, path := range []string{"profiles", "logs", "routes", "status", "settings", "metrics", "peers"} {
		rec := request(t, api, http.MethodGet, "/app/com-ahlson-wireguard-client/api/v1/"+path, nil, false, "", nil)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("non-admin GET %s = %d, want 403", path, rec.Code)
		}
	}
	rec := request(t, api, http.MethodGet, "/app/com-ahlson-wireguard-client/api/v1/system", nil, false, "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("non-admin system = %d, want 200", rec.Code)
	}
}

func TestSettingsRouteModeIgnored(t *testing.T) {
	_, store, _ := newTestAPI(t)
	if err := store.SaveSettings(Settings{RouteMode: "disabled", LogLevel: "info", AutoReconnect: true}); err != nil {
		t.Fatal(err)
	}
	got, err := store.Settings()
	if err != nil {
		t.Fatal(err)
	}
	if got.RouteMode != "" {
		t.Fatalf("route_mode should be dropped, got %q", got.RouteMode)
	}
}

func TestAllowedIPsMustBeNetworkAddress(t *testing.T) {
	for _, bad := range []string{"10.0.0.0/0", "192.168.1.5/24"} {
		conf := strings.Replace(validConf(), "10.9.0.0/24", bad, 1)
		if _, err := ParseWireGuardConf(conf); err == nil {
			t.Fatalf("AllowedIPs %s should be rejected", bad)
		}
	}
	if !isDefaultRoute("10.0.0.0/0") || !isDefaultRoute("::/0") || isDefaultRoute("0.0.0.0/1") {
		t.Fatal("isDefaultRoute mask check failed")
	}
}
