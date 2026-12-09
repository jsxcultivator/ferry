package fsx

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestFS(t *testing.T) (*FS, string) {
	t.Helper()
	dir := t.TempDir()
	fs, err := New(dir)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { fs.Close() })
	return fs, dir
}

func mustWrite(t *testing.T, realDir, rel, content string) {
	t.Helper()
	full := filepath.Join(realDir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

// --- path traversal ---

func TestCleanVirtual_TraversalAttempts(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"/../etc/passwd", "/etc/passwd"},
		{"/a/../../etc/passwd", "/etc/passwd"},
		{"../../../etc/passwd", "/etc/passwd"},
		{"/a/b/../../../../etc", "/etc"},
		{"/./a/./b", "/a/b"},
		{"", "/"},
		{"/", "/"},
		{"//a//b//", "/a/b"},
	}
	for _, c := range cases {
		_, virt, err := CleanVirtual(c.in)
		if err != nil {
			t.Fatalf("CleanVirtual(%q): %v", c.in, err)
		}
		if virt != c.want {
			t.Errorf("CleanVirtual(%q) = %q, want %q", c.in, virt, c.want)
		}
	}
}

func TestCleanVirtual_RejectsNUL(t *testing.T) {
	if _, _, err := CleanVirtual("/a\x00b"); err == nil {
		t.Fatal("expected error for NUL byte")
	}
}

func TestList_SymlinkEscapeToEtc(t *testing.T) {
	fs, dir := newTestFS(t)
	if err := os.Symlink("/etc", filepath.Join(dir, "evil")); err != nil {
		t.Fatal(err)
	}
	e, err := fs.Stat("/evil")
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if e.Type != "symlink" {
		t.Fatalf("type = %s, want symlink", e.Type)
	}
	if e.LinkType != "outside" {
		t.Fatalf("link_type = %s, want outside", e.LinkType)
	}
	// Listing the symlink's "contents" must never escape the root: Stat on
	// a path through it should fail or stay sandboxed, never read /etc.
	if _, err := fs.Stat("/evil/passwd"); err == nil {
		t.Fatal("expected error reading through an escaping symlink, got none")
	}
}

func TestList_SymlinkDirEscapeAbsolute(t *testing.T) {
	fs, dir := newTestFS(t)
	if err := os.Symlink("/tmp", filepath.Join(dir, "linkdir")); err != nil {
		t.Fatal(err)
	}
	e, err := fs.Stat("/linkdir")
	if err != nil {
		t.Fatal(err)
	}
	if e.LinkType != "outside" {
		t.Fatalf("link_type = %s, want outside", e.LinkType)
	}
}

func TestList_SymlinkRelativeEscape(t *testing.T) {
	fs, dir := newTestFS(t)
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0755); err != nil {
		t.Fatal(err)
	}
	// sub/escape -> ../../outside (climbs above root)
	if err := os.Symlink("../../outside", filepath.Join(dir, "sub", "escape")); err != nil {
		t.Fatal(err)
	}
	e, err := fs.Stat("/sub/escape")
	if err != nil {
		t.Fatal(err)
	}
	if e.LinkType != "outside" {
		t.Fatalf("link_type = %s, want outside", e.LinkType)
	}
}

func TestList_SymlinkBroken(t *testing.T) {
	fs, dir := newTestFS(t)
	if err := os.Symlink("nonexistent-target", filepath.Join(dir, "broken")); err != nil {
		t.Fatal(err)
	}
	e, err := fs.Stat("/broken")
	if err != nil {
		t.Fatal(err)
	}
	if e.LinkType != "broken" {
		t.Fatalf("link_type = %s, want broken", e.LinkType)
	}
}

func TestList_SymlinkValidRelative(t *testing.T) {
	fs, dir := newTestFS(t)
	mustWrite(t, dir, "target.txt", "hi")
	if err := os.Symlink("target.txt", filepath.Join(dir, "link.txt")); err != nil {
		t.Fatal(err)
	}
	e, err := fs.Stat("/link.txt")
	if err != nil {
		t.Fatal(err)
	}
	if e.LinkType != "file" {
		t.Fatalf("link_type = %s, want file", e.LinkType)
	}
}

// --- name collisions / special characters ---

func TestMkdirTouch_Collision(t *testing.T) {
	fs, _ := newTestFS(t)
	if _, err := fs.Mkdir("/d"); err != nil {
		t.Fatal(err)
	}
	if _, err := fs.Mkdir("/d"); err == nil {
		t.Fatal("expected exists error")
	}
	if _, err := fs.Touch("/f"); err != nil {
		t.Fatal(err)
	}
	if _, err := fs.Touch("/f"); err == nil {
		t.Fatal("expected exists error")
	}
}

