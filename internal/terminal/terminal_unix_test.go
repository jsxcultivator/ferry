//go:build !windows

package terminal

import (
	"encoding/json"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// fakeConn is an in-memory terminal.Conn for tests: it records every write
// and lets the test feed input via In.
type fakeConn struct {
	mu     sync.Mutex
	writes [][]byte
	texts  [][]byte
	In     chan struct {
		bin  bool
		data []byte
	}
	closed    bool
	closeCode int
}

func newFakeConn() *fakeConn {
	return &fakeConn{In: make(chan struct {
		bin  bool
		data []byte
	}, 16)}
}

func (f *fakeConn) ReadMessage() (bool, []byte, error) {
	msg, ok := <-f.In
	if !ok {
		return false, nil, errClosed
	}
	return msg.bin, msg.data, nil
}

func (f *fakeConn) WriteBinary(data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writes = append(f.writes, append([]byte{}, data...))
	return nil
}

func (f *fakeConn) WriteText(data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.texts = append(f.texts, append([]byte{}, data...))
	return nil
}

func (f *fakeConn) CloseWithReason(code int, reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	f.closeCode = code
	close(f.In)
	return nil
}

func (f *fakeConn) outputContains(sub string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	var all []byte
	for _, w := range f.writes {
		all = append(all, w...)
	}
	return strings.Contains(string(all), sub)
}

type sentinelErr struct{}

func (sentinelErr) Error() string { return "closed" }

var errClosed = sentinelErr{}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("condition not met before timeout")
}

func testManager(t *testing.T) *UnixManager {
	m := NewManager(Config{DefaultShell: "/bin/sh", MaxPerUser: 4, MaxTotal: 8, IdleTimeout: time.Hour})
	t.Cleanup(m.Shutdown)
	return m
}

func TestTerminal_CreateRunEchoAndAttach(t *testing.T) {
	m := testManager(t)
	s, err := m.Create(1, "/bin/sh", "/tmp", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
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
	}{true, []byte("echo hi_from_test\n")}

	waitFor(t, 5*time.Second, func() bool { return conn.outputContains("hi_from_test") })
	conn.CloseWithReason(1000, "test done")
	<-done
	m.Kill(1, s.ID)
}

func TestTerminal_Resize(t *testing.T) {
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
	resize, _ := json.Marshal(map[string]any{"type": "resize", "cols": 120, "rows": 40})
	conn.In <- struct {
		bin  bool
		data []byte
	}{false, resize}
	conn.In <- struct {
		bin  bool
		data []byte
	}{true, []byte("stty size\n")}
	waitFor(t, 5*time.Second, func() bool { return conn.outputContains("40 120") })
	conn.CloseWithReason(1000, "done")
	<-done
}

func TestTerminal_DeleteKillsProcessGroup(t *testing.T) {
	m := testManager(t)
	s, err := m.Create(1, "/bin/sh", "/tmp", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	sess := m.sessions[s.ID]
	m.mu.Unlock()
	pid := sess.cmd.Process.Pid

	if err := m.Kill(1, s.ID); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, func() bool { return syscall.Kill(pid, 0) != nil })
}

func TestTerminal_OtherUserCannotAttach(t *testing.T) {
	m := testManager(t)
	s, err := m.Create(1, "/bin/sh", "/tmp", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Kill(1, s.ID)
	conn := newFakeConn()
	if err := m.Attach(2, s.ID, conn); err == nil {
		t.Fatal("expected attach by a different user to fail")
	}
	if err := m.Kill(2, s.ID); err == nil {
		t.Fatal("expected kill by a different user to fail")
	}
}

func TestTerminal_CapEnforcement(t *testing.T) {
	m := NewManager(Config{DefaultShell: "/bin/sh", MaxPerUser: 2, MaxTotal: 8, IdleTimeout: time.Hour})
	t.Cleanup(m.Shutdown)
	var ids []string
	for i := 0; i < 2; i++ {
		s, err := m.Create(9, "/bin/sh", "/tmp", 80, 24)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, s.ID)
	}
	if _, err := m.Create(9, "/bin/sh", "/tmp", 80, 24); err == nil {
		t.Fatal("expected per-user cap to reject the 3rd session")
	}
	for _, id := range ids {
		m.Kill(9, id)
	}
}

func TestTerminal_ShellNotWhitelisted(t *testing.T) {
	m := testManager(t)
	if _, err := m.Create(1, "/not/a/real/shell", "/tmp", 80, 24); err == nil {
		t.Fatal("expected rejection of a non-whitelisted shell")
	}
}

func TestTerminal_ReplacedAttachment(t *testing.T) {
	m := testManager(t)
	s, err := m.Create(1, "/bin/sh", "/tmp", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Kill(1, s.ID)

	conn1 := newFakeConn()
	done1 := make(chan struct{})
	go func() { m.Attach(1, s.ID, conn1); close(done1) }()
	time.Sleep(100 * time.Millisecond)

	conn2 := newFakeConn()
	done2 := make(chan struct{})
	go func() { m.Attach(1, s.ID, conn2); close(done2) }()

	waitFor(t, 2*time.Second, func() bool {
		conn1.mu.Lock()
		defer conn1.mu.Unlock()
		return conn1.closed && conn1.closeCode == 4001
	})
	conn2.CloseWithReason(1000, "done")
	<-done2
}

func TestTerminal_ShutdownLeavesNoOrphans(t *testing.T) {
	m := NewManager(Config{DefaultShell: "/bin/sh", MaxPerUser: 4, MaxTotal: 8, IdleTimeout: time.Hour})
	s, err := m.Create(1, "/bin/sh", "/tmp", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	pid := m.sessions[s.ID].cmd.Process.Pid
	m.mu.Unlock()
	m.Shutdown()
	waitFor(t, 3*time.Second, func() bool { return syscall.Kill(pid, 0) != nil })
}
