//go:build windows

package fsx

import "io/fs"

func (f *FS) accessCheck(rel string, fi fs.FileInfo) (readable, writable bool) {
	return true, true
}
