package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jsxcultivator/ferry/internal/auth"
	"github.com/jsxcultivator/ferry/internal/config"
	"github.com/jsxcultivator/ferry/internal/store"
	"github.com/jsxcultivator/ferry/internal/terminal"
	"github.com/jsxcultivator/ferry/internal/upload"
)

// testApp builds a fully wired App against a temp SQLite DB and a temp
// filesystem root, with one normal user and one read-only user.
type testApp struct {
	App    *App
	Server *httptest.Server
	Root   string
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	dir := t.TempDir()
	root := t.TempDir()
	db, err := store.Open(dir + "/ferry.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	hash, _ := auth.HashPassword("supersecretpassword1")
	db.CreateUser(&store.User{Username: "alice", PasswordHash: hash, IsAdmin: true, CanTerminal: true})
	db.CreateUser(&store.User{Username: "bob", PasswordHash: hash, ReadOnly: true, CanTerminal: true})

	cfg := config.Default()
	cfg.Root = root
	cfg.DataDir = dir
	cfg.LoginMaxFails = 1000
	cfg.SessionTTL = time.Hour
	cfg.SessionIdle = time.Hour

	uploadMgr, err := upload.NewManager(dir, cfg.UploadChunkBytes, cfg.UploadMaxBytes, cfg.UploadTTL)
	if err != nil {
		t.Fatal(err)
	}

	app := &App{
		Cfg: cfg, DB: db,
		Sessions:   auth.NewSessionManager(db, cfg.SessionTTL, cfg.SessionIdle),
		Limiter:    auth.NewLoginLimiter(cfg.LoginMaxFails, cfg.LoginWindow),
		Challenges: auth.NewChallengeStore(),
		Terminals:  terminal.NewManager(terminal.Config{DefaultShell: "/bin/sh", MaxPerUser: 8, MaxTotal: 32, IdleTimeout: time.Minute}),
		Uploads:    uploadMgr,
		Started:    time.Now(),
	}
	srv := httptest.NewServer(NewRouter(app))
	t.Cleanup(srv.Close)
	t.Cleanup(app.Terminals.Shutdown)
	return &testApp{App: app, Server: srv, Root: root}
}

func (ta *testApp) login(t *testing.T, username string) (cookie, csrf string) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"username": username, "password": "supersecretpassword1"})
	req, _ := http.NewRequest("POST", ta.Server.URL+"/api/auth/login", bytes.NewReader(body))
	req.Header.Set("Origin", ta.Server.URL)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("login status = %d", resp.StatusCode)
	}
	var out struct {
		CSRF string `json:"csrf"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	for _, c := range resp.Cookies() {
		if c.Name == "ferry_session" {
			return c.Value, out.CSRF
		}
	}
	t.Fatal("no session cookie set")
	return "", ""
}

func (ta *testApp) do(t *testing.T, method, path, cookie, csrf string, body []byte) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, ta.Server.URL+path, bytes.NewReader(body))
	req.Header.Set("Origin", ta.Server.URL)
	req.Header.Set("Content-Type", "application/json")
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: "ferry_session", Value: cookie})
	}
	if csrf != "" {
		req.Header.Set("X-Ferry-CSRF", csrf)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestUnauthorized_EveryProtectedRoute(t *testing.T) {
	ta := newTestApp(t)
	routes := []struct{ method, path string }{
		{"GET", "/api/auth/me"},
		{"GET", "/api/fs/list?path=/"},
		{"GET", "/api/fs/stat?path=/"},
		{"POST", "/api/fs/mkdir"},
		{"GET", "/api/editor/open?path=/a"},
		{"GET", "/api/terminals"},
		{"GET", "/api/prefs"},
		{"GET", "/api/system"},
	}
	for _, r := range routes {
		resp := ta.do(t, r.method, r.path, "", "", nil)
		resp.Body.Close()
		if resp.StatusCode != 401 {
			t.Errorf("%s %s = %d, want 401", r.method, r.path, resp.StatusCode)
		}
	}
}

func TestLogin_WrongOrigin(t *testing.T) {
	ta := newTestApp(t)
	body, _ := json.Marshal(map[string]string{"username": "alice", "password": "supersecretpassword1"})
	req, _ := http.NewRequest("POST", ta.Server.URL+"/api/auth/login", bytes.NewReader(body))
	req.Header.Set("Origin", "https://evil.example.com")
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("status = %d, want 403", resp.StatusCode)
	}
}

func TestCSRF_MissingAndWrong(t *testing.T) {
	ta := newTestApp(t)
	cookie, csrf := ta.login(t, "alice")

	resp := ta.do(t, "POST", "/api/fs/mkdir", cookie, "", []byte(`{"path":"/d1"}`))
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("missing CSRF: status = %d, want 403", resp.StatusCode)
	}

	resp2 := ta.do(t, "POST", "/api/fs/mkdir", cookie, "wrong-token", []byte(`{"path":"/d1"}`))
	resp2.Body.Close()
	if resp2.StatusCode != 403 {
		t.Fatalf("wrong CSRF: status = %d, want 403", resp2.StatusCode)
	}

	resp3 := ta.do(t, "POST", "/api/fs/mkdir", cookie, csrf, []byte(`{"path":"/d1"}`))
	defer resp3.Body.Close()
	if resp3.StatusCode != 201 {
		t.Fatalf("correct CSRF: status = %d, want 201", resp3.StatusCode)
	}
}

func TestReadOnlyUser_Forbidden(t *testing.T) {
	ta := newTestApp(t)
	cookie, csrf := ta.login(t, "bob")
	resp := ta.do(t, "POST", "/api/fs/mkdir", cookie, csrf, []byte(`{"path":"/d1"}`))
	defer resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("status = %d, want 403 for read-only user", resp.StatusCode)
	}
	// Reads still work.
	resp2 := ta.do(t, "GET", "/api/fs/list?path=/", cookie, "", nil)
	defer resp2.Body.Close()
	if resp2.StatusCode != 200 {
		t.Fatalf("read-only GET should succeed, got %d", resp2.StatusCode)
	}
}

func TestSecurityHeadersPresent(t *testing.T) {
	ta := newTestApp(t)
	resp := ta.do(t, "GET", "/healthz", "", "", nil)
	defer resp.Body.Close()
	for _, h := range []string{"Content-Security-Policy", "X-Content-Type-Options", "Referrer-Policy", "X-Frame-Options"} {
		if resp.Header.Get(h) == "" {
			t.Errorf("missing header %s", h)
		}
	}
}

func TestRawEndpoint_HTMLServedAsTextPlain(t *testing.T) {
	ta := newTestApp(t)
	cookie, csrf := ta.login(t, "alice")
	resp := ta.do(t, "POST", "/api/fs/touch", cookie, csrf, []byte(`{"path":"/x.html"}`))
	resp.Body.Close()
	os.WriteFile(ta.Root+"/x.html", []byte("<script>alert(1)</script>"), 0644)

	resp2 := ta.do(t, "GET", "/api/fs/raw?path=/x.html", cookie, "", nil)
	defer resp2.Body.Close()
	ct := resp2.Header.Get("Content-Type")
	if ct != "text/plain; charset=utf-8" {
		t.Fatalf("Content-Type = %q, want text/plain", ct)
	}
	csp := resp2.Header.Get("Content-Security-Policy")
	if csp == "" || csp != "sandbox; default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'" {
		t.Fatalf("unexpected raw CSP: %q", csp)
	}
}

func TestLoginLockout(t *testing.T) {
	ta := newTestApp(t)
	ta.App.Limiter = auth.NewLoginLimiter(2, time.Minute)
	for i := 0; i < 2; i++ {
		body, _ := json.Marshal(map[string]string{"username": "alice", "password": "wrong"})
		resp := ta.do(t, "POST", "/api/auth/login", "", "", body)
		resp.Body.Close()
	}
	body, _ := json.Marshal(map[string]string{"username": "alice", "password": "supersecretpassword1"})
	resp := ta.do(t, "POST", "/api/auth/login", "", "", body)
	defer resp.Body.Close()
	if resp.StatusCode != 429 {
		t.Fatalf("status = %d, want 429 after lockout", resp.StatusCode)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header")
	}
}

func TestEditorSaveStaleEtag_HTTP(t *testing.T) {
	ta := newTestApp(t)
	cookie, csrf := ta.login(t, "alice")
	resp := ta.do(t, "PUT", "/api/editor/save", cookie, csrf, []byte(`{"path":"/e.txt","content":"v1","create":true,"encoding":"utf-8"}`))
	resp.Body.Close()

	getResp := ta.do(t, "GET", "/api/editor/open?path=/e.txt", cookie, "", nil)
	var open struct {
		Etag string `json:"etag"`
	}
	json.NewDecoder(getResp.Body).Decode(&open)
	getResp.Body.Close()

	resp2 := ta.do(t, "PUT", "/api/editor/save", cookie, csrf, []byte(`{"path":"/e.txt","content":"v2","etag":"`+open.Etag+`","encoding":"utf-8"}`))
	resp2.Body.Close()

	resp3 := ta.do(t, "PUT", "/api/editor/save", cookie, csrf, []byte(`{"path":"/e.txt","content":"v3","etag":"`+open.Etag+`","encoding":"utf-8"}`))
	defer resp3.Body.Close()
	if resp3.StatusCode != 409 {
		t.Fatalf("status = %d, want 409 stale", resp3.StatusCode)
	}
}
