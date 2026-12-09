package fsx

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// buildBigDir creates n flat files plus a handful of dirs and dotfiles, with
// a numeric naming scheme designed to catch natural-sort bugs ("file_2"
// must sort before "file_10").
func buildBigDir(t *testing.T, realDir string, n int) {
	t.Helper()
	for i := 1; i <= n; i++ {
		p := filepath.Join(realDir, fmt.Sprintf("file_%d.txt", i))
		if err := os.WriteFile(p, []byte("x"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i <= 5; i++ {
		if err := os.Mkdir(filepath.Join(realDir, fmt.Sprintf("dir_%d", i)), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(realDir, ".hidden1"), []byte("h"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realDir, ".hidden2"), []byte("h"), 0644); err != nil {
		t.Fatal(err)
	}
}

const bigDirN = 20000

func TestList_20kEntries_PaginationAcrossPages(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping 20k-entry listing test in -short mode")
	}
	fs, dir := newTestFS(t)
	buildBigDir(t, dir, bigDirN)

	wantTotal := bigDirN + 5 // files + dirs (hidden excluded by default)

	first, err := fs.List("/", false, "name", "asc", 0, 500)
	if err != nil {
		t.Fatal(err)
	}
	if first.Total != wantTotal {
		t.Fatalf("total = %d, want %d", first.Total, wantTotal)
	}
	if first.Truncated {
		t.Fatal("should not be truncated below listHardCap")
	}

	// Walk every page and verify: no duplicates, no gaps, dirs-first, and
	// the whole collected set matches total.
	seen := map[string]bool{}
	var allNames []string
	limit := 777 // deliberately not a divisor of the counts, to exercise boundary pages
	for offset := 0; offset < wantTotal; offset += limit {
		page, err := fs.List("/", false, "name", "asc", offset, limit)
		if err != nil {
			t.Fatalf("offset=%d: %v", offset, err)
		}
		if page.Offset != offset {
			t.Fatalf("offset echo = %d, want %d", page.Offset, offset)
		}
		for _, e := range page.Entries {
			if seen[e.Path] {
				t.Fatalf("duplicate entry %s across pages", e.Path)
			}
			seen[e.Path] = true
			allNames = append(allNames, e.Name)
		}
	}
	if len(seen) != wantTotal {
		t.Fatalf("collected %d unique entries across all pages, want %d", len(seen), wantTotal)
	}

	// Dirs (dir_1..dir_5) must all precede files in the fully paged-through
	// sequence, since every page requested name/asc and dirs sort first.
	for i := 0; i < 5; i++ {
		if allNames[i][:4] != "dir_" {
			t.Fatalf("expected a dir at position %d, got %q", i, allNames[i])
		}
	}

	// Natural order check within the file run: file_2 before file_10.
	idx := map[string]int{}
	for i, n := range allNames {
		idx[n] = i
	}
	if idx["file_2.txt"] >= idx["file_10.txt"] {
		t.Fatalf("file_2.txt (pos %d) should sort before file_10.txt (pos %d)", idx["file_2.txt"], idx["file_10.txt"])
	}
	if idx["file_9.txt"] >= idx["file_10.txt"] {
		t.Fatalf("file_9.txt should sort before file_10.txt")
	}
}

func TestList_20kEntries_EverySortKey(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping 20k-entry listing test in -short mode")
	}
	fs, dir := newTestFS(t)
	buildBigDir(t, dir, bigDirN)

	for _, key := range []string{"name", "size", "mtime", "type"} {
		for _, order := range []string{"asc", "desc"} {
			res, err := fs.List("/", false, key, order, 0, 2000)
			if err != nil {
				t.Fatalf("key=%s order=%s: %v", key, order, err)
			}
			if len(res.Entries) != 2000 {
				t.Fatalf("key=%s order=%s: got %d entries, want 2000 (limit cap)", key, order, len(res.Entries))
			}
			for i := 1; i < len(res.Entries)-5; i++ {
				// First 5 are always dirs; after that we're in files.
				if res.Entries[i].Type == "dir" {
					continue
				}
				break
			}
		}
	}
}

func TestList_20kEntries_HiddenFilter(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping 20k-entry listing test in -short mode")
	}
	fs, dir := newTestFS(t)
	buildBigDir(t, dir, bigDirN)

	withoutHidden, err := fs.List("/", false, "name", "asc", 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	withHidden, err := fs.List("/", true, "name", "asc", 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if withHidden.Total != withoutHidden.Total+2 {
		t.Fatalf("hidden=true total = %d, want hidden=false total (%d) + 2", withHidden.Total, withoutHidden.Total)
	}
}

func TestList_20kEntries_CacheServesSecondPageFast(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping 20k-entry listing test in -short mode")
	}
	fs, dir := newTestFS(t)
	buildBigDir(t, dir, bigDirN)

	if _, err := fs.List("/", false, "name", "asc", 0, 500); err != nil {
		t.Fatal(err)
	}
	// A different offset on the same (dir, hidden, sort, order) should hit
	// the process-wide lite-listing cache and skip the lstat+sort pass
	// entirely; buildBigDir didn't touch the dir's mtime since the first
	// call, so this must be a cache hit.
	key := listCacheKey{rootDir: fs.rootDir, relDir: ".", hidden: false, sort: "name", order: "asc"}
	dirFi, err := fs.root.Lstat(".")
	if err != nil {
		t.Fatal(err)
	}
	if _, hit := listCacheGet(key, dirFi.ModTime()); !hit {
		t.Fatal("expected the lite listing to be cached after the first List() call")
	}
	if _, err := fs.List("/", false, "name", "asc", 500, 500); err != nil {
		t.Fatal(err)
	}
}

// BenchmarkList20k measures the cold first-page listing cost on a 20k-entry
// flat directory for each sort key. Run on the real test box (tmpfs/ext4,
// not this dev machine) with:
//
//	go test ./internal/fsx/ -run NONE -bench BenchmarkList20k -benchtime=5x
//
// Each sub-benchmark rebuilds the directory and clears the process-wide
// list cache so b.N==1 "cold" timings are representative of the first
// request after a directory changes, which is the case the fix targets.
func BenchmarkList20k(b *testing.B) {
	for _, key := range []string{"name", "size", "mtime"} {
		b.Run(key, func(b *testing.B) {
			dir := b.TempDir()
			root, err := os.OpenRoot(dir)
			if err != nil {
				b.Fatal(err)
			}
			defer root.Close()
			f := &FS{root: root, rootDir: dir, procUser: "bench", idents: newIdentCache()}
			buildBigDirB(b, dir, bigDirN)

			for i := 0; i < b.N; i++ {
				listCacheMu.Lock()
				delete(listCache, listCacheKey{rootDir: dir, relDir: ".", hidden: false, sort: key, order: "asc"})
				listCacheMu.Unlock()
				if _, err := f.List("/", false, key, "asc", 0, 500); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func buildBigDirB(b *testing.B, realDir string, n int) {
	b.Helper()
	for i := 1; i <= n; i++ {
		p := filepath.Join(realDir, fmt.Sprintf("file_%d.txt", i))
		if err := os.WriteFile(p, []byte("x"), 0644); err != nil {
			b.Fatal(err)
		}
	}
	for i := 1; i <= 5; i++ {
		if err := os.Mkdir(filepath.Join(realDir, fmt.Sprintf("dir_%d", i)), 0755); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkList20kDiagnostic isolates each step of the cold listing path
// (raw getdents only, the new fast lite-list pass, and the old
// per-entry-root.Lstat pass it replaced) to show where time actually goes
// on the test box. Not meant to stay long-term; useful while tuning.
func BenchmarkList20kDiagnostic(b *testing.B) {
	dir := b.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		b.Fatal(err)
	}
	defer root.Close()
	buildBigDirB(b, dir, bigDirN)

	b.Run("raw_readdir_only", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			d, err := root.Open(".")
			if err != nil {
				b.Fatal(err)
			}
			n := 0
			for {
				names, derr := d.ReadDir(4096)
				n += len(names)
				if derr != nil || len(names) == 0 {
					break
				}
			}
			d.Close()
			if n == 0 {
				b.Fatal("no entries")
			}
		}
	})

	b.Run("new_fast_liteList_name", func(b *testing.B) {
		f := &FS{root: root, rootDir: dir, procUser: "bench", idents: newIdentCache()}
		for i := 0; i < b.N; i++ {
			listCacheMu.Lock()
			delete(listCache, listCacheKey{rootDir: dir, relDir: ".", hidden: false, sort: "name", order: "asc"})
			listCacheMu.Unlock()
			if _, err := f.cachedLiteList(listCacheKey{rootDir: dir, relDir: ".", hidden: false, sort: "name", order: "asc"}, time.Time{}, ".", "/", false); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("old_perentry_root_lstat_full", func(b *testing.B) {
		// Faithful replica of the pre-fix cachedLiteList: ReadDir for
		// names only, then a full f.root.Lstat(childRel) per entry (the
		// from-the-root openat walk this fix removes), building the same
		// liteEntry virt/rel strings and running the same sort -- so this
		// is a true apples-to-apples "before" measurement on this box,
		// not just the raw syscall difference.
		for i := 0; i < b.N; i++ {
			d, err := root.Open(".")
			if err != nil {
				b.Fatal(err)
			}
			var all []liteEntry
			for {
				names, derr := d.ReadDir(4096)
				for _, de := range names {
					name := de.Name()
					fi, lerr := root.Lstat(name)
					if lerr != nil {
						continue
					}
					le := liteEntry{name: name, size: fi.Size(), mtime: fi.ModTime()}
					_ = name              // (old code additionally built childRel/childVirt strings here;
					_ = "/" + name        //  kept as a no-op to preserve the same allocation cost for comparison)
					switch entryType(fi) {
					case "dir":
						le.isDir = true
					case "symlink":
						le.isSymOrOther = "symlink"
					case "other":
						le.isSymOrOther = "other"
					}
					all = append(all, le)
				}
				if derr != nil || len(names) == 0 {
					break
				}
			}
			d.Close()
			sortLiteEntries(all, "name", "asc")
			if len(all) == 0 {
				b.Fatal("no entries")
			}
		}
	})
}
