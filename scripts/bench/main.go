// Command bench exercises a running Ferry instance to produce the numbers
// in docs/BENCHMARKS.md. Stdlib only, no external dependencies.
//
// Usage:
//
//	go run ./scripts/bench -addr 127.0.0.1:8080 -user admin -pass secret -root /srv/ferry \
//	    -listdir /path/with/20k/entries -size 1073741824 -sessions 8
//
// It logs in once, reuses the session cookie + CSRF token for every
// request, and prints timing for each phase as it goes.
package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"strings"
	"sync"
	"time"
)

type loginResp struct {
	CSRF string `json:"csrf"`
}

type client struct {
	base string
	hc   *http.Client
	csrf string
}

func newClient(base, user, pass string) (*client, error) {
	jar, _ := cookiejar.New(nil)
	hc := &http.Client{Jar: jar, Timeout: 2 * time.Minute}
	c := &client{base: base, hc: hc}

	body, _ := json.Marshal(map[string]string{"username": user, "password": pass})
	req, _ := http.NewRequest("POST", base+"/api/auth/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", base)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("login failed: %s: %s", resp.Status, b)
	}
	var lr loginResp
	if err := json.NewDecoder(resp.Body).Decode(&lr); err != nil {
		return nil, err
	}
	c.csrf = lr.CSRF
	return c, nil
}

func (c *client) do(method, path string, body io.Reader, extra func(*http.Request)) (*http.Response, error) {
	req, err := http.NewRequest(method, c.base+path, body)
	if err != nil {
		return nil, err
	}
	if method != "GET" && method != "HEAD" {
		req.Header.Set("X-Ferry-CSRF", c.csrf)
	}
	req.Header.Set("Origin", c.base)
	if extra != nil {
		extra(req)
	}
	return c.hc.Do(req)
}

func timeit(name string, fn func() error) {
	start := time.Now()
	err := fn()
	elapsed := time.Since(start)
	if err != nil {
		fmt.Printf("%-32s FAILED after %v: %v\n", name, elapsed, err)
		return
	}
	fmt.Printf("%-32s %v\n", name, elapsed)
}

// benchListPage measures listing a single page at the given offset, used to
// separately report first-page (cold, pays for the lstat+sort pass) vs.
// subsequent-page (served from the process-wide lite-listing cache) latency.
func benchListPage(c *client, dir string, offset int) error {
	resp, err := c.do("GET", fmt.Sprintf("/api/fs/list?path=%s&limit=500&offset=%d", dir, offset), nil, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != 200 {
		return fmt.Errorf("status %s", resp.Status)
	}
	return nil
}

func benchUpload(c *client, dir, name string, size int64) error {
	initBody, _ := json.Marshal(map[string]any{"dir": dir, "name": name, "size": size, "conflict": "overwrite"})
	resp, err := c.do("POST", "/api/uploads", bytes.NewReader(initBody), func(r *http.Request) { r.Header.Set("Content-Type", "application/json") })
	if err != nil {
		return err
	}
	var init struct {
		ID        string `json:"id"`
		ChunkSize int64  `json:"chunk_size"`
	}
	json.NewDecoder(resp.Body).Decode(&init)
	resp.Body.Close()
	if init.ID == "" {
		return fmt.Errorf("upload init returned no id")
	}

	chunk := make([]byte, init.ChunkSize)
	rand.Read(chunk[:min(len(chunk), 4096)]) // a little entropy, rest zero is fine for timing
	var offset int64
	for offset < size {
		n := init.ChunkSize
		if size-offset < n {
			n = size - offset
		}
		resp, err := c.do("PUT", fmt.Sprintf("/api/uploads/%s?offset=%d", init.ID, offset), bytes.NewReader(chunk[:n]), func(r *http.Request) {
			r.Header.Set("Content-Type", "application/octet-stream")
		})
		if err != nil {
			return err
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			return fmt.Errorf("chunk upload status %s at offset %d", resp.Status, offset)
		}
		offset += n
	}
	resp, err = c.do("POST", "/api/uploads/"+init.ID+"/complete", nil, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != 201 && resp.StatusCode != 200 {
		return fmt.Errorf("complete status %s", resp.Status)
	}
	return nil
}

func benchDownload(c *client, path string) error {
	resp, err := c.do("GET", "/api/fs/download?path="+path, nil, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	n, err := io.Copy(io.Discard, resp.Body)
	if err != nil {
		return err
	}
	fmt.Printf("  downloaded %d bytes\n", n)
	if resp.StatusCode != 200 {
		return fmt.Errorf("status %s", resp.Status)
	}
	return nil
}

func benchTerminals(c *client, n int) error {
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			body, _ := json.Marshal(map[string]any{"cols": 80, "rows": 24})
			resp, err := c.do("POST", "/api/terminals", bytes.NewReader(body), func(r *http.Request) { r.Header.Set("Content-Type", "application/json") })
			if err != nil {
				errs[idx] = err
				return
			}
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode != 201 {
				errs[idx] = fmt.Errorf("status %s", resp.Status)
			}
		}(i)
	}
	wg.Wait()
	for _, e := range errs {
		if e != nil {
			return e
		}
	}
	fmt.Printf("  opened %d terminal sessions. Check RSS now with:\n", n)
	fmt.Printf("  ps -o rss,cmd -p $(pgrep -f 'ferry serve' | head -1)\n")
	return nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "ferry host:port")
	useTLS := flag.Bool("tls", false, "use https instead of http")
	user := flag.String("user", "", "username")
	pass := flag.String("pass", "", "password")
	listDir := flag.String("listdir", "/", "virtual dir with ~20k entries to list")
	uploadDir := flag.String("uploaddir", "/", "virtual dir to upload the test file into")
	size := flag.Int64("size", 1<<30, "upload/download size in bytes (default 1 GiB)")
	sessions := flag.Int("sessions", 8, "number of concurrent terminal sessions to open")
	flag.Parse()

	if *user == "" || *pass == "" {
		fmt.Fprintln(os.Stderr, "usage: bench -addr host:port -user U -pass P [-listdir DIR] [-size N] [-sessions N]")
		os.Exit(2)
	}

	scheme := "http"
	if *useTLS {
		scheme = "https"
	}
	base := scheme + "://" + *addr

	c, err := newClient(base, *user, *pass)
	if err != nil {
		fmt.Fprintln(os.Stderr, "login:", err)
		os.Exit(1)
	}

	fmt.Printf("Ferry benchmark against %s\n\n", base)

	timeit(fmt.Sprintf("list %s (first page, cold)", *listDir), func() error { return benchListPage(c, *listDir, 0) })
	timeit(fmt.Sprintf("list %s (2nd page, cached)", *listDir), func() error { return benchListPage(c, *listDir, 500) })
	timeit(fmt.Sprintf("list %s (3rd page, cached)", *listDir), func() error { return benchListPage(c, *listDir, 1000) })

	uploadPath := strings.TrimRight(*uploadDir, "/") + "/bench-upload.bin"
	timeit(fmt.Sprintf("upload %d bytes", *size), func() error { return benchUpload(c, *uploadDir, "bench-upload.bin", *size) })
	timeit(fmt.Sprintf("download %d bytes", *size), func() error { return benchDownload(c, uploadPath) })
	timeit(fmt.Sprintf("open %d terminal sessions", *sessions), func() error { return benchTerminals(c, *sessions) })
}
