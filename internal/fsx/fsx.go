package fsx

import (
	"fmt"
	"io/fs"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jsxcultivator/ferry/internal/apierr"
)

// FS is a sandboxed filesystem service for a single user, rooted at a real
// directory on disk via os.Root. Every method takes virtual paths (always
// "/"-rooted) and every disk operation goes through r.root, never through
// raw os.* calls on a joined string. That is the whole security model.
type FS struct {
	root     Root
	whole    bool   // root is "/": the whole filesystem (see hostRoot)
	rootDir  string // real path, for disk usage / logging only, never exposed to clients
	procUser string // name of the OS user ferry runs as, for permission_denied messages
	idents   *identCache
}

// New opens rootDir (which must already exist) as an os.Root-backed FS.
func New(rootDir string) (*FS, error) {
	if filepath.Clean(rootDir) == "/" {
		return &FS{root: hostRoot{}, whole: true, rootDir: "/", procUser: currentUsername(), idents: newIdentCache()}, nil
	}
	r, err := os.OpenRoot(rootDir)
	if err != nil {
		return nil, fmt.Errorf("opening root %s: %w", rootDir, err)
	}
	return &FS{root: r, rootDir: rootDir, procUser: currentUsername(), idents: newIdentCache()}, nil
}

// Whole reports whether this FS is the entire filesystem (FERRY_ROOT=/).
func (f *FS) Whole() bool { return f.whole }

func (f *FS) Close() error { return f.root.Close() }

func (f *FS) wrapErr(err error) *apierr.Error {
	return apierr.FromOSError(err, f.procUser)
}

// buildEntry lstats relPath (already cleaned, root-relative) and builds the
// API Entry for virtPath.
func (f *FS) buildEntry(relPath, virtPath string) (Entry, error) {
	fi, err := f.root.Lstat(relPath)
	if err != nil {
		return Entry{}, f.wrapErr(err)
	}
	e := Entry{
		Name:    path.Base(virtPath),
		Path:    virtPath,
		Type:    entryType(fi),
		Size:    fi.Size(),
		Mtime:   fi.ModTime().UTC(),
		Mode:    modeOctal(fi),
		ModeStr: modeString(fi),
		Hidden:  strings.HasPrefix(path.Base(virtPath), "."),
	}
	if uid, gid, ok := statOwnership(fi); ok {
		e.UID, e.GID = uid, gid
		e.Owner = f.idents.username(uid)
		e.Group = f.idents.groupname(gid)
	}
	if e.Type == "symlink" {
		target, _ := f.root.Readlink(relPath)
		e.LinkTarget = target
		e.LinkType = f.classifySymlink(virtPath, target)
	}
	e.Readable, e.Writable = f.accessCheck(relPath, fi)
	return e, nil
}

// classifySymlink determines whether a symlink's target is a file, dir,
// broken, or outside the root -- purely lexically, so it never has to
// dereference an escaping path (that would defeat the point).
func (f *FS) classifySymlink(virtPath, target string) string {
	if target == "" {
		return "broken"
	}
	var joined string
	dir := VirtualDir(virtPath)
	if strings.HasPrefix(target, "/") {
		if !f.whole {
			// An absolute target names a real host path once resolved by
			// the kernel, which is always outside this user's virtual root.
			return "outside"
		}
		// With the whole filesystem as root, the virtual path IS the host
		// path, so an absolute target is simply another path in the tree.
		target = strings.TrimPrefix(path.Clean(target), "/")
		dir = "/"
	}
	joined = path.Clean(dir + "/" + target)
	// path.Clean on a "/"-rooted input never produces "..", so any attempt
	// to climb above the root collapses back to "/" rather than escaping.
	// We detect that collapse by re-joining without the leading-slash
	// safety net and checking whether it still wanted to go higher.
	raw := dir + "/" + target
	if escapesRoot(raw) {
		return "outside"
	}
	rel, _, err := CleanVirtual(joined)
	if err != nil {
		return "broken"
	}
	fi, err := f.root.Stat(rel)
	if err != nil {
		if os.IsNotExist(err) {
			return "broken"
		}
		return "outside"
	}
	if fi.IsDir() {
		return "dir"
	}
	return "file"
}

// escapesRoot reports whether a "/"-free-form relative join (not yet
// prefixed with a leading slash) would climb above the root, by walking the
// segments with a depth counter instead of relying on a leading "/" to
// clamp path.Clean.
func escapesRoot(p string) bool {
	depth := 0
	for _, seg := range strings.Split(p, "/") {
		switch seg {
		case "", ".":
		case "..":
			depth--
			if depth < 0 {
				return true
			}
		default:
			depth++
		}
	}
	return false
}

// currentUsername names the OS identity of this process for error messages.
// It uses the real uid (not $USER, which systemd and containers often leave
// unset or stale) and falls back to "uid N" when there is no passwd entry.
func currentUsername() string {
	uid := os.Getuid()
	if u, err := user.LookupId(strconv.Itoa(uid)); err == nil && u.Username != "" {
		return u.Username
	}
	if uid >= 0 {
		return "uid " + strconv.Itoa(uid)
	}
	if u := os.Getenv("USER"); u != "" {
		return u
	}
	return "the service user"
}

