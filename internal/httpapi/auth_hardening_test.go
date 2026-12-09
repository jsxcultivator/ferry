package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/jsxcultivator/ferry/internal/auth"
)

func postJSON(t *testing.T, ta *testApp, path string, v any) (*http.Response, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(v)
	req, _ := http.NewRequest("POST", ta.Server.URL+path, bytes.NewReader(b))
	req.Header.Set("Origin", ta.Server.URL)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	json.NewDecoder(resp.Body).Decode(&out)
	return resp, out
}

func enableTOTP(t *testing.T, ta *testApp, username string) string {
	t.Helper()
	u, err := ta.App.DB.GetUserByUsername(username)
	if err != nil {
		t.Fatal(err)
	}
	secret, _ := auth.GenerateTOTPSecret()
	if err := ta.App.DB.SetTOTPPending(u.ID, secret); err != nil {
		t.Fatal(err)
	}
	if err := ta.App.DB.EnableTOTP(u.ID); err != nil {
		t.Fatal(err)
	}
	return secret
}

func totpChallenge(t *testing.T, ta *testApp) string {
	t.Helper()
	resp, out := postJSON(t, ta, "/api/auth/login", map[string]string{"username": "alice", "password": "supersecretpassword1"})
	if resp.StatusCode != 200 || out["totp_required"] != true {
		t.Fatalf("expected totp_required, got %d %v", resp.StatusCode, out)
	}
	return out["challenge"].(string)
}

// A wrong code must not burn the challenge (users mistype), but a challenge
// dies after MaxChallengeAttempts, and the correct code then logs in.
func TestTOTP_ChallengeAllowsRetriesThenExpires(t *testing.T) {
	ta := newTestApp(t)
	secret := enableTOTP(t, ta, "alice")

	ch := totpChallenge(t, ta)
	resp, _ := postJSON(t, ta, "/api/auth/totp", map[string]string{"challenge": ch, "code": "000000"})
	if resp.StatusCode != 401 {
		t.Fatalf("wrong code: status %d", resp.StatusCode)
	}
	code, _ := auth.GenerateTOTP(secret, auth.CurrentStep(time.Now()))
	resp, out := postJSON(t, ta, "/api/auth/totp", map[string]string{"challenge": ch, "code": code})
	if resp.StatusCode != 200 || out["csrf"] == nil {
		t.Fatalf("correct code after one miss should log in: %d %v", resp.StatusCode, out)
	}
	// The challenge is single-use after success.
	resp, _ = postJSON(t, ta, "/api/auth/totp", map[string]string{"challenge": ch, "code": code})
	if resp.StatusCode != 401 {
		t.Fatalf("reused challenge: status %d", resp.StatusCode)
	}

	ch2 := totpChallenge(t, ta)
	for i := 0; i < auth.MaxChallengeAttempts; i++ {
		postJSON(t, ta, "/api/auth/totp", map[string]string{"challenge": ch2, "code": "000001"})
	}
	resp, _ = postJSON(t, ta, "/api/auth/totp", map[string]string{"challenge": ch2, "code": code})
	if resp.StatusCode == 200 {
		t.Fatal("challenge should be destroyed after max attempts")
	}
}

// An attacker who knows the password can mint fresh challenges forever; the
// per-user TOTP limiter must still lock them out, and a fresh password login
// must not reset it.
func TestTOTP_BruteForceAcrossChallengesIsRateLimited(t *testing.T) {
	ta := newTestApp(t)
	ta.App.Limiter = auth.NewLoginLimiter(5, time.Minute)
	enableTOTP(t, ta, "alice")

	limited := false
	for i := 0; i < 12 && !limited; i++ {
		ch := totpChallenge(t, ta)
		resp, _ := postJSON(t, ta, "/api/auth/totp", map[string]string{"challenge": ch, "code": "123456"})
		if resp.StatusCode == http.StatusTooManyRequests {
			limited = true
			if resp.Header.Get("Retry-After") == "" {
				t.Fatal("429 without Retry-After")
			}
		}
	}
	if !limited {
		t.Fatal("TOTP guesses across fresh challenges were never rate limited")
	}
}

// Behind a reverse proxy the browser's Origin differs from the Host the
// backend sees; FERRY_ORIGINS must make the terminal WebSocket work there,
// exactly like it does for REST calls.
func TestTerminalWS_ConfiguredOriginAccepted(t *testing.T) {
	ta := newTestApp(t)
	ta.App.Cfg.Origins = []string{"https://files.example.com"}
	cookie, csrf := ta.login(t, "alice")
	wsURL := createTerminalAndWSURL(t, ta, cookie, csrf)

	header := http.Header{}
	header.Set("Origin", "https://files.example.com")
	header.Set("Cookie", "ferry_session="+cookie)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		t.Fatalf("configured origin rejected: %v", err)
	}
	defer conn.CloseNow()
	if err := conn.Write(ctx, websocket.MessageBinary, []byte("echo ferry-origin-ok\n")); err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	for !strings.Contains(got.String(), "ferry-origin-ok\r\n") && !strings.Contains(got.String(), "ferry-origin-ok\n") {
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatalf("read: %v (so far %q)", err, got.String())
		}
		got.Write(data)
		if strings.Count(got.String(), "ferry-origin-ok") >= 2 {
			break
		}
	}
}

// read_only users never get a shell: a shell would bypass every filesystem
// restriction read_only promises.
func TestReadOnlyUserHasNoTerminal(t *testing.T) {
	ta := newTestApp(t)
	cookie, csrf := ta.login(t, "bob") // bob: read_only=true, can_terminal=true
	resp := ta.do(t, "POST", "/api/terminals", cookie, csrf, []byte(`{"cols":80,"rows":24}`))
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("read-only user created a terminal: status %d", resp.StatusCode)
	}
	resp = ta.do(t, "GET", "/api/auth/me", cookie, "", nil)
	defer resp.Body.Close()
	var me struct {
		Capabilities struct {
			Terminal bool `json:"terminal"`
		} `json:"capabilities"`
	}
	json.NewDecoder(resp.Body).Decode(&me)
	if me.Capabilities.Terminal {
		t.Fatal("me.capabilities.terminal should be false for read-only users")
	}
}
