package httpapi

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestFSList_20kEntries_HTTPLatency drives GET /api/fs/list through the
// real production handler chain (httptest.Server + NewRouter, same as
// every other test in this package) against a 20k-entry directory, and
// reports the wall-clock latency of the first ("cold") request for each
// sort key plus a follow-up ("warm", process-wide list-cache hit) request.
// This is the "via the HTTP endpoint" half of the listing performance
// measurement asked for alongside the fsx.BenchmarkList20k Go benchmark;
// it is a Test (not a Benchmark) because the interesting number is the
// absolute latency of one real request, not a throughput loop, and
// go test -v surfaces it with t.Logf without needing a long-lived server
// process outside the test (which is awkward to keep alive on the shared
// test box across SSH sessions).
func TestFSList_20kEntries_HTTPLatency(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping 20k-entry HTTP listing latency test in -short mode")
	}
	ta := newTestApp(t)
	cookie, csrf := ta.login(t, "alice")

	const n = 20000
	for i := 1; i <= n; i++ {
		if err := os.WriteFile(filepath.Join(ta.Root, fmt.Sprintf("file_%d.txt", i)), []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	client := ta.Server.Client()
	timeGet := func(path string) (time.Duration, int) {
		req, _ := http.NewRequest("GET", ta.Server.URL+path, nil)
		req.AddCookie(&http.Cookie{Name: "ferry_session", Value: cookie})
		req.Header.Set("Origin", ta.Server.URL)
		start := time.Now()
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return time.Since(start), resp.StatusCode
	}
	_ = csrf

	for _, sortKey := range []string{"name", "size", "mtime"} {
		path := "/api/fs/list?path=/&limit=500&sort=" + sortKey

		cold, status := timeGet(path)
		if status != http.StatusOK {
			t.Fatalf("sort=%s: status = %d", sortKey, status)
		}
		t.Logf("HTTP GET /api/fs/list sort=%s COLD (first page, 20k entries) = %v", sortKey, cold)

		warm, status2 := timeGet(path)
		if status2 != http.StatusOK {
			t.Fatalf("sort=%s warm: status = %d", sortKey, status2)
		}
		t.Logf("HTTP GET /api/fs/list sort=%s WARM (list-cache hit)         = %v", sortKey, warm)
	}
}
