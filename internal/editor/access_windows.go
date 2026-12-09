//go:build windows

package editor

import (
	"io/fs"

	"github.com/jsxcultivator/ferry/internal/fsx"
)

func ownership(fi fs.FileInfo) (uid, gid int, ok bool) { return 0, 0, false }

func fileAccess(f *fsx.FS, rel string, fi fs.FileInfo) (readable, writable bool) { return true, true }
