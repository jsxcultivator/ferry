//go:build !windows

package fsx

import (
	"os"

	"github.com/jsxcultivator/ferry/internal/apierr"
)

// Chown changes owner/group (by name or numeric id) of a path, optionally
// recursively. Uses Lchown so symlinks themselves are retargeted rather
// than their (possibly out-of-root) referents.
func (f *FS) Chown(virt, owner, group string, recursive bool) (Entry, error) {
	rel, cv, err := CleanVirtual(virt)
	if err != nil {
		return Entry{}, err
	}
	uid, uerr := ResolveOwner(owner)
	if uerr != nil {
		return Entry{}, apierr.New(apierr.BadRequest, uerr.Error())
	}
	gid, gerr := ResolveGroup(group)
	if gerr != nil {
		return Entry{}, apierr.New(apierr.BadRequest, gerr.Error())
	}
	if err := f.chownWalk(rel, uid, gid, recursive); err != nil {
		return Entry{}, f.wrapErr(err)
	}
	return f.buildEntry(rel, cv)
}

func (f *FS) chownWalk(rel string, uid, gid int, recursive bool) error {
	fi, err := f.root.Lstat(rel)
	if err != nil {
		return err
	}
	if err := f.root.Lchown(rel, uid, gid); err != nil {
		return err
	}
	if recursive && fi.IsDir() {
		d, err := f.root.Open(rel)
		if err != nil {
			return err
		}
		defer d.Close()
		for {
			entries, derr := d.ReadDir(256)
			for _, de := range entries {
				if err := f.chownWalk(rel+"/"+de.Name(), uid, gid, recursive); err != nil {
					return err
				}
			}
			if derr != nil || len(entries) == 0 {
				break
			}
		}
	}
	return nil
}

var _ = os.FileMode(0)
