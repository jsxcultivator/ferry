//go:build linux

package httpapi

import (
	"encoding/json"
	"net/url"
	"testing"
)

// FERRY_ROOT=/: admins see the whole server, non-admins without their own
// folder get nothing, and device files are never read.
func TestWholeServerMode(t *testing.T) {
	ta := newTestApp(t)
	ta.App.Cfg.Root = "/"

	bc, _ := ta.login(t, "bob")
	resp := ta.do(t, "GET", "/api/fs/list?path=/", bc, "", nil)
	resp.Body.Close()
	if resp.StatusCode != 403 {
		t.Fatalf("non-admin without a folder listed / : %d, want 403", resp.StatusCode)
	}

	ac, _ := ta.login(t, "alice")
	resp = ta.do(t, "GET", "/api/fs/list?path=/", ac, "", nil)
	var list struct {
		Entries []struct {
			Name string `json:"name"`
		} `json:"entries"`
	}
	json.NewDecoder(resp.Body).Decode(&list)
	resp.Body.Close()
	names := map[string]bool{}
	for _, e := range list.Entries {
		names[e.Name] = true
	}
	if resp.StatusCode != 200 || !names["etc"] || !names["usr"] {
		t.Fatalf("admin list / = %d, entries %v", resp.StatusCode, names)
	}

	resp = ta.do(t, "GET", "/api/editor/open?path="+url.QueryEscape("/etc/hostname"), ac, "", nil)
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("open /etc/hostname = %d", resp.StatusCode)
	}
	for _, p := range []string{"/api/editor/open?path=/dev/zero", "/api/fs/raw?path=/dev/zero", "/api/fs/download?path=/dev/zero"} {
		resp = ta.do(t, "GET", p, ac, "", nil)
		resp.Body.Close()
		if resp.StatusCode != 415 {
			t.Errorf("GET %s = %d, want 415", p, resp.StatusCode)
		}
	}
}
