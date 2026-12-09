//go:build windows

package fsx

import "io/fs"

// statOwnership is a stub on Windows (no uid/gid concept); it lets the
// module build there even though ferry only ships for Linux.
func statOwnership(fi fs.FileInfo) (uid, gid int, ok bool) {
	return 0, 0, false
}
