//go:build windows

package fsx

import "github.com/jsxcultivator/ferry/internal/apierr"

// Chown is unsupported on Windows (ferry only ships for Linux; this stub
// exists purely so the module builds there).
func (f *FS) Chown(virt, owner, group string, recursive bool) (Entry, error) {
	return Entry{}, apierr.New(apierr.Unsupported, "chown is not supported on this platform")
}
