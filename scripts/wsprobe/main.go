// Command wsprobe logs in to a running Ferry instance, opens a terminal via
// the HTTP API, attaches to its WebSocket, runs `id`, and prints the output.
// Used by deploy verification to prove the PTY works under systemd/Docker
// hardening. Not part of the shipped product.
//
// Usage: wsprobe <baseURL> <username> <password>
package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"strings"
	"time"

	"github.com/coder/websocket"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "usage: wsprobe <baseURL> <username> <password>")
		os.Exit(2)
	}
	base := strings.TrimRight(os.Args[1], "/")
	user, pass := os.Args[2], os.Args[3]

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 15 * time.Second}
	// WSPROBE_INSECURE=1 accepts Ferry's self-signed certificate (test use only).
	if os.Getenv("WSPROBE_INSECURE") == "1" {
		client.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}} //nolint:gosec // test probe
	}
	probeCmd := os.Getenv("WSPROBE_CMD")
	if probeCmd == "" {
		probeCmd = "id"
	}

	// 1. login
	loginBody, _ := json.Marshal(map[string]string{"username": user, "password": pass})
	req, _ := http.NewRequest("POST", base+"/api/auth/login", bytes.NewReader(loginBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", base)
	resp, err := client.Do(req)
	must(err)
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "login failed: %d %s\n", resp.StatusCode, b)
		os.Exit(1)
	}
	var loginResp struct {
		CSRF string `json:"csrf"`
	}
	must(json.NewDecoder(resp.Body).Decode(&loginResp))
	resp.Body.Close()
	fmt.Println("login OK, csrf:", loginResp.CSRF[:8]+"...")

	// 2. create terminal
	createBody := []byte(`{"shell":"/bin/bash","cols":80,"rows":24}`)
	req, _ = http.NewRequest("POST", base+"/api/terminals", bytes.NewReader(createBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", base)
	req.Header.Set("X-Ferry-CSRF", loginResp.CSRF)
	resp, err = client.Do(req)
	must(err)
	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "create terminal failed: %d %s\n", resp.StatusCode, b)
		os.Exit(1)
	}
	var created struct {
		ID string `json:"id"`
	}
	must(json.NewDecoder(resp.Body).Decode(&created))
	resp.Body.Close()
	fmt.Println("terminal created:", created.ID)

	// 3. websocket attach
	wsBase := "ws" + strings.TrimPrefix(base, "http")
	wsURL := wsBase + "/api/terminals/" + created.ID + "/ws"
	u, _ := client.Jar.(*cookiejar.Jar), (*http.Request)(nil)
	_ = u
	header := http.Header{}
	header.Set("Origin", base)
	// pull session cookie from jar
	parsedURL, _ := http.NewRequest("GET", base, nil)
	for _, c := range client.Jar.Cookies(parsedURL.URL) {
		header.Add("Cookie", c.Name+"="+c.Value)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, wsResp, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{HTTPHeader: header, HTTPClient: &http.Client{Transport: client.Transport}})
	if err != nil {
		fmt.Fprintf(os.Stderr, "ws dial failed: %v\n", err)
		if wsResp != nil {
			fmt.Fprintf(os.Stderr, "status: %d\n", wsResp.StatusCode)
		}
		os.Exit(1)
	}
	defer conn.CloseNow()
	fmt.Println("websocket connected")

	sentinel := "WSPROBE_DONE"
	must(conn.Write(ctx, websocket.MessageBinary, []byte(probeCmd+"; id; echo "+sentinel+"\n")))

	deadline := time.Now().Add(10 * time.Second)
	var got []byte
	sawUID := false
	extraReads := 0
	for time.Now().Before(deadline) {
		rctx, rcancel := context.WithTimeout(ctx, 500*time.Millisecond)
		_, data, rerr := conn.Read(rctx)
		rcancel()
		if rerr == nil {
			got = append(got, data...)
		}
		if strings.Contains(string(got), "uid=") {
			sawUID = true
		}
		if sawUID && strings.Count(string(got), sentinel) >= 1 {
			// one more short read pass to flush any trailing bytes
			extraReads++
			if extraReads > 2 {
				break
			}
		}
	}
	fmt.Println("---- terminal output ----")
	fmt.Println(string(got))
	fmt.Println("---- end ----")
	if !sawUID {
		fmt.Println("FAIL: never saw uid= in terminal output")
		os.Exit(1)
	}
	_ = conn.Close(websocket.StatusNormalClosure, "done")
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
