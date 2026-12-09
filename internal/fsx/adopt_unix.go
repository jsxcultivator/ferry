//go:build !windows

package fsx

import (
	"os"
	"path/filepath"
	"syscall"
)

func adoptParentOwner(full string) {
	pfi, err := os.Stat(filepath.Dir(full))
	if err != nil {
		return
	}
	st, ok := pfi.Sys().(*syscall.Stat_t)
	if !ok {
		return
	}
	uid, gid := int(st.Uid), int(st.Gid)
	if uid == os.Geteuid() && gid == os.Getegid() {
		return
	}
	_ = os.Lchown(full, uid, gid)
}
