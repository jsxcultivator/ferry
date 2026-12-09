//go:build !windows

// Terminal session manager: real PTYs via creack/pty, scrollback ring
// buffer, idle-detach timeout, process-group kill with escalating signals,
// and per-user/global caps. internal/httpapi's WebSocket handler owns
// Origin/cookie/CSRF checks; this package only knows about Conn.
package terminal

import (
	"bufio"
	cryptorand "crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"
)

const ringSize = 256 * 1024

// ringBuffer is a fixed-size, thread-safe circular byte buffer used for
// scrollback replay on (re)attach.
type ringBuffer struct {
	mu   sync.Mutex
	buf  []byte
	pos  int
	full bool
}

func newRingBuffer(size int) *ringBuffer { return &ringBuffer{buf: make([]byte, size)} }

func (r *ringBuffer) Write(p []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := len(r.buf)
	if n == 0 {
		return
	}
	if len(p) >= n {
		copy(r.buf, p[len(p)-n:])
		r.pos = 0
		r.full = true
		return
	}
	for _, b := range p {
		r.buf[r.pos] = b
		r.pos = (r.pos + 1) % n
		if r.pos == 0 {
			r.full = true
		}
	}
}

func (r *ringBuffer) Snapshot() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.full {
		return append([]byte{}, r.buf[:r.pos]...)
	}
	out := make([]byte, len(r.buf))
	copy(out, r.buf[r.pos:])
	copy(out[len(r.buf)-r.pos:], r.buf[:r.pos])
	return out
}

type session struct {
	Session
	mu           sync.Mutex
	cmd          *exec.Cmd
	ptmx         *os.File
	ring         *ringBuffer
	conn         Conn
	connGen      uint64
	lastDetachAt time.Time
	exitCode     *int
	killedAt     time.Time
	removeAt     time.Time
}

// UnixManager is the real, Linux implementation of terminal.Manager.
type UnixManager struct {
	cfg      Config
	mu       sync.Mutex
	sessions map[string]*session
	stopCh   chan struct{}
	wg       sync.WaitGroup
}

func NewManager(cfg Config) *UnixManager {
	m := &UnixManager{cfg: cfg, sessions: map[string]*session{}, stopCh: make(chan struct{})}
	m.wg.Add(1)
	go m.reaper()
	return m
}

// Shells lists usable shells from /etc/shells (existing + executable), plus
// the configured default.
func (m *UnixManager) Shells() (shells []string, def string) {
	data, err := os.ReadFile("/etc/shells")
	if err == nil {
		sc := bufio.NewScanner(strings.NewReader(string(data)))
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if isExecutable(line) {
				shells = append(shells, line)
			}
		}
	}
	def = m.cfg.DefaultShell
	if !contains(shells, def) {
		if isExecutable(def) {
			shells = append([]string{def}, shells...)
		} else if isExecutable("/bin/sh") {
			def = "/bin/sh"
			if !contains(shells, def) {
				shells = append(shells, def)
			}
		}
	}
	return shells, def
}

func isExecutable(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() {
		return false
	}
	return fi.Mode()&0111 != 0
}

func contains(ss []string, s string) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

func (m *UnixManager) List(userID int64) []Session {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Session
	for _, s := range m.sessions {
		if s.UserID != userID {
			continue
		}
		s.mu.Lock()
		out = append(out, s.Session)
		s.mu.Unlock()
	}
	return out
}

