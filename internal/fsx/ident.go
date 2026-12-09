package fsx

import (
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"strconv"
	"sync"
)

// identCache resolves uid/gid to names with a small in-memory cache, since
// os/user lookups shell out to NSS on some systems.
type identCache struct {
	mu     sync.Mutex
	users  map[int]string
	groups map[int]string
}

func newIdentCache() *identCache {
	return &identCache{users: map[int]string{}, groups: map[int]string{}}
}

func (c *identCache) username(uid int) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if n, ok := c.users[uid]; ok {
		return n
	}
	name := ""
	if u, err := user.LookupId(strconv.Itoa(uid)); err == nil {
		name = u.Username
	}
	c.users[uid] = name
	return name
}

func (c *identCache) groupname(gid int) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if n, ok := c.groups[gid]; ok {
		return n
	}
	name := ""
	if g, err := user.LookupGroupId(strconv.Itoa(gid)); err == nil {
		name = g.Name
	}
	c.groups[gid] = name
	return name
}

// ResolveOwner resolves a user-supplied owner string (name or numeric uid)
// to a uid. Used by chown.
func ResolveOwner(s string) (int, error) {
	if s == "" {
		return -1, nil
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n, nil
	}
	u, err := user.Lookup(s)
	if err != nil {
		return -1, fmt.Errorf("unknown user %q", s)
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return -1, err
	}
	return uid, nil
}

// ResolveGroup resolves a user-supplied group string (name or numeric gid).
func ResolveGroup(s string) (int, error) {
	if s == "" {
		return -1, nil
	}
	if n, err := strconv.Atoi(s); err == nil {
		return n, nil
	}
	g, err := user.LookupGroup(s)
	if err != nil {
		return -1, fmt.Errorf("unknown group %q", s)
	}
	gid, err := strconv.Atoi(g.Gid)
	if err != nil {
		return -1, err
	}
	return gid, nil
}

// modeString renders the ls -l style permission string, e.g. "-rw-r--r--",
// "drwxr-xr-x", "lrwxrwxrwx".
func modeString(fi fs.FileInfo) string {
	m := fi.Mode()
	var typeChar byte = '-'
	switch {
	case m&fs.ModeSymlink != 0:
		typeChar = 'l'
	case m.IsDir():
		typeChar = 'd'
	case m&fs.ModeNamedPipe != 0:
		typeChar = 'p'
	case m&fs.ModeSocket != 0:
		typeChar = 's'
	case m&fs.ModeDevice != 0:
		typeChar = 'b'
	case m&fs.ModeCharDevice != 0:
		typeChar = 'c'
	}
	perm := uint32(m.Perm())
	rwx := func(r, w, x uint32, setBit os.FileMode, setChar byte) string {
		out := []byte{'-', '-', '-'}
		if perm&r != 0 {
			out[0] = 'r'
		}
		if perm&w != 0 {
			out[1] = 'w'
		}
		if perm&x != 0 {
			out[2] = 'x'
		}
		if m&setBit != 0 {
			if out[2] == 'x' {
				out[2] = setChar
			} else {
				out[2] = setChar - 32 // uppercase variant when no exec bit
			}
		}
		return string(out)
	}
	u := rwx(0400, 0200, 0100, fs.ModeSetuid, 's')
	g := rwx(0040, 0020, 0010, fs.ModeSetgid, 's')
	o := rwx(0004, 0002, 0001, 0, 0)
	if m&fs.ModeSticky != 0 {
		if perm&0001 != 0 {
			o = o[:2] + "t"
		} else {
			o = o[:2] + "T"
		}
	}
	return string(typeChar) + u + g + o
}

// modeOctal renders the 3-4 digit octal permission string, including
// setuid/setgid/sticky as a leading digit when any are set.
func modeOctal(fi fs.FileInfo) string {
	m := fi.Mode()
	perm := uint32(m.Perm())
	special := uint32(0)
	if m&fs.ModeSetuid != 0 {
		special |= 4
	}
	if m&fs.ModeSetgid != 0 {
		special |= 2
	}
	if m&fs.ModeSticky != 0 {
		special |= 1
	}
	if special == 0 {
		return fmt.Sprintf("%04o", perm)[1:]
	}
	return fmt.Sprintf("%o%03o", special, perm)
}

// entryType classifies a FileInfo (from Lstat, so symlinks are symlinks).
func entryType(fi fs.FileInfo) string {
	switch {
	case fi.Mode()&fs.ModeSymlink != 0:
		return "symlink"
	case fi.IsDir():
		return "dir"
	case fi.Mode().IsRegular():
		return "file"
	default:
		return "other"
	}
}
