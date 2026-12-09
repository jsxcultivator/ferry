package fsx

import (
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Root is the set of root-relative filesystem operations Ferry uses. For a
// normal FERRY_ROOT it is an *os.Root, which refuses any path (including a
// symlink target) that would leave the directory. When the root is "/" there
// is nothing to escape to, and os.Root's rule would wrongly reject the
// absolute symlinks a real system is full of (/etc/localtime,
// /etc/alternatives/*, nginx sites-enabled links), so hostRoot resolves
// paths the way the kernel does.
type Root interface {
	Chmod(name string, mode fs.FileMode) error
	Chtimes(name string, atime, mtime time.Time) error
	Close() error
	Lchown(name string, uid, gid int) error
	Lstat(name string) (fs.FileInfo, error)
	Mkdir(name string, perm fs.FileMode) error
	MkdirAll(name string, perm fs.FileMode) error
	Open(name string) (*os.File, error)
	OpenFile(name string, flag int, perm fs.FileMode) (*os.File, error)
	ReadFile(name string) ([]byte, error)
	Readlink(name string) (string, error)
	Remove(name string) error
	RemoveAll(name string) error
	Rename(oldname, newname string) error
	Stat(name string) (fs.FileInfo, error)
	Symlink(oldname, newname string) error
	WriteFile(name string, data []byte, perm fs.FileMode) error
}

var _ Root = (*os.Root)(nil)

// hostRoot serves the whole filesystem. Names are the same cleaned,
// root-relative paths os.Root receives ("." or "etc/nginx/nginx.conf").
type hostRoot struct{}

func (hostRoot) p(name string) string { return filepath.Join("/", name) }

func (h hostRoot) Chmod(name string, mode fs.FileMode) error { return os.Chmod(h.p(name), mode) }
func (h hostRoot) Chtimes(name string, a, m time.Time) error { return os.Chtimes(h.p(name), a, m) }
func (hostRoot) Close() error                                { return nil }
func (h hostRoot) Lchown(name string, uid, gid int) error    { return os.Lchown(h.p(name), uid, gid) }
func (h hostRoot) Lstat(name string) (fs.FileInfo, error)    { return os.Lstat(h.p(name)) }
func (h hostRoot) Mkdir(name string, perm fs.FileMode) error {
	if err := os.Mkdir(h.p(name), perm); err != nil {
		return err
	}
	adoptParentOwner(h.p(name))
	return nil
}
func (h hostRoot) MkdirAll(name string, perm fs.FileMode) error {
	// Remember which components are new so only those change owner.
	full := h.p(name)
	var created []string
	for d := full; d != "/" && d != "."; d = filepath.Dir(d) {
		if _, err := os.Lstat(d); err == nil {
			break
		}
		created = append(created, d)
	}
	if err := os.MkdirAll(full, perm); err != nil {
		return err
	}
	for i := len(created) - 1; i >= 0; i-- {
		adoptParentOwner(created[i])
	}
	return nil
}
func (h hostRoot) Open(name string) (*os.File, error) { return os.Open(h.p(name)) }
func (h hostRoot) OpenFile(name string, flag int, perm fs.FileMode) (*os.File, error) {
	full := h.p(name)
	_, statErr := os.Lstat(full)
	f, err := os.OpenFile(full, flag, perm)
	if err == nil && flag&os.O_CREATE != 0 && statErr != nil {
		adoptParentOwner(full)
	}
	return f, err
}
func (h hostRoot) ReadFile(name string) ([]byte, error) { return os.ReadFile(h.p(name)) }
func (h hostRoot) Readlink(name string) (string, error) { return os.Readlink(h.p(name)) }
func (h hostRoot) Remove(name string) error             { return os.Remove(h.p(name)) }
func (h hostRoot) RemoveAll(name string) error {
	// Never let a stray "." become "rm -rf /".
	if filepath.Clean(h.p(name)) == "/" {
		return &fs.PathError{Op: "removeall", Path: "/", Err: fs.ErrPermission}
	}
	return os.RemoveAll(h.p(name))
}
func (h hostRoot) Rename(oldname, newname string) error {
	return os.Rename(h.p(oldname), h.p(newname))
}
func (h hostRoot) Stat(name string) (fs.FileInfo, error) { return os.Stat(h.p(name)) }
func (h hostRoot) Symlink(oldname, newname string) error {
	if err := os.Symlink(oldname, h.p(newname)); err != nil {
		return err
	}
	adoptParentOwner(h.p(newname))
	return nil
}
func (h hostRoot) WriteFile(name string, data []byte, perm fs.FileMode) error {
	full := h.p(name)
	_, statErr := os.Lstat(full)
	if err := os.WriteFile(full, data, perm); err != nil {
		return err
	}
	if statErr != nil {
		adoptParentOwner(full)
	}
	return nil
}

// AdoptParentOwner gives a newly created path the owner and group of its
// parent directory, when the root is the whole filesystem. A file made in
// /var/www/site then belongs to www-data like its neighbours, not to the
// ferry service account. Without CAP_CHOWN this silently does nothing.
func (f *FS) AdoptParentOwner(rel string) {
	if f.whole {
		adoptParentOwner(filepath.Join("/", rel))
	}
}

// IsSpecial reports device files, pipes and sockets. Reading them can block
// forever or never end (/dev/zero), so Ferry never opens them for content.
func IsSpecial(fi fs.FileInfo) bool {
	return fi.Mode()&(fs.ModeDevice|fs.ModeCharDevice|fs.ModeNamedPipe|fs.ModeSocket|fs.ModeIrregular) != 0
}

// pseudoTopDirs are kernel/virtual filesystems that recursive search skips
// when the root is "/": they are huge, change constantly, and hold nothing a
// filename search is looking for.
var pseudoTopDirs = map[string]bool{"proc": true, "sys": true, "dev": true, "run": true}