// Create starts a new PTY session. cwd must already be a resolved, real
// absolute path inside the user's root (resolved by the caller via fsx);
// this package does not re-validate it, by design (the terminal is a
// deliberate hole in the filesystem sandbox, see ARCHITECTURE.md).
func (m *UnixManager) Create(userID int64, shell, cwd string, cols, rows int) (*Session, error) {
	shells, def := m.Shells()
	if shell == "" {
		shell = def
	}
	if !contains(shells, shell) {
		return nil, fmt.Errorf("shell %q is not in the allowed list", shell)
	}

	m.mu.Lock()
	total := len(m.sessions)
	perUser := 0
	for _, s := range m.sessions {
		if s.UserID == userID {
			perUser++
		}
	}
	if total >= m.cfg.MaxTotal {
		m.mu.Unlock()
		return nil, fmt.Errorf("global terminal limit reached")
	}
	if perUser >= m.cfg.MaxPerUser {
		m.mu.Unlock()
		return nil, fmt.Errorf("per-user terminal limit reached")
	}
	m.mu.Unlock()

	id, err := randomHex(16)
	if err != nil {
		return nil, err
	}

	env := minimalEnv(shell)
	cmd := exec.Command(shell)
	cmd.Dir = cwd
	cmd.Env = env

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: uint16(rows), Cols: uint16(cols)})
	if err != nil {
		return nil, err
	}

	s := &session{
		Session: Session{
			ID: id, UserID: userID, Shell: shell, Title: shell, CWDLabel: cwd,
			CreatedAt: time.Now().UTC(),
		},
		cmd: cmd, ptmx: ptmx, ring: newRingBuffer(ringSize), lastDetachAt: time.Now(),
	}
	m.mu.Lock()
	m.sessions[id] = s
	m.mu.Unlock()

	m.wg.Add(1)
	go m.pump(s)

	s.mu.Lock()
	out := s.Session
	s.mu.Unlock()
	return &out, nil
}

