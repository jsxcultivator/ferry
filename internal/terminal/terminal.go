// Package terminal manages PTY sessions for the web terminal: a session
// manager (creack/pty), a scrollback ring buffer, and a WebSocket bridge.
// Build-tagged out on windows (see terminal_windows.go); ferry only ships
// shells for Linux.
package terminal

import (
	"time"
)

// Session is the platform-neutral view of a terminal session used by
// internal/httpapi, so handlers compile and type-check on every OS.
type Session struct {
	ID        string
	UserID    int64
	Shell     string
	Title     string
	CWDLabel  string
	CreatedAt time.Time
	Attached  bool
	Exited    bool
}

// Manager is implemented differently per-OS; see terminal_unix.go (real
// PTYs) and terminal_windows.go (disabled stub).
type Manager interface {
	Shells() (shells []string, def string)
	List(userID int64) []Session
	Create(userID int64, shell, cwd string, cols, rows int) (*Session, error)
	Kill(userID int64, id string) error
	Attach(userID int64, id string, conn Conn) error
	Shutdown()
}

// Conn is the minimal WebSocket surface the manager needs; implemented by
// internal/httpapi's coder/websocket wrapper so this package has no HTTP
// dependency.
type Conn interface {
	// ReadMessage returns (isBinary, data, err). err == io.EOF-like on close.
	ReadMessage() (bool, []byte, error)
	WriteBinary(data []byte) error
	WriteText(data []byte) error
	CloseWithReason(code int, reason string) error
}

// Config configures a Manager, platform-neutral so cmd/ferry never needs
// build tags of its own.
type Config struct {
	DefaultShell string
	MaxPerUser   int
	MaxTotal     int
	IdleTimeout  time.Duration
}
