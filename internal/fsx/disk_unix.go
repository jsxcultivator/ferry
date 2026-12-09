//go:build !windows

package fsx

import "syscall"

// DiskUsage reports total/free/used bytes for the filesystem containing the
// user's root, via statfs(2).
func (f *FS) DiskUsage() (total, free, used uint64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(f.rootDir, &st); err != nil {
		return 0, 0, 0, err
	}
	bsize := uint64(st.Bsize)
	total = st.Blocks * bsize
	free = st.Bfree * bsize
	used = total - free
	return total, free, used, nil
}
