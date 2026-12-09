//go:build !windows

package fsx

import (
	"io/fs"
	"syscall"
)

// accessCheck does a best-effort access(2)-style readable/writable check
// for the ferry process's effective identity, via the already-open root fd
// plus the relative path (faccessat semantics through /proc/self/fd would
// also work, but Access against the opened directory fd's path is simpler
// and avoids a /proc dependency on minimal containers).
func (f *FS) accessCheck(rel string, fi fs.FileInfo) (readable, writable bool) {
	// For symlinks we report access for the link itself conservatively:
	// unix symlinks are effectively always traversible, so just surface
	// the parent directory's practical ability to read/write through it.
	full := f.rootDir + "/" + rel
	if rel == "." {
		full = f.rootDir
	}
	readable = syscall.Access(full, 0x4) == nil // R_OK
	writable = syscall.Access(full, 0x2) == nil // W_OK
	return
}