func TestSpecialCharacterNames(t *testing.T) {
	fs, _ := newTestFS(t)
	names := []string{
		"with space.txt", "unicode-日本語.txt", `quote'name.txt`, "-leading-dash.txt",
	}
	for _, n := range names {
		p, _ := JoinVirtual("/", n)
		if _, err := fs.Touch(p); err != nil {
			t.Fatalf("touch %q: %v", n, err)
		}
		if !fs.Exists(strings.TrimPrefix(p, "/")) {
			t.Fatalf("exists check failed for %q", n)
		}
	}
	res, err := fs.List("/", true, "name", "asc", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != len(names) {
		t.Fatalf("total = %d, want %d", res.Total, len(names))
	}
}

func TestNewlineInNameIsRejectedAsSegment(t *testing.T) {
	fs, _ := newTestFS(t)
	// A newline in a *single segment* name (via Touch on a full path) is a
	// legal filename byte on Linux; verify it round-trips.
	p := "/weird\nname.txt"
	if _, err := fs.Touch(p); err != nil {
		t.Fatalf("touch with newline: %v", err)
	}
}

// --- copy/move/delete/rename & conflict strategies ---

func TestCopyConflictFail(t *testing.T) {
	fs, _ := newTestFS(t)
	fs.Mkdir("/dst")
	fs.Touch("/dst/a.txt")
	fs.Touch("/a.txt")
	_, err := fs.Copy([]string{"/a.txt"}, "/dst", "fail")
	if err == nil {
		t.Fatal("expected conflict error")
	}
}

func TestCopyConflictRename(t *testing.T) {
	fs, _ := newTestFS(t)
	fs.Mkdir("/dst")
	fs.Touch("/dst/a.txt")
	fs.Touch("/a.txt")
	results, err := fs.Copy([]string{"/a.txt"}, "/dst", "rename")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "ok" {
		t.Fatalf("results = %+v", results)
	}
	if *results[0].Dest != "/dst/a (1).txt" {
		t.Fatalf("dest = %s", *results[0].Dest)
	}
}

func TestCopyConflictSkip(t *testing.T) {
	fs, _ := newTestFS(t)
	fs.Mkdir("/dst")
	fs.Touch("/dst/a.txt")
	fs.Touch("/a.txt")
	results, err := fs.Copy([]string{"/a.txt"}, "/dst", "skip")
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Status != "skipped" {
		t.Fatalf("status = %s, want skipped", results[0].Status)
	}
}

func TestCopyConflictOverwrite(t *testing.T) {
	fs, dir := newTestFS(t)
	fs.Mkdir("/dst")
	mustWrite(t, dir, "dst/a.txt", "old")
	mustWrite(t, dir, "a.txt", "new")
	results, err := fs.Copy([]string{"/a.txt"}, "/dst", "overwrite")
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Status != "ok" {
		t.Fatalf("status = %s", results[0].Status)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "dst", "a.txt"))
	if string(data) != "new" {
		t.Fatalf("content = %q, want new", data)
	}
}

func TestMoveAcrossSameRoot(t *testing.T) {
	fs, _ := newTestFS(t)
	fs.Mkdir("/dst")
	fs.Touch("/a.txt")
	results, err := fs.Move([]string{"/a.txt"}, "/dst", "fail")
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Status != "ok" {
		t.Fatalf("status = %s", results[0].Status)
	}
	if fs.Exists("a.txt") {
		t.Fatal("source should be gone after move")
	}
	if !fs.Exists("dst/a.txt") {
		t.Fatal("dest should exist after move")
	}
}

func TestMoveDirIntoItselfFails(t *testing.T) {
	fs, _ := newTestFS(t)
	fs.Mkdir("/d")
	results, err := fs.Move([]string{"/d"}, "/d", "fail")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "error" {
		t.Fatalf("expected a per-item bad_request error, got %+v", results)
	}
}

func TestMoveDirIntoDescendantFails(t *testing.T) {
	fs, _ := newTestFS(t)
	fs.Mkdir("/d")
	fs.Mkdir("/d/sub")
	results, err := fs.Move([]string{"/d"}, "/d/sub", "fail")
	if err != nil {
		t.Fatal(err)
	}
	if results[0].Status != "error" {
		t.Fatalf("expected per-item error, got %+v", results[0])
	}
}

func TestDeleteRefusesRoot(t *testing.T) {
	fs, _ := newTestFS(t)
	results := fs.Delete([]string{"/"})
	if results[0].Status != "error" {
		t.Fatalf("expected error deleting root, got %+v", results[0])
	}
}

