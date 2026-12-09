//go:build !windows

package terminal

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestMinimalEnv_NoFerrySecrets is a real end-to-end check (not just a
// white-box look at minimalEnv): it sets a FERRY_-prefixed env var and an
// arbitrary other secret-shaped var on the *test process*, starts a real
// PTY shell session the same way the server does, runs `env` inside it,
// and asserts neither var shows up in the shell's actual environment. This
// is the server's own process env -- the one a real `ferry serve` would
// have FERRY_DB_PASSWORD or similar in -- exactly the leak the security
// review asked to rule out.
func TestMinimalEnv_NoFerrySecrets(t *testing.T) {
	os.Setenv("FERRY_TOTALLY_SECRET", "leak-me-not")
	os.Setenv("SOME_OTHER_SECRET", "also-leak-me-not")
	defer os.Unsetenv("FERRY_TOTALLY_SECRET")
	defer os.Unsetenv("SOME_OTHER_SECRET")

	m := testManager(t)
	s, err := m.Create(1, "/bin/sh", "/tmp", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Kill(1, s.ID)

	conn := newFakeConn()
	done := make(chan struct{})
	go func() {
		m.Attach(1, s.ID, conn)
		close(done)
	}()
	time.Sleep(100 * time.Millisecond)
	conn.In <- struct {
		bin  bool
		data []byte
	}{true, []byte("env\n")}

	waitFor(t, 5*time.Second, func() bool { return conn.outputContains("PATH=") })
	// Give the full `env` output a moment to flush before we snapshot it.
	time.Sleep(200 * time.Millisecond)
	conn.CloseWithReason(1000, "test done")
	<-done

	conn.mu.Lock()
	var all []byte
	for _, w := range conn.writes {
		all = append(all, w...)
	}
	conn.mu.Unlock()
	got := string(all)

	if strings.Contains(got, "FERRY_TOTALLY_SECRET") {
		t.Fatalf("terminal environment leaked FERRY_TOTALLY_SECRET:\n%s", got)
	}
	if strings.Contains(got, "SOME_OTHER_SECRET") {
		t.Fatalf("terminal environment leaked SOME_OTHER_SECRET:\n%s", got)
	}
	for _, want := range []string{"TERM=", "SHELL=", "PATH="} {
		if !strings.Contains(got, want) {
			t.Errorf("expected the minimal allowlisted env to include %s; got:\n%s", want, got)
		}
	}
}
