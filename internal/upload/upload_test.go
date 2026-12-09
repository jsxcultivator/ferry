package upload

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jsxcultivator/ferry/internal/apierr"
	"github.com/jsxcultivator/ferry/internal/fsx"
)

const testUserID int64 = 1
const otherUserID int64 = 2

func newTestFS(t *testing.T) *fsx.FS {
	t.Helper()
	root := t.TempDir()
	fs, err := fsx.New(root)
	if err != nil {
		t.Fatalf("fsx.New: %v", err)
	}
	t.Cleanup(func() { fs.Close() })
	return fs
}

func newTestManager(t *testing.T, chunkSize, maxBytes int64, ttl time.Duration) *Manager {
	t.Helper()
	dataDir := t.TempDir()
	m, err := NewManager(dataDir, chunkSize, maxBytes, ttl)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	return m
}

func apiCode(t *testing.T, err error) apierr.Code {
	t.Helper()
	e, ok := apierr.As(err)
	if !ok {
		t.Fatalf("error %v is not an *apierr.Error", err)
	}
	return e.Code
}

// ---------- Create ----------

func TestCreateConflictFail(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 0, time.Hour)
	if _, err := fs.Touch("/exists.txt"); err != nil {
		t.Fatalf("Touch: %v", err)
	}
	_, err := m.Create(fs, testUserID, "/", "exists.txt", 10, "fail", nil)
	if err == nil {
		t.Fatal("Create with conflict=fail over an existing file: expected error")
	}
	if got := apiCode(t, err); got != apierr.Exists {
		t.Errorf("code = %q, want %q", got, apierr.Exists)
	}
}

func TestCreateConflictRename(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 0, time.Hour)
	if _, err := fs.Touch("/dup.txt"); err != nil {
		t.Fatalf("Touch: %v", err)
	}
	meta, err := m.Create(fs, testUserID, "/", "dup.txt", 10, "rename", nil)
	if err != nil {
		t.Fatalf("Create with conflict=rename: %v", err)
	}
	if meta.Name != "dup (1).txt" {
		t.Errorf("renamed name = %q, want %q", meta.Name, "dup (1).txt")
	}
}

func TestCreateConflictOverwrite(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 0, time.Hour)
	if _, err := fs.Touch("/over.txt"); err != nil {
		t.Fatalf("Touch: %v", err)
	}
	meta, err := m.Create(fs, testUserID, "/", "over.txt", 10, "overwrite", nil)
	if err != nil {
		t.Fatalf("Create with conflict=overwrite: %v", err)
	}
	if meta.Name != "over.txt" {
		t.Errorf("name = %q, want unchanged over.txt", meta.Name)
	}
}

func TestCreateSizeOverMaxTooLarge(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 100, time.Hour)
	_, err := m.Create(fs, testUserID, "/", "big.bin", 101, "fail", nil)
	if err == nil {
		t.Fatal("expected error for size over max")
	}
	if got := apiCode(t, err); got != apierr.TooLarge {
		t.Errorf("code = %q, want %q", got, apierr.TooLarge)
	}
}

func TestCreateSizeAtMaxOK(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 100, time.Hour)
	if _, err := m.Create(fs, testUserID, "/", "big.bin", 100, "fail", nil); err != nil {
		t.Errorf("size == max unexpectedly rejected: %v", err)
	}
}

func TestCreateInvalidNames(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 0, time.Hour)
	cases := []string{
		"",
		"..",
		"../escape.txt",
		"a/../b.txt",
		"/",
		"a//b.txt", // empty segment
		"a/./b.txt",
		"with\x00null.txt",
	}
	for _, name := range cases {
		_, err := m.Create(fs, testUserID, "/", name, 10, "fail", nil)
		if err == nil {
			t.Errorf("Create(name=%q): expected error, got nil", name)
			continue
		}
		if got := apiCode(t, err); got != apierr.BadRequest {
			t.Errorf("Create(name=%q) code = %q, want %q", name, got, apierr.BadRequest)
		}
	}
}

