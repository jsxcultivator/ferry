//go:build !windows

package editor

import (
	"io/fs"
	"syscall"

	"github.com/jsxcultivator/ferry/internal/fsx"
)

func ownership(fi fs.FileInfo) (uid, gid int, ok bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return 0, 0, false
	}
	return int(st.Uid), int(st.Gid), true
}

func fileAccess(f *fsx.FS, rel string, fi fs.FileInfo) (readable, writable bool) {
	e, err := f.BuildEntry("/" + rel)
	if err != nil {
		return true, true
	}
	return e.Readable, e.Writable
}