// Stat returns the Entry for a single virtual path, plus child_count for
// directories (best effort, capped at 10k).
func (f *FS) Stat(virt string) (Entry, error) {
	rel, cv, err := CleanVirtual(virt)
	if err != nil {
		return Entry{}, err
	}
	e, err := f.buildEntry(rel, cv)
	if err != nil {
		return Entry{}, err
	}
	if e.Type == "dir" {
		n, _ := f.countChildren(rel)
		e.ChildCount = &n
	}
	return e, nil
}

func (f *FS) countChildren(rel string) (int, error) {
	d, err := f.root.Open(rel)
	if err != nil {
		return 0, nil
	}
	defer d.Close()
	n := 0
	for {
		names, err := d.ReadDir(1024)
		n += len(names)
		if n >= 10000 {
			return 10000, nil
		}
		if err != nil {
			break
		}
		if len(names) == 0 {
			break
		}
	}
	return n, nil
}

// ListResult is the response for List.
type ListResult struct {
	Path      string
	Entries   []Entry
	Total     int
	Offset    int
	Limit     int
	Parent    *string
	Truncated bool
}

const listHardCap = 200000

// List lists a directory's entries, sorted dirs-first by the requested key,
// then paginated. The expensive per-entry work (owner/group name lookup,
// access(2) readable/writable probing, symlink target classification) is
// only done for the page slice actually returned; the full-directory
// lstat+sort pass is cached process-wide for a few seconds per
// (root, dir, hidden, sort, order) so paging through a large directory
// doesn't re-walk and re-sort it on every request.
func (f *FS) List(virt string, hidden bool, sortKey, order string, offset, limit int) (*ListResult, error) {
	rel, cv, err := CleanVirtual(virt)
	if err != nil {
		return nil, err
	}
	dirFi, err := f.root.Lstat(rel)
	if err != nil {
		return nil, f.wrapErr(err)
	}
	if !dirFi.IsDir() {
		return nil, apierr.New(apierr.NotADirectory, "not a directory")
	}

	cacheKey := listCacheKey{rootDir: f.rootDir, relDir: rel, hidden: hidden, sort: sortKey, order: order}
	lites, openErr := f.cachedLiteList(cacheKey, dirFi.ModTime(), rel, cv, hidden)
	if openErr != nil {
		return nil, f.wrapErr(openErr)
	}

	total := len(lites)
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	end := offset + limit
	if offset > total {
		offset = total
	}
	if end > total {
		end = total
	}
	pageLite := lites[offset:end]

	entries := make([]Entry, 0, len(pageLite))
	for _, le := range pageLite {
		childRel := le.name
		if rel != "." {
			childRel = rel + "/" + le.name
		}
		childVirt := cv + "/" + le.name
		if cv == "/" {
			childVirt = "/" + le.name
		}
		e, eerr := f.buildEntry(childRel, childVirt)
		if eerr != nil {
			continue // entry vanished/unreadable since the lite pass; skip it
		}
		entries = append(entries, e)
	}

	var parent *string
	if cv != "/" {
		p := VirtualDir(cv)
		parent = &p
	}

	return &ListResult{Path: cv, Entries: entries, Total: total, Offset: offset, Limit: limit, Parent: parent, Truncated: listCacheTruncated(cacheKey)}, nil
}

// cachedLiteList returns the sorted lite listing for key, computing and
// caching it if there's no fresh entry for dirMtime.
func (f *FS) cachedLiteList(key listCacheKey, dirMtime time.Time, rel, cv string, hidden bool) ([]liteEntry, error) {
	if cached, hit := listCacheGet(key, dirMtime); hit {
		return cached, nil
	}

	d, err := f.root.Open(rel)
	if err != nil {
		return nil, err
	}
	defer d.Close()

	// needStat is true when the sort key requires size/mtime, which are not
	// available from the kernel's getdents d_type and need an extra fstatat
	// per entry. For sort=name (and type), the DirEntry's type bits are
	// enough to order dirs-first and classify type -- no stat syscall at
	// all, which is what makes this pass fast on directories with tens of
	// thousands of entries. de.Info() (via the directory-relative DirEntry)
	// does one fstatat relative to the open directory fd; it never repeats
	// os.Root's from-the-root openat walk the way f.root.Lstat(childRel)
	// used to for every single child.
	needStat := key.sort == "size" || key.sort == "mtime"

	var all []liteEntry
	var truncated bool
	for {
		names, derr := d.ReadDir(4096)
		for _, de := range names {
			name := de.Name()
			if !hidden && strings.HasPrefix(name, ".") {
				continue
			}
			le, ok := newLiteEntryFromDirEntry(de, needStat)
			if !ok {
				continue // vanished mid-listing; skip it
			}
			all = append(all, le)
			if len(all) >= listHardCap {
				truncated = true
				break
			}
		}
		if truncated || derr != nil || len(names) == 0 {
			break
		}
	}

	sortLiteEntries(all, key.sort, key.order)
	listCacheSet(key, dirMtime, all, truncated)
	return all, nil
}