func TestCreateSubpathName(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 0, time.Hour)
	meta, err := m.Create(fs, testUserID, "/", "photos/2024/a.jpg", 5, "fail", nil)
	if err != nil {
		t.Fatalf("Create with subpath name: %v", err)
	}
	if meta.Name != "photos/2024/a.jpg" {
		t.Errorf("Name = %q, want photos/2024/a.jpg", meta.Name)
	}
}

// ---------- Chunk PUT ----------

func TestWriteChunkOffsetMismatch(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 0, time.Hour)
	meta, err := m.Create(fs, testUserID, "/", "f.bin", 10, "fail", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, err = m.WriteChunk(testUserID, meta.ID, 5, bytes.NewReader([]byte("hello")), 1<<20)
	if err == nil {
		t.Fatal("expected conflict for wrong offset")
	}
	e, ok := apierr.As(err)
	if !ok || e.Code != apierr.Conflict {
		t.Fatalf("err = %v, want apierr.Conflict", err)
	}
	actual, ok := e.Extra["offset"]
	if !ok || actual != int64(0) {
		t.Errorf("Extra[offset] = %v, want 0", actual)
	}
}

func TestWriteChunkTooLarge(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 5, 0, time.Hour)
	meta, err := m.Create(fs, testUserID, "/", "f.bin", 100, "fail", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	_, err = m.WriteChunk(testUserID, meta.ID, 0, bytes.NewReader([]byte("0123456789")), 5)
	if err == nil {
		t.Fatal("expected too_large for an oversized chunk")
	}
	if got := apiCode(t, err); got != apierr.TooLarge {
		t.Errorf("code = %q, want %q", got, apierr.TooLarge)
	}
	// Offset must not have advanced.
	got, err := m.Get(testUserID, meta.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Offset != 0 {
		t.Errorf("Offset after rejected chunk = %d, want 0", got.Offset)
	}
}

func TestWriteChunkPastDeclaredSizeRejected(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 0, time.Hour)
	meta, err := m.Create(fs, testUserID, "/", "f.bin", 10, "fail", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	body := bytes.Repeat([]byte("x"), 20)
	_, err = m.WriteChunk(testUserID, meta.ID, 0, bytes.NewReader(body), 1<<20)
	if err == nil {
		t.Fatal("expected error writing past declared size")
	}
	if got := apiCode(t, err); got != apierr.BadRequest {
		t.Errorf("code = %q, want %q", got, apierr.BadRequest)
	}
}

func TestWriteChunkResumeViaGet(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 0, time.Hour)
	meta, err := m.Create(fs, testUserID, "/", "f.bin", 10, "fail", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	off, err := m.WriteChunk(testUserID, meta.ID, 0, bytes.NewReader([]byte("hello")), 1<<20)
	if err != nil {
		t.Fatalf("WriteChunk: %v", err)
	}
	if off != 5 {
		t.Fatalf("offset after first chunk = %d, want 5", off)
	}
	got, err := m.Get(testUserID, meta.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Offset != 5 || got.Size != 10 {
		t.Errorf("Get after resume = offset %d size %d, want 5/10", got.Offset, got.Size)
	}
	off2, err := m.WriteChunk(testUserID, meta.ID, 5, bytes.NewReader([]byte("world")), 1<<20)
	if err != nil {
		t.Fatalf("WriteChunk second half: %v", err)
	}
	if off2 != 10 {
		t.Fatalf("offset after second chunk = %d, want 10", off2)
	}
}

func TestWriteChunkConcurrentSerialized(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 0, time.Hour)
	payload := []byte("abcdefghij") // 10 bytes
	meta, err := m.Create(fs, testUserID, "/", "race.bin", int64(len(payload)), "fail", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	const n = 12
	var wg sync.WaitGroup
	results := make([]error, n)
	offsets := make([]int64, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			off, err := m.WriteChunk(testUserID, meta.ID, 0, bytes.NewReader(payload), 1<<20)
			results[i] = err
			offsets[i] = off
		}(i)
	}
	wg.Wait()

	successes := 0
	for i := 0; i < n; i++ {
		if results[i] == nil {
			successes++
			if offsets[i] != int64(len(payload)) {
				t.Errorf("goroutine %d succeeded with offset %d, want %d", i, offsets[i], len(payload))
			}
		} else if got := apiCode(t, results[i]); got != apierr.Conflict {
			t.Errorf("goroutine %d failed with code %q, want conflict", i, got)
		}
	}
	if successes != 1 {
		t.Errorf("successful concurrent writers = %d, want exactly 1 (writes must serialize)", successes)
	}

	final, err := m.Get(testUserID, meta.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if final.Offset != int64(len(payload)) {
		t.Errorf("final offset = %d, want %d (no double-write/corruption)", final.Offset, len(payload))
	}
}

// ---------- Complete ----------

func writeAll(t *testing.T, m *Manager, userID int64, id string, data []byte, maxChunk int64) {
	t.Helper()
	var off int64
	for off < int64(len(data)) {
		end := off + maxChunk
		if end > int64(len(data)) {
			end = int64(len(data))
		}
		newOff, err := m.WriteChunk(userID, id, off, bytes.NewReader(data[off:end]), maxChunk)
		if err != nil {
			t.Fatalf("WriteChunk at offset %d: %v", off, err)
		}
		off = newOff
	}
}

func randomBytes(t *testing.T, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	return b
}

func TestCompleteOffsetNotEqualSizeRejected(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 0, time.Hour)
	meta, err := m.Create(fs, testUserID, "/", "f.bin", 10, "fail", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := m.WriteChunk(testUserID, meta.ID, 0, bytes.NewReader([]byte("hi")), 1<<20); err != nil {
		t.Fatalf("WriteChunk: %v", err)
	}
	_, err = m.Complete(fs, testUserID, meta.ID)
	if err == nil {
		t.Fatal("expected error completing an incomplete upload")
	}
	if got := apiCode(t, err); got != apierr.BadRequest {
		t.Errorf("code = %q, want %q", got, apierr.BadRequest)
	}
}

func TestCompleteBytesIdenticalSHA256(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 64*1024, 0, time.Hour)
	data := randomBytes(t, 150*1024) // a few chunks, kept small
	meta, err := m.Create(fs, testUserID, "/", "payload.bin", int64(len(data)), "fail", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	writeAll(t, m, testUserID, meta.ID, data, 64*1024)
	ent, err := m.Complete(fs, testUserID, meta.ID)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if ent.Size != int64(len(data)) {
		t.Errorf("Entry.Size = %d, want %d", ent.Size, len(data))
	}
	onDisk, err := fs.Root().ReadFile("payload.bin")
	if err != nil {
		t.Fatalf("reading completed file: %v", err)
	}
	wantSum := sha256.Sum256(data)
	gotSum := sha256.Sum256(onDisk)
	if wantSum != gotSum {
		t.Error("sha256 of completed file does not match the uploaded data")
	}
}

func TestCompleteAppliesMtime(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 0, time.Hour)
	mtime := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	meta, err := m.Create(fs, testUserID, "/", "stamped.txt", 5, "fail", &mtime)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	writeAll(t, m, testUserID, meta.ID, []byte("hello"), 1<<20)
	ent, err := m.Complete(fs, testUserID, meta.ID)
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if !ent.Mtime.Equal(mtime) {
		t.Errorf("Entry.Mtime = %v, want %v", ent.Mtime, mtime)
	}
}

func TestCompleteCreatesParentDirsForSubpath(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 0, time.Hour)
	meta, err := m.Create(fs, testUserID, "/", "a/b/c/leaf.txt", 4, "fail", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	writeAll(t, m, testUserID, meta.ID, []byte("data"), 1<<20)
	if _, err := m.Complete(fs, testUserID, meta.ID); err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if _, err := fs.Root().Stat("a/b/c/leaf.txt"); err != nil {
		t.Fatalf("completed file missing at nested path: %v", err)
	}
}

func TestCompleteRenameOnLateConflict(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 0, time.Hour)
	// Destination does not exist yet, so Create keeps the original name.
	meta, err := m.Create(fs, testUserID, "/", "late.txt", 3, "rename", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if meta.Name != "late.txt" {
		t.Fatalf("Name = %q, want unchanged late.txt (no conflict yet)", meta.Name)
	}
	writeAll(t, m, testUserID, meta.ID, []byte("abc"), 1<<20)

	// Simulate something else creating the destination after Create.
	if _, err := fs.Touch("/late.txt"); err != nil {
		t.Fatalf("Touch: %v", err)
	}

	ent, err := m.Complete(fs, testUserID, meta.ID)
	if err != nil {
		t.Fatalf("Complete should rename around a late conflict, got error: %v", err)
	}
	if ent.Name != "late (1).txt" {
		t.Errorf("Entry.Name = %q, want late (1).txt", ent.Name)
	}
	// The original (empty, touched) file must be untouched.
	fi, err := fs.Root().Stat("late.txt")
	if err != nil {
		t.Fatalf("original late.txt should still exist: %v", err)
	}
	if fi.Size() != 0 {
		t.Errorf("original late.txt size = %d, want 0 (untouched)", fi.Size())
	}
}

func TestCompleteFailOnLateConflict(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 0, time.Hour)
	meta, err := m.Create(fs, testUserID, "/", "late2.txt", 3, "fail", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	writeAll(t, m, testUserID, meta.ID, []byte("abc"), 1<<20)

	if _, err := fs.Touch("/late2.txt"); err != nil {
		t.Fatalf("Touch: %v", err)
	}

	_, err = m.Complete(fs, testUserID, meta.ID)
	if err == nil {
		t.Fatal("expected Complete to fail on a late conflict with conflict=fail")
	}
	if got := apiCode(t, err); got != apierr.Exists {
		t.Errorf("code = %q, want %q", got, apierr.Exists)
	}
}

// ---------- Cancel ----------

func TestCancelDeletesTempFile(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 0, time.Hour)
	meta, err := m.Create(fs, testUserID, "/", "cancel.bin", 10, "fail", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := os.Stat(m.partPath(meta.ID)); err != nil {
		t.Fatalf("temp part file should exist after Create: %v", err)
	}
	if err := m.Cancel(testUserID, meta.ID); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if _, err := os.Stat(m.partPath(meta.ID)); !os.IsNotExist(err) {
		t.Errorf("temp part file still exists after Cancel: err=%v", err)
	}
	if _, err := os.Stat(m.metaPath(meta.ID)); !os.IsNotExist(err) {
		t.Errorf("meta file still exists after Cancel: err=%v", err)
	}
	if _, err := m.Get(testUserID, meta.ID); err == nil {
		t.Error("Get after Cancel: expected not_found")
	} else if got := apiCode(t, err); got != apierr.NotFound {
		t.Errorf("Get after Cancel code = %q, want %q", got, apierr.NotFound)
	}
}

// ---------- Ownership ----------

func TestOwnershipOtherUserDenied(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 0, time.Hour)
	meta, err := m.Create(fs, testUserID, "/", "owned.bin", 5, "fail", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	writeAll(t, m, testUserID, meta.ID, []byte("hello"), 1<<20)
	// Reset: create a fresh one so Complete still has work to do for the
	// completed-by-wrong-user case tested separately below. For PUT/GET
	// we use a not-yet-completed upload.
	meta2, err := m.Create(fs, testUserID, "/", "owned2.bin", 5, "fail", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	if _, err := m.Get(otherUserID, meta2.ID); err == nil || apiCode(t, err) != apierr.NotFound {
		t.Errorf("Get by other user: err=%v, want not_found", err)
	}
	if _, err := m.WriteChunk(otherUserID, meta2.ID, 0, bytes.NewReader([]byte("hi")), 1<<20); err == nil || apiCode(t, err) != apierr.NotFound {
		t.Errorf("WriteChunk by other user: err=%v, want not_found", err)
	}
	if _, err := m.Complete(fs, otherUserID, meta.ID); err == nil || apiCode(t, err) != apierr.NotFound {
		t.Errorf("Complete by other user: err=%v, want not_found", err)
	}
	if err := m.Cancel(otherUserID, meta2.ID); err == nil || apiCode(t, err) != apierr.NotFound {
		t.Errorf("Cancel by other user: err=%v, want not_found", err)
	}

	// Owning user can still finish normally.
	if _, err := m.Complete(fs, testUserID, meta.ID); err != nil {
		t.Errorf("owning user Complete failed: %v", err)
	}
}

// ---------- Janitor ----------

func TestJanitorRemovesIdleUploads(t *testing.T) {
	fs := newTestFS(t)
	ttl := 50 * time.Millisecond
	m := newTestManager(t, 1<<20, 0, ttl)

	stale, err := m.Create(fs, testUserID, "/", "stale.bin", 5, "fail", nil)
	if err != nil {
		t.Fatalf("Create stale: %v", err)
	}
	time.Sleep(ttl + 100*time.Millisecond)

	fresh, err := m.Create(fs, testUserID, "/", "fresh.bin", 5, "fail", nil)
	if err != nil {
		t.Fatalf("Create fresh: %v", err)
	}

	m.Janitor()

	if _, err := os.Stat(m.partPath(stale.ID)); !os.IsNotExist(err) {
		t.Errorf("stale upload part file should be removed by Janitor, err=%v", err)
	}
	if _, err := os.Stat(m.metaPath(stale.ID)); !os.IsNotExist(err) {
		t.Errorf("stale upload meta file should be removed by Janitor, err=%v", err)
	}
	if _, err := os.Stat(m.partPath(fresh.ID)); err != nil {
		t.Errorf("fresh upload should survive Janitor, err=%v", err)
	}
}

func TestStartupCleanupOfStaleTempFiles(t *testing.T) {
	fs := newTestFS(t)
	ttl := time.Hour
	m := newTestManager(t, 1<<20, 0, ttl)

	stale, err := m.Create(fs, testUserID, "/", "crashed.bin", 5, "fail", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// Simulate a server restart long after the upload went stale: rewrite
	// the sidecar's last_active to look like it happened before the TTL.
	data, err := os.ReadFile(m.metaPath(stale.ID))
	if err != nil {
		t.Fatalf("reading meta: %v", err)
	}
	var meta Meta
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatalf("unmarshal meta: %v", err)
	}
	meta.LastActive = time.Now().Add(-2 * ttl)
	rewritten, _ := json.Marshal(meta)
	if err := os.WriteFile(m.metaPath(stale.ID), rewritten, 0600); err != nil {
		t.Fatalf("rewriting meta: %v", err)
	}

	// "Startup" = a fresh Manager pointed at the same uploads dir running
	// its cleanup pass once, as the server does when it boots.
	m2, err := NewManager(filepath.Dir(m.dir), m.chunkSize, m.maxBytes, ttl)
	if err != nil {
		t.Fatalf("NewManager (restart): %v", err)
	}
	m2.Janitor()

	if _, err := os.Stat(m.partPath(stale.ID)); !os.IsNotExist(err) {
		t.Errorf("stale temp file should be cleaned up at startup, err=%v", err)
	}
}

// ---------- Temp file placement ----------

func TestTempFilesNeverInsideFerryRoot(t *testing.T) {
	fs := newTestFS(t)
	m := newTestManager(t, 1<<20, 0, time.Hour)
	meta, err := m.Create(fs, testUserID, "/", "f.bin", 5, "fail", nil)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	partPath := m.partPath(meta.ID)
	rootDir := fs.RootDir()
	absPart, err := filepath.Abs(partPath)
	if err != nil {
		t.Fatalf("Abs: %v", err)
	}
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		t.Fatalf("Abs: %v", err)
	}
	if strings.HasPrefix(absPart, absRoot+string(filepath.Separator)) || absPart == absRoot {
		t.Errorf("upload temp file %q lives inside FERRY_ROOT %q", absPart, absRoot)
	}
}

// ---------- Helpers sanity ----------

func TestPickRenamedPicksFirstFreeSlot(t *testing.T) {
	fs := newTestFS(t)
	if _, err := fs.Touch("/a.txt"); err != nil {
		t.Fatalf("Touch: %v", err)
	}
	if _, err := fs.Touch("/a (1).txt"); err != nil {
		t.Fatalf("Touch: %v", err)
	}
	got := pickRenamed(fs, "/", "a.txt")
	if got != "a (2).txt" {
		t.Errorf("pickRenamed = %q, want a (2).txt", got)
	}
}
