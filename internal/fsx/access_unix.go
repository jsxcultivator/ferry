//go:build !windows

package fsx

import (
	"io/fs"
	"path/filepath"

	"golang.org/x/sys/unix"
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
	full := filepath.Join(f.rootDir, rel)
	// AT_EACCESS checks with the effective identity and capabilities, so
	// a Ferry granted CAP_DAC_OVERRIDE (whole-server mode) sees what it can
	// really do. Plain access(2) ignores capabilities for non-root users.
	readable = unix.Faccessat(unix.AT_FDCWD, full, unix.R_OK, unix.AT_EACCESS) == nil
	writable = unix.Faccessat(unix.AT_FDCWD, full, unix.W_OK, unix.AT_EACCESS) == nil
	return
}
