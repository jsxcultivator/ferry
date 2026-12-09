//go:build windows

// Windows stub so the module builds there; ferry only ships for Linux and
// the terminal feature is entirely disabled on this platform.
package terminal

import "fmt"

// WindowsManager reports the terminal feature as disabled.
type WindowsManager struct{}

func NewManager(_ Config) *WindowsManager { return &WindowsManager{} }

func (m *WindowsManager) Shells() (shells []string, def string) { return nil, "" }
func (m *WindowsManager) List(userID int64) []Session           { return nil }
func (m *WindowsManager) Create(userID int64, shell, cwd string, cols, rows int) (*Session, error) {
	return nil, fmt.Errorf("terminal is not supported on this platform")
}
func (m *WindowsManager) Kill(userID int64, id string) error { return fmt.Errorf("disabled") }
func (m *WindowsManager) Attach(userID int64, id string, conn Conn) error {
	return fmt.Errorf("disabled")
}
func (m *WindowsManager) Shutdown() {}
