package fsx

import (
	"os"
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
// listing cheaply: a single Lstat per child, no owner/group resolution and
// no access(2) probing (those are comparatively expensive and are only
// worth paying for the page of entries actually returned to the client).
type liteEntry struct {
	name         string
	relPath      string
	virtPath     string
	isDir        bool
	isSymOrOther string // "symlink" | "" (regular/dir handled by isDir)
	size         int64
	mtime        time.Time
}

func newLiteEntry(fi os.FileInfo, relPath, virtPath string) liteEntry {
	le := liteEntry{name: fi.Name(), relPath: relPath, virtPath: virtPath, size: fi.Size(), mtime: fi.ModTime()}
	switch entryType(fi) {
	case "dir":
		le.isDir = true
	case "symlink":
		le.isSymOrOther = "symlink"
	case "other":
		le.isSymOrOther = "other"
	}
	return le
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
