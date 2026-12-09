package httpapi

import (
	"encoding/json"
	"testing"

	"github.com/jsxcultivator/ferry/internal/access"
)

func TestAccessEndpointsAdminOnly(t *testing.T) {
	ta := newTestApp(t)
	acc, err := access.New(access.Options{
		DataDir: t.TempDir(), Addr: "0.0.0.0:9443", TLS: "auto", Settings: ta.App.DB,
	})
	if err != nil {
		t.Fatal(err)
	}
	acc.Start(NewRouter(ta.App))
	ta.App.Access = acc

	// Unauthenticated.
	resp := ta.do(t, "GET", "/api/access", "", "", nil)
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatalf("anonymous GET /api/access = %d, want 401", resp.StatusCode)
	}

	// Non-admin (bob) may neither read nor change access settings.
	bc, bcsrf := ta.login(t, "bob")
	for _, r := range []struct{ m, p string }{{"GET", "/api/access"}, {"PUT", "/api/access/domain"}, {"DELETE", "/api/access/domain"}} {
		resp := ta.do(t, r.m, r.p, bc, bcsrf, []byte(`{"domain":"files.example.com"}`))
		resp.Body.Close()
		if resp.StatusCode != 403 {
			t.Errorf("non-admin %s %s = %d, want 403", r.m, r.p, resp.StatusCode)
		}
	}

	// Admin.
	ac, acsrf := ta.login(t, "alice")
	resp = ta.do(t, "GET", "/api/access", ac, "", nil)
	var st access.Status
	json.NewDecoder(resp.Body).Decode(&st)
	resp.Body.Close()
	if resp.StatusCode != 200 || st.Mode != access.ModeSelfSigned || st.Fingerprint == "" {
		t.Fatalf("admin GET /api/access = %d %+v", resp.StatusCode, st)
	}

	// CSRF is still required for changes.
	resp = ta.do(t, "PUT", "/api/access/domain", ac, "", []byte(`{"domain":"files.example.com"}`))
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("PUT without CSRF = %d, want 403", resp.StatusCode)
	}

	// Invalid domain -> 422 with a readable message, nothing saved.
	resp = ta.do(t, "PUT", "/api/access/domain", ac, acsrf, []byte(`{"domain":"not a domain"}`))
	var e struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	json.NewDecoder(resp.Body).Decode(&e)
	resp.Body.Close()
	if resp.StatusCode != 422 || e.Error.Code != "domain_invalid" || e.Error.Message == "" {
		t.Fatalf("invalid domain = %d %+v", resp.StatusCode, e)
	}
	if _, ok, _ := ta.App.DB.GetSetting("access.domain"); ok {
		t.Fatal("invalid domain was saved")
	}
}
