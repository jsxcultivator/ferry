//go:build !windows

package fsx

import (
	"io/fs"
	"syscall"
)

// statOwnership extracts uid/gid from a FileInfo's underlying syscall stat
// structure. Unix-only; see entry_windows.go for the stub.
func statOwnership(fi fs.FileInfo) (uid, gid int, ok bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return 0, 0, false
	}
	return int(st.Uid), int(st.Gid), true
}
