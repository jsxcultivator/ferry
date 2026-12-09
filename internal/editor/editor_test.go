package editor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jsxcultivator/ferry/internal/fsx"
)

func newTestFS(t *testing.T) *fsx.FS {
	t.Helper()
	dir := t.TempDir()
	f, err := fsx.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestOpenSave_UTF8RoundTrip(t *testing.T) {
	fs := newTestFS(t)
	if _, err := Save(fs, "/a.txt", "hello\nworld\n", "", "utf-8", true); err != nil {
		t.Fatal(err)
	}
	res, err := Open(fs, "/a.txt", 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if res.Content != "hello\nworld\n" || res.Encoding != "utf-8" || res.LineEnding != "lf" {
		t.Fatalf("got %+v", res)
	}
}

func TestOpenSave_UTF8BOM(t *testing.T) {
	fs := newTestFS(t)
	raw := append([]byte{0xEF, 0xBB, 0xBF}, []byte("hi")...)
	rel, _, _ := fsx.CleanVirtual("/b.txt")
	if err := fs.Root().WriteFile(rel, raw, 0644); err != nil {
		t.Fatal(err)
	}
	res, err := Open(fs, "/b.txt", 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if res.Encoding != "utf-8-bom" || res.Content != "hi" {
		t.Fatalf("got %+v", res)
	}
	if _, err := Save(fs, "/b.txt", "bye", res.Etag, "utf-8-bom", false); err != nil {
		t.Fatal(err)
	}
	data, _ := fs.Root().ReadFile(rel)
	if string(data[:3]) != "\xEF\xBB\xBF" {
		t.Fatalf("BOM not re-added: %x", data[:3])
	}
}

func TestOpenSave_Latin1(t *testing.T) {
	fs := newTestFS(t)
	rel, _, _ := fsx.CleanVirtual("/c.txt")
	// 0xE9 is 'é' in Latin-1, invalid as a lone UTF-8 continuation byte.
	raw := []byte{'c', 0xE9, 'd'}
	if err := fs.Root().WriteFile(rel, raw, 0644); err != nil {
		t.Fatal(err)
	}
	res, err := Open(fs, "/c.txt", 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if res.Encoding != "latin-1" {
		t.Fatalf("encoding = %s, want latin-1", res.Encoding)
	}
	if _, err := Save(fs, "/c.txt", res.Content, res.Etag, "latin-1", false); err != nil {
		t.Fatal(err)
	}
	data, _ := fs.Root().ReadFile(rel)
	if string(data) != string(raw) {
		t.Fatalf("round trip mismatch: %x != %x", data, raw)
	}
}

func TestOpen_BinaryDetection(t *testing.T) {
	fs := newTestFS(t)
	rel, _, _ := fsx.CleanVirtual("/bin.dat")
	raw := []byte{0, 1, 2, 3, 0, 5}
	fs.Root().WriteFile(rel, raw, 0644)
	if _, err := Open(fs, "/bin.dat", 1<<20); err == nil {
		t.Fatal("expected binary error")
	}
}

func TestOpen_TooLarge(t *testing.T) {
	fs := newTestFS(t)
	rel, _, _ := fsx.CleanVirtual("/big.txt")
	fs.Root().WriteFile(rel, []byte("0123456789"), 0644)
	if _, err := Open(fs, "/big.txt", 5); err == nil {
		t.Fatal("expected too_large error")
	}
}

func TestSave_StaleEtag(t *testing.T) {
	fs := newTestFS(t)
	Save(fs, "/a.txt", "v1", "", "utf-8", true)
	opened, _ := Open(fs, "/a.txt", 1<<20)
	// Someone else writes concurrently with the correct etag.
	if _, err := Save(fs, "/a.txt", "v2", opened.Etag, "utf-8", false); err != nil {
		t.Fatal(err)
	}
	// Now the original opener's save must be rejected as stale.
	if _, err := Save(fs, "/a.txt", "v3", opened.Etag, "utf-8", false); err == nil {
		t.Fatal("expected stale error")
	}
}

func TestSave_CreateExists(t *testing.T) {
	fs := newTestFS(t)
	Save(fs, "/a.txt", "v1", "", "utf-8", true)
	if _, err := Save(fs, "/a.txt", "v2", "", "utf-8", true); err == nil {
		t.Fatal("expected exists error")
	}
}

func TestSave_PreservesModeAndCRLF(t *testing.T) {
	fs := newTestFS(t)
	rel, _, _ := fsx.CleanVirtual("/m.txt")
	fs.Root().WriteFile(rel, []byte("a\r\nb\r\n"), 0600)
	opened, err := Open(fs, "/m.txt", 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if opened.LineEnding != "crlf" {
		t.Fatalf("line_ending = %s, want crlf", opened.LineEnding)
	}
	if _, err := Save(fs, "/m.txt", "a\r\nb\r\nc\r\n", opened.Etag, "utf-8", false); err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(fs.RootDir(), "m.txt")
	fi, _ := os.Stat(full)
	if fi.Mode().Perm() != 0600 {
		t.Fatalf("mode not preserved: %o", fi.Mode().Perm())
	}
	data, _ := os.ReadFile(full)
	if string(data) != "a\r\nb\r\nc\r\n" {
		t.Fatalf("content = %q", data)
	}
}
