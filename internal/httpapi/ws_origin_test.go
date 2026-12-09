package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func createTerminalAndWSURL(t *testing.T, ta *testApp, cookie, csrf string) string {
	t.Helper()
	resp := ta.do(t, "POST", "/api/terminals", cookie, csrf, []byte(`{"shell":"/bin/sh","cols":80,"rows":24}`))
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create terminal: status = %d", resp.StatusCode)
	}
	var created struct {
		ID string `json:"id"`
	}
	json.NewDecoder(resp.Body).Decode(&created)
	return "ws" + strings.TrimPrefix(ta.Server.URL, "http") + "/api/terminals/" + created.ID + "/ws"
}

// TestTerminalWS_CrossOriginRejected confirms the WebSocket upgrade is
// refused *before* any upgrade happens when the Origin header names a
// different site -- the handler-level check in handleTerminalWS, which
// runs ahead of websocket.Accept.
func TestTerminalWS_CrossOriginRejected(t *testing.T) {
	ta := newTestApp(t)
	cookie, csrf := ta.login(t, "alice")
	wsURL := createTerminalAndWSURL(t, ta, cookie, csrf)

	header := http.Header{}
	header.Set("Origin", "https://evil.example.com")
	header.Set("Cookie", "ferry_session="+cookie)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: header})
	if err == nil {
		conn.CloseNow()
		t.Fatal("expected cross-origin WebSocket upgrade to be rejected")
	}
	if resp != nil && resp.StatusCode == http.StatusSwitchingProtocols {
		t.Fatal("cross-origin request should not have been upgraded")
	}
}

// TestTerminalWS_MissingOriginRejected confirms an upgrade attempt with no
// Origin header at all is also rejected (some HTTP clients can be made to
// omit Origin; the server must not treat that as same-origin).
func TestTerminalWS_MissingOriginRejected(t *testing.T) {
	ta := newTestApp(t)
	cookie, csrf := ta.login(t, "alice")
	wsURL := createTerminalAndWSURL(t, ta, cookie, csrf)

	header := http.Header{}
	header.Set("Cookie", "ferry_session="+cookie)
	// Deliberately no Origin header.

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: header})
	if err == nil {
		conn.CloseNow()
		t.Fatal("expected WebSocket upgrade with no Origin header to be rejected")
	}
	if resp != nil && resp.StatusCode == http.StatusSwitchingProtocols {
		t.Fatal("missing-Origin request should not have been upgraded")
	}
}