func minimalEnv(shell string) []string {
	home := os.Getenv("HOME")
	user := os.Getenv("USER")
	return []string{
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		"HOME=" + home,
		"USER=" + user,
		"SHELL=" + shell,
		"PATH=" + defaultPath(),
		"LANG=" + envOr("LANG", "C.UTF-8"),
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func defaultPath() string {
	if p := os.Getenv("PATH"); p != "" {
		return p
	}
	return "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
}

// pump reads PTY output into the ring buffer and, if attached, forwards it
// live; it exits when the shell process exits.
func (m *UnixManager) pump(s *session) {
	defer m.wg.Done()
	buf := make([]byte, 32*1024)
	for {
		n, err := s.ptmx.Read(buf)
		if n > 0 {
			chunk := append([]byte{}, buf[:n]...)
			s.ring.Write(chunk)
			s.mu.Lock()
			c := s.conn
			s.mu.Unlock()
			if c != nil {
				_ = c.WriteBinary(chunk)
			}
		}
		if err != nil {
			break
		}
	}
	code := waitExitCode(s.cmd)
	s.mu.Lock()
	s.Exited = true
	s.exitCode = &code
	s.removeAt = time.Now().Add(60 * time.Second)
	c := s.conn
	s.mu.Unlock()
	if c != nil {
		payload, _ := json.Marshal(map[string]any{"type": "exit", "code": code})
		_ = c.WriteText(payload)
	}
}

func waitExitCode(cmd *exec.Cmd) int {
	err := cmd.Wait()
	if err == nil {
		return 0
	}
	if ee, ok := err.(*exec.ExitError); ok {
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok {
			if ws.Signaled() {
				return 128 + int(ws.Signal())
			}
			return ws.ExitStatus()
		}
	}
	return -1
}

// Attach wires a WebSocket connection to session id, replacing any existing
// attachment (closed with code 4001). It blocks until the connection closes
// or the session exits.
func (m *UnixManager) Attach(userID int64, id string, conn Conn) error {
	m.mu.Lock()
	s, ok := m.sessions[id]
	m.mu.Unlock()
	if !ok || s.UserID != userID {
		return fmt.Errorf("no such session")
	}

	s.mu.Lock()
	if s.conn != nil {
		old := s.conn
		go old.CloseWithReason(4001, "replaced")
	}
	s.conn = conn
	s.Attached = true
	s.connGen++
	myGen := s.connGen
	exited := s.Exited
	snapshot := s.ring.Snapshot()
	s.mu.Unlock()

	if len(snapshot) > 0 {
		_ = conn.WriteBinary(snapshot)
	}
	if exited {
		code := 0
		if s.exitCode != nil {
			code = *s.exitCode
		}
		payload, _ := json.Marshal(map[string]any{"type": "exit", "code": code})
		_ = conn.WriteText(payload)
	}

	defer func() {
		s.mu.Lock()
		if s.connGen == myGen {
			s.conn = nil
			s.Attached = false
			s.lastDetachAt = time.Now()
		}
		s.mu.Unlock()
	}()

	for {
		isBinary, data, err := conn.ReadMessage()
		if err != nil {
			return nil
		}
		s.mu.Lock()
		stillCurrent := s.connGen == myGen
		s.mu.Unlock()
		if !stillCurrent {
			return nil // replaced by a newer attachment
		}
		if isBinary {
			_, _ = s.ptmx.Write(data)
			continue
		}
		var ctl struct {
			Type string `json:"type"`
			Cols int    `json:"cols"`
			Rows int    `json:"rows"`
		}
		if json.Unmarshal(data, &ctl) == nil && ctl.Type == "resize" && ctl.Cols > 0 && ctl.Rows > 0 {
			_ = pty.Setsize(s.ptmx, &pty.Winsize{Rows: uint16(ctl.Rows), Cols: uint16(ctl.Cols)})
		}
	}
}

// Kill terminates a session's process group (SIGHUP -> SIGTERM -> SIGKILL)
// and removes it. Only the owner may kill their own session (enforced by
// the caller checking UserID via List/lookup before calling, mirrored here
// defensively).
func (m *UnixManager) Kill(userID int64, id string) error {
	m.mu.Lock()
	s, ok := m.sessions[id]
	if ok && s.UserID == userID {
		delete(m.sessions, id)
	}
	m.mu.Unlock()
	if !ok || s.UserID != userID {
		return fmt.Errorf("no such session")
	}
	m.killSession(s)
	return nil
}

func (m *UnixManager) killSession(s *session) {
	pid := s.cmd.Process.Pid
	_ = syscall.Kill(-pid, syscall.SIGHUP)
	time.Sleep(200 * time.Millisecond)
	if !processAlive(pid) {
		_ = s.ptmx.Close()
		return
	}
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	time.Sleep(500 * time.Millisecond)
	if !processAlive(pid) {
		_ = s.ptmx.Close()
		return
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL)
	_ = s.ptmx.Close()
}

func processAlive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}

// reaper periodically enforces idle-detach timeouts and removes sessions
// that exited more than 60s ago.
func (m *UnixManager) reaper() {
	defer m.wg.Done()
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-m.stopCh:
			return
		case <-t.C:
			now := time.Now()
			m.mu.Lock()
			var toKill, toRemove []*session
			for id, s := range m.sessions {
				s.mu.Lock()
				idle := !s.Attached && now.Sub(s.lastDetachAt) > m.cfg.IdleTimeout
				exitedLongAgo := s.Exited && !s.removeAt.IsZero() && now.After(s.removeAt)
				s.mu.Unlock()
				if idle && !s.Exited {
					toKill = append(toKill, s)
				}
				if exitedLongAgo {
					toRemove = append(toRemove, s)
					delete(m.sessions, id)
				}
			}
			m.mu.Unlock()
			for _, s := range toKill {
				go m.killSession(s)
			}
			_ = toRemove
		}
	}
}

// Shutdown kills every session and stops the reaper. Used on SIGINT/SIGTERM.
func (m *UnixManager) Shutdown() {
	close(m.stopCh)
	m.mu.Lock()
	sessions := make([]*session, 0, len(m.sessions))
	for _, s := range m.sessions {
		sessions = append(sessions, s)
	}
	m.sessions = map[string]*session{}
	m.mu.Unlock()
	for _, s := range sessions {
		m.killSession(s)
	}
	m.wg.Wait()
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := cryptorand.Read(b); err != nil {
		return "", err
	}
	const hextable = "0123456789abcdef"
	out := make([]byte, n*2)
	for i, c := range b {
		out[i*2] = hextable[c>>4]
		out[i*2+1] = hextable[c&0xF]
	}
	return string(out), nil
}
