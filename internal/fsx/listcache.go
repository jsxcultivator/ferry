package fsx

import (
	"io/fs"
	"sort"
	"sync"
	"time"
)

// listCacheTTL bounds how long a sorted directory listing is reused across
// requests. It is intentionally short: long enough that paging through a
// large directory (page 2, 3, ...) reuses the same sort instead of
// re-lstatting and re-sorting everything, short enough that writes show up
// promptly. Entries are also invalidated immediately if the directory's own
// mtime changes (covers create/rename/delete of children).
const listCacheTTL = 3 * time.Second

// listCacheKey identifies one cached sorted listing. rootDir makes this
// safe to share across the per-request *FS instances every handler opens
// for the same user/root (fsx.New is cheap but doesn't itself cache
// anything, so the cache has to live above FS to be useful for pagination).
type listCacheKey struct {
	rootDir string
	relDir  string
	hidden  bool
	sort    string
	order   string
}

type listCacheValue struct {
	dirMtime  time.Time
	savedAt   time.Time
	entries   []liteEntry
	truncated bool
}

var (
	listCacheMu sync.Mutex
	listCache   = map[listCacheKey]listCacheValue{}
)

func listCacheGet(key listCacheKey, dirMtime time.Time) ([]liteEntry, bool) {
	listCacheMu.Lock()
	defer listCacheMu.Unlock()
	v, ok := listCache[key]
	if !ok {
		return nil, false
	}
	if !v.dirMtime.Equal(dirMtime) || time.Since(v.savedAt) > listCacheTTL {
		delete(listCache, key)
		return nil, false
	}
	return v.entries, true
}

func listCacheSet(key listCacheKey, dirMtime time.Time, entries []liteEntry, truncated bool) {
	listCacheMu.Lock()
	defer listCacheMu.Unlock()
	// Opportunistic cleanup of expired entries so the map doesn't grow
	// without bound across many distinct directories over the process
	// lifetime.
	if len(listCache) > 4096 {
		now := time.Now()
		for k, v := range listCache {
			if now.Sub(v.savedAt) > listCacheTTL {
				delete(listCache, k)
			}
		}
	}
	listCache[key] = listCacheValue{dirMtime: dirMtime, savedAt: time.Now(), entries: entries, truncated: truncated}
}

func listCacheTruncated(key listCacheKey) bool {
	listCacheMu.Lock()
	defer listCacheMu.Unlock()
	return listCache[key].truncated
}

// liteEntry carries only what's needed to sort and paginate a directory
// listing cheaply: just the name and type/size/mtime bits used for
// ordering. relPath/virtPath are deliberately NOT stored here -- they are
// two string concatenations per entry, which on a 20k-entry directory is
// 40k avoidable allocations; List() reconstructs them only for the page
// slice actually returned (e.g. 500 entries), from the already-known
// parent rel/virt prefix plus le.name.
type liteEntry struct {
	name         string
	isDir        bool
	isSymOrOther string // "symlink" | "" (regular/dir handled by isDir)
	size         int64
	mtime        time.Time
}

// newLiteEntryFromDirEntry builds a liteEntry straight from the DirEntry
// returned by (*os.File).ReadDir on a directory opened via os.Root. The
// type bits (dir/symlink/other) come from the kernel's d_type during
// getdents -- no extra syscall. size/mtime are only fetched (one fstatat,
// relative to the already-open directory fd, so it is fast and still
// inside the sandbox) when needStat is true, i.e. the caller is sorting by
// size or mtime. Returns ok=false if the entry vanished or its Info()
// lookup failed, matching the previous Lstat-failure skip behavior.
func newLiteEntryFromDirEntry(de fs.DirEntry, needStat bool) (liteEntry, bool) {
	le := liteEntry{name: de.Name()}
	t := de.Type()
	switch {
	case t&fs.ModeSymlink != 0:
		le.isSymOrOther = "symlink"
	case de.IsDir():
		le.isDir = true
	case t&fs.ModeType != 0:
		// Any other non-regular type bit set (device, socket, named
		// pipe, ...) that isn't a dir or symlink.
		le.isSymOrOther = "other"
	}
	if needStat {
		fi, err := de.Info()
		if err != nil {
			return liteEntry{}, false
		}
		le.size = fi.Size()
		le.mtime = fi.ModTime()
		// Info() re-derives the type too (handles the DT_UNKNOWN case on
		// filesystems that don't fill d_type); trust it over the d_type
		// guess above since we're already paying for the stat.
		switch entryType(fi) {
		case "dir":
			le.isDir, le.isSymOrOther = true, ""
		case "symlink":
			le.isDir, le.isSymOrOther = false, "symlink"
		case "other":
			le.isDir, le.isSymOrOther = false, "other"
		default:
			le.isDir, le.isSymOrOther = false, ""
		}
	}
	return le, true
}

func (le liteEntry) typ() string {
	if le.isDir {
		return "dir"
	}
	if le.isSymOrOther != "" {
		return le.isSymOrOther
	}
	return "file"
}

// sortLiteEntries mirrors sortEntries' ordering rules but over the cheap
// liteEntry representation, so the hard work (lstat-ing 20k children) can
// be cached independently of which page the caller asked for.
func sortLiteEntries(entries []liteEntry, key, order string) {
	desc := order == "desc"
	less := func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.isDir != b.isDir {
			return a.isDir
		}
		var primary int
		switch key {
		case "size":
			primary = cmpInt64(a.size, b.size)
		case "mtime":
			primary = cmpTime(a.mtime, b.mtime)
		case "type":
			primary = naturalCompareFold(a.typ(), b.typ())
		default:
			primary = naturalCompareFold(a.name, b.name)
		}
		if primary == 0 {
			if primary = naturalCompareFold(a.name, b.name); primary == 0 {
				return a.name < b.name
			}
			return primary < 0
		}
		if desc {
			primary = -primary
		}
		return primary < 0
	}
	sort.SliceStable(entries, less)
}
