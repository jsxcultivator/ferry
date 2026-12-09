package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// TestProductionHandlerChain_TerminalWebSocketEcho builds the exact handler
// `ferry serve` installs -- NewRouter wrapped around the full middleware
// chain (mwRequestID, mwAccessLog, mwRecoverer, mwSecurityHeaders,
// mwOriginCheck, mwBodyLimit, plus mwAuth/mwCSRF/mwReadOnly in the /api
// group) -- in a real httptest.NewServer, then performs a genuine WebSocket
// upgrade + echo round trip through it.
//
// This is a regression test for the bug where statusRecorder (used by
// mwAccessLog to capture the response status for logging) didn't implement
// http.Hijacker, so any WebSocket upgrade reaching the real middleware
// chain failed with 501 Not Implemented. The handler-level unit tests for
// terminal.Manager (terminal_unix_test.go) never caught this because they
// drive Manager.Attach directly with a fake Conn and never go through
// net/http at all; only a full-chain test like this one exercises the
// Hijack path.
//
// newTestApp already builds its httptest.Server from NewRouter(app) --
// exactly what cmd/ferry/serve.go passes to http.Server.Handler -- so no
// other change was needed to unify the test and production handler
// stacks; this test is the missing coverage for that chain.
func TestProductionHandlerChain_TerminalWebSocketEcho(t *testing.T) {
	ta := newTestApp(t)
	cookie, csrf := ta.login(t, "alice")

	// Create a terminal session through the real HTTP API.
	createResp := ta.do(t, "POST", "/api/terminals", cookie, csrf, []byte(`{"shell":"/bin/sh","cols":80,"rows":24}`))
	defer createResp.Body.Close()
	if createResp.StatusCode != http.StatusCreated {
		t.Fatalf("create terminal: status = %d", createResp.StatusCode)
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(createResp.Body).Decode(&created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if created.ID == "" {
		t.Fatal("terminal create returned empty id")
	}

	wsURL := "ws" + strings.TrimPrefix(ta.Server.URL, "http") + "/api/terminals/" + created.ID + "/ws"
	header := http.Header{}
	header.Set("Origin", ta.Server.URL)
	header.Set("Cookie", "ferry_session="+cookie)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, resp, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		t.Fatalf("websocket dial through the real middleware chain failed (this is exactly the bug: Hijack unsupported -> 501): %v", err)
	}
	if resp != nil && resp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("handshake status = %d, want 101", resp.StatusCode)
	}
	defer conn.CloseNow()

	sentinel := "hi_from_ws_regression_test"
	if err := conn.Write(ctx, websocket.MessageBinary, []byte("echo "+sentinel+"\n")); err != nil {
		t.Fatalf("write stdin: %v", err)
	}

	deadline := time.Now().Add(8 * time.Second)
	var got []byte
	for time.Now().Before(deadline) {
		rctx, rcancel := context.WithTimeout(ctx, 500*time.Millisecond)
		_, data, rerr := conn.Read(rctx)
		rcancel()
		if rerr == nil {
			got = append(got, data...)
			if strings.Contains(string(got), sentinel) {
				_ = conn.Close(websocket.StatusNormalClosure, "test done")
				return
			}
			continue
		}
	}
	t.Fatalf("never saw echoed output %q through the terminal WebSocket; got %q", sentinel, string(got))
}

// TestProductionHandlerChain_ZipDownloadStreaming exercises the streamed
// zip-download path (archive.WriteZip writing directly to the
// ResponseWriter, which relies on the recorder's Flush passthrough) through
// the same real production handler chain.
func TestProductionHandlerChain_ZipDownloadStreaming(t *testing.T) {
	ta := newTestApp(t)
	cookie, csrf := ta.login(t, "alice")

	for i, name := range []string{"/a.txt", "/b.txt"} {
		body := []byte(`{"path":"` + name + `"}`)
		resp := ta.do(t, "POST", "/api/fs/touch", cookie, csrf, body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("touch %d: status = %d", i, resp.StatusCode)
		}
	}

	req, _ := http.NewRequest("GET", ta.Server.URL+"/api/fs/download?path=/a.txt&path=/b.txt", nil)
	req.AddCookie(&http.Cookie{Name: "ferry_session", Value: cookie})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("download: status = %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/zip" {
		t.Fatalf("Content-Type = %q, want application/zip", ct)
	}

	buf, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf), int64(len(buf)))
	if err != nil {
		t.Fatalf("response is not a valid zip stream: %v", err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	for _, want := range []string{"a.txt", "b.txt"} {
		if !names[want] {
			t.Errorf("zip missing entry %q (got %v)", want, names)
		}
	}
}