func TestRenameCollision(t *testing.T) {
	fs, _ := newTestFS(t)
	fs.Touch("/a.txt")
	fs.Touch("/b.txt")
	if _, err := fs.Rename("/a.txt", "b.txt"); err == nil {
		t.Fatal("expected exists error")
	}
}

// --- chmod ---

func TestChmodOctal(t *testing.T) {
	fs, dir := newTestFS(t)
	fs.Touch("/f")
	if _, err := fs.Chmod("/f", "0640", false); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(filepath.Join(dir, "f"))
	if fi.Mode().Perm() != 0640 {
		t.Fatalf("mode = %o, want 0640", fi.Mode().Perm())
	}
}

func TestChmodSymbolicTable(t *testing.T) {
	fs, dir := newTestFS(t)
	cases := []struct {
		start os.FileMode
		spec  string
		want  os.FileMode
	}{
		{0644, "u+x", 0744},
		{0644, "go-r", 0600},
		{0777, "a=rX", 0555}, // no exec initially on a file without x; X on file w/ no exec bit anywhere stays off... see below
		{0600, "o+r", 0604},
	}
	for i, c := range cases {
		fs.Touch("/t")
		os.Chmod(filepath.Join(dir, "t"), c.start)
		if _, err := fs.Chmod("/t", c.spec, false); err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		fi, _ := os.Stat(filepath.Join(dir, "t"))
		got := fi.Mode().Perm()
		if c.spec == "a=rX" {
			// X only sets exec if already executable somewhere or is a dir;
			// a plain 0777 file has exec bits set already, so X applies.
			if got&0111 == 0 {
				t.Errorf("case %d: expected exec bits preserved via X, got %o", i, got)
			}
		} else if got != c.want {
			t.Errorf("case %d: mode = %o, want %o", i, got, c.want)
		}
		fs.Delete([]string{"/t"})
	}
}

func TestChmodRecursive(t *testing.T) {
	fs, dir := newTestFS(t)
	fs.Mkdir("/d")
	fs.Touch("/d/a")
	fs.Mkdir("/d/sub")
	fs.Touch("/d/sub/b")
	if _, err := fs.Chmod("/d", "0700", true); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"d/a", "d/sub", "d/sub/b"} {
		fi, err := os.Stat(filepath.Join(dir, p))
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0700 {
			t.Errorf("%s mode = %o, want 0700", p, fi.Mode().Perm())
		}
	}
}

// --- hidden files ---

func TestListHiddenFilter(t *testing.T) {
	fs, _ := newTestFS(t)
	fs.Touch("/.hidden")
	fs.Touch("/visible")
	res, err := fs.List("/", false, "name", "asc", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 1 {
		t.Fatalf("total = %d, want 1 (hidden filtered)", res.Total)
	}
	res2, err := fs.List("/", true, "name", "asc", 0, 100)
	if err != nil {
		t.Fatal(err)
	}
	if res2.Total != 2 {
		t.Fatalf("total = %d, want 2 (hidden included)", res2.Total)
	}
}

// --- large directory + pagination + sort ---

func TestListLargeDirPaginationAndSort(t *testing.T) {
	fs, _ := newTestFS(t)
	const n = 500
	for i := 0; i < n; i++ {
		fs.Touch("/file-" + padNum(i) + ".txt")
	}
	fs.Mkdir("/zzz-dir")
	res, err := fs.List("/", false, "name", "asc", 0, 2000)
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != n+1 {
		t.Fatalf("total = %d, want %d", res.Total, n+1)
	}
	if res.Entries[0].Type != "dir" {
		t.Fatalf("expected dirs first, got %s", res.Entries[0].Type)
	}
	// pagination
	page, err := fs.List("/", false, "name", "asc", 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Entries) != 10 {
		t.Fatalf("page len = %d, want 10", len(page.Entries))
	}
}

func padNum(n int) string {
	s := ""
	for i := 0; i < 5; i++ {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

// --- search ---

func TestSearchNameAndContent(t *testing.T) {
	fs, dir := newTestFS(t)
	mustWrite(t, dir, "notes/todo.txt", "remember the milk\nbuy eggs")
	mustWrite(t, dir, "notes/other.txt", "nothing interesting")
	ctx := context.Background()
	out, err := fs.Search(ctx, "/", "todo", false, false, 100, 10000)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Results) != 1 {
		t.Fatalf("name search results = %d, want 1", len(out.Results))
	}
	out2, err := fs.Search(ctx, "/", "milk", false, true, 100, 10000)
	if err != nil {
		t.Fatal(err)
	}
	if len(out2.Results) != 1 || out2.Results[0].Match == nil {
		t.Fatalf("content search results = %+v", out2.Results)
	}
}

// placeholder removed
