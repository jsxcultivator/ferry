//go:build !windows

package upload

import (
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/jsxcultivator/ferry/internal/fsx"
)

// moveIntoPlace moves the completed temp file into the sandboxed
// destination: rename(2) when on the same device, else stream-copy through
// the os.Root. destRel has already been validated by fsx before this is
// called; it is only ever joined onto the sandbox's own root directory.
//
// The temp file is private (0600, owned by Ferry). The result gets normal
// file permissions: a replaced file keeps its previous mode and owner, a
// new one gets 0644 (and, in whole-server mode, its folder's owner).
func moveIntoPlace(fs *fsx.FS, tmpPath, destRel string) error {
	destReal := filepath.Join(fs.RootDir(), filepath.FromSlash(destRel))

	existed := false
	mode := os.FileMode(0o644)
	uid, gid := -1, -1
	if fi, err := os.Lstat(destReal); err == nil && fi.Mode().IsRegular() {
		existed = true
		mode = fi.Mode().Perm()
		if st, ok := fi.Sys().(*syscall.Stat_t); ok {
			uid, gid = int(st.Uid), int(st.Gid)
		}
	}

	if err := os.Rename(tmpPath, destReal); err != nil {
		// Cross-device or any other rename failure: fall back to a
		// streaming copy entirely through the os.Root API.
		if err := copyThroughRoot(fs, tmpPath, destRel); err != nil {
			return err
		}
		if err := os.Remove(tmpPath); err != nil {
			return err
		}
	}

	_ = fs.Root().Chmod(destRel, mode)
	if existed && uid >= 0 {
		_ = fs.Root().Lchown(destRel, uid, gid)
	} else if !existed {
		fs.AdoptParentOwner(destRel)
	}
	return nil
}

func copyThroughRoot(fs *fsx.FS, tmpPath, destRel string) error {
	in, err := os.Open(tmpPath)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := fs.Root().OpenFile(destRel, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