// cmpInt64 and cmpTime below are the ordering primitives shared by
// sortLiteEntries (listcache.go), which drives GET /api/fs/list ordering.

func cmpInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func cmpTime(a, b time.Time) int {
	switch {
	case a.Before(b):
		return -1
	case a.After(b):
		return 1
	default:
		return 0
	}
}

// Mkdir creates a directory. Returns apierr.Exists on collision.
func (f *FS) Mkdir(virt string) (Entry, error) {
	rel, cv, err := CleanVirtual(virt)
	if err != nil {
		return Entry{}, err
	}
	if rel == "." {
		return Entry{}, apierr.New(apierr.Exists, "already exists")
	}
	if err := f.root.Mkdir(rel, 0755); err != nil {
		return Entry{}, f.wrapErr(err)
	}
	return f.buildEntry(rel, cv)
}

// Touch creates an empty file. Returns apierr.Exists on collision.
func (f *FS) Touch(virt string) (Entry, error) {
	rel, cv, err := CleanVirtual(virt)
	if err != nil {
		return Entry{}, err
	}
	fh, err := f.root.OpenFile(rel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return Entry{}, f.wrapErr(err)
	}
	fh.Close()
	return f.buildEntry(rel, cv)
}

// Rename renames a file/dir within its current directory (name must have no
// "/"). Returns apierr.Exists on collision.
func (f *FS) Rename(virt, newName string) (Entry, error) {
	rel, cv, err := CleanVirtual(virt)
	if err != nil {
		return Entry{}, err
	}
	if rel == "." {
		return Entry{}, apierr.New(apierr.BadRequest, "cannot rename the root")
	}
	if strings.ContainsRune(newName, '/') || strings.ContainsRune(newName, 0) || newName == "" {
		return Entry{}, apierr.New(apierr.BadRequest, "invalid name")
	}
	dir := VirtualDir(cv)
	destVirt, err := JoinVirtual(dir, newName)
	if err != nil {
		return Entry{}, err
	}
	destRel, _, _ := CleanVirtual(destVirt)
	if _, err := f.root.Lstat(destRel); err == nil {
		return Entry{}, apierr.New(apierr.Exists, "already exists")
	}
	if err := f.root.Rename(rel, destRel); err != nil {
		return Entry{}, f.wrapErr(err)
	}
	return f.buildEntry(destRel, destVirt)
}

// OpResult is one entry of the {source,dest,status,error} arrays returned by
// copy/move/delete.
type OpResult struct {
	Source string
	Dest   *string
	Status string // ok | skipped | error
	Err    *apierr.Error
}

// Delete recursively removes paths. Refuses to delete the root itself.
func (f *FS) Delete(paths []string) []OpResult {
	results := make([]OpResult, 0, len(paths))
	for _, p := range paths {
		rel, cv, err := CleanVirtual(p)
		if err != nil {
			results = append(results, OpResult{Source: p, Status: "error", Err: err.(*apierr.Error)})
			continue
		}
		if rel == "." {
			results = append(results, OpResult{Source: cv, Status: "error", Err: apierr.New(apierr.BadRequest, "cannot delete the root")})
			continue
		}
		if err := f.root.RemoveAll(rel); err != nil {
			results = append(results, OpResult{Source: cv, Status: "error", Err: f.wrapErr(err)})
			continue
		}
		results = append(results, OpResult{Source: cv, Status: "ok"})
	}
	return results
}

// Exists reports whether a cleaned virtual path exists (lstat).
func (f *FS) Exists(rel string) bool {
	_, err := f.root.Lstat(rel)
	return err == nil
}

// EnsureDirs creates any missing parent directories for a virtual path
// (used by uploads for subpath names).
func (f *FS) EnsureDirs(virtDir string) error {
	rel, _, err := CleanVirtual(virtDir)
	if err != nil {
		return err
	}
	if rel == "." {
		return nil
	}
	if err := f.root.MkdirAll(rel, 0755); err != nil {
		return f.wrapErr(err)
	}
	return nil
}

// Root exposes the underlying *os.Root for packages that need lower-level
// access (archive, editor, upload) while staying inside the sandbox.
func (f *FS) Root() Root { return f.root }

// RootDir returns the real host directory backing this sandbox. Callers
// must only use it to join an already-fsx-validated relative path (e.g.
// upload's same-device rename fast path); it must never be built from raw
// client input.
func (f *FS) RootDir() string { return f.rootDir }

// ProcUser returns the OS username ferry runs as.
func (f *FS) ProcUser() string { return f.procUser }

// WrapErr exposes error mapping to sibling packages (archive, editor...).
func (f *FS) WrapErr(err error) error { return f.wrapErr(err) }

// BuildEntry exposes entry construction for sibling packages after they've
// created/modified a path through the Root.
func (f *FS) BuildEntry(virt string) (Entry, error) {
	rel, cv, err := CleanVirtual(virt)
	if err != nil {
		return Entry{}, err
	}
	return f.buildEntry(rel, cv)
}

var _ fs.FS = nil // silence unused import if fs usage shrinks during edits
