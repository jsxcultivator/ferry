package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/jsxcultivator/ferry/internal/fsx"
)

func newTestFS(t *testing.T) (*fsx.FS, string) {
	t.Helper()
	dir := t.TempDir()
	f, err := fsx.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f, dir
}

func writeZipArchive(t *testing.T, dir, name string, entries map[string]string, dirs []string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, d := range dirs {
		zw.Create(d + "/")
	}
	for n, content := range entries {
		w, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(content))
	}
	zw.Close()
	f.Close()
	return path
}

func uploadArchiveToFS(t *testing.T, fs *fsx.FS, virt, hostPath string) {
	t.Helper()
	data, err := os.ReadFile(hostPath)
	if err != nil {
		t.Fatal(err)
	}
	rel, _, _ := fsx.CleanVirtual(virt)
	if err := fs.Root().WriteFile(rel, data, 0644); err != nil {
		t.Fatal(err)
	}
}

func TestExtract_ZipSlipRejected(t *testing.T) {
	fs, dir := newTestFS(t)
	hostDir := t.TempDir()
	zipPath := writeZipArchive(t, hostDir, "evil.zip", map[string]string{
		"../../outside.txt": "pwned",
	}, nil)
	uploadArchiveToFS(t, fs, "/evil.zip", zipPath)
	_ = dir
	if _, err := Extract(fs, "/evil.zip", "/out", "fail", Guards{MaxBytes: 1 << 30, MaxFiles: 1000}); err == nil {
		t.Fatal("expected zip-slip to be rejected")
	}
	// Nothing should have escaped onto the real disk above dir.
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "outside.txt")); err == nil {
		t.Fatal("zip-slip escaped the sandbox")
	}
}

func TestExtract_SymlinkEntrySkipped(t *testing.T) {
	fs, _ := newTestFS(t)
	hostDir := t.TempDir()
	path := filepath.Join(hostDir, "sym.zip")
	f, _ := os.Create(path)
	zw := zip.NewWriter(f)
	hdr := &zip.FileHeader{Name: "evillink"}
	hdr.SetMode(os.ModeSymlink | 0777)
	w, _ := zw.CreateHeader(hdr)
	w.Write([]byte("/etc/passwd"))
	zw.Close()
	f.Close()
	uploadArchiveToFS(t, fs, "/sym.zip", path)
	res, err := Extract(fs, "/sym.zip", "/out", "fail", Guards{MaxBytes: 1 << 30, MaxFiles: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 0 {
		t.Fatalf("expected the symlink entry to be skipped, files=%d", res.Files)
	}
	rel, _, _ := fsx.CleanVirtual("/out/evillink")
	if _, err := fs.Root().Lstat(rel); err == nil {
		t.Fatal("symlink entry should not have been created")
	}
}

func TestExtract_MaxFilesGuard(t *testing.T) {
	fs, _ := newTestFS(t)
	hostDir := t.TempDir()
	entries := map[string]string{}
	for i := 0; i < 50; i++ {
		entries[filepath.ToSlash(filepath.Join("f", itoa(i)))] = "x"
	}
	zipPath := writeZipArchive(t, hostDir, "many.zip", entries, nil)
	uploadArchiveToFS(t, fs, "/many.zip", zipPath)
	if _, err := Extract(fs, "/many.zip", "/out", "fail", Guards{MaxBytes: 1 << 30, MaxFiles: 10}); err == nil {
		t.Fatal("expected max-files guard to trigger")
	}
	// On failure, the destination should be cleaned up.
	rel, _, _ := fsx.CleanVirtual("/out")
	if _, err := fs.Root().Lstat(rel); err == nil {
		t.Fatal("destination should have been removed on failure")
	}
}

func TestExtract_MaxBytesGuard(t *testing.T) {
	fs, _ := newTestFS(t)
	hostDir := t.TempDir()
	big := bytes.Repeat([]byte("a"), 2000)
	zipPath := writeZipArchive(t, hostDir, "big.zip", map[string]string{"big.txt": string(big)}, nil)
	uploadArchiveToFS(t, fs, "/big.zip", zipPath)
	if _, err := Extract(fs, "/big.zip", "/out", "fail", Guards{MaxBytes: 100, MaxFiles: 1000}); err == nil {
		t.Fatal("expected max-bytes guard to trigger")
	}
}

func TestExtract_TarSlipRejected(t *testing.T) {
	fs, _ := newTestFS(t)
	hostDir := t.TempDir()
	path := filepath.Join(hostDir, "evil.tar")
	f, _ := os.Create(path)
	tw := tar.NewWriter(f)
	hdr := &tar.Header{Name: "../../outside.txt", Size: 5, Mode: 0644, Typeflag: tar.TypeReg}
	tw.WriteHeader(hdr)
	tw.Write([]byte("pwned"))
	tw.Close()
	f.Close()
	uploadArchiveToFS(t, fs, "/evil.tar", path)
	if _, err := Extract(fs, "/evil.tar", "/out", "fail", Guards{MaxBytes: 1 << 30, MaxFiles: 1000}); err == nil {
		t.Fatal("expected tar-slip to be rejected")
	}
}

func TestExtract_TarHardlinkSkipped(t *testing.T) {
	fs, _ := newTestFS(t)
	hostDir := t.TempDir()
	path := filepath.Join(hostDir, "hl.tar")
	f, _ := os.Create(path)
	tw := tar.NewWriter(f)
	tw.WriteHeader(&tar.Header{Name: "real.txt", Size: 1, Mode: 0644, Typeflag: tar.TypeReg})
	tw.Write([]byte("x"))
	tw.WriteHeader(&tar.Header{Name: "hardlink", Linkname: "real.txt", Typeflag: tar.TypeLink})
	tw.Close()
	f.Close()
	uploadArchiveToFS(t, fs, "/hl.tar", path)
	res, err := Extract(fs, "/hl.tar", "/out", "fail", Guards{MaxBytes: 1 << 30, MaxFiles: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 1 {
		t.Fatalf("expected only the regular file extracted, got %d", res.Files)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// TestExtract_TarSetuidStripped confirms a tar entry claiming mode 4755
// (setuid) ends up as a plain 0755 file after extraction -- a setuid
// binary planted via an uploaded archive must never actually become
// setuid on disk.
func TestExtract_TarSetuidStripped(t *testing.T) {
	fsys, dir := newTestFS(t)
	hostDir := t.TempDir()
	path := filepath.Join(hostDir, "setuid.tar")
	f, _ := os.Create(path)
	tw := tar.NewWriter(f)
	tw.WriteHeader(&tar.Header{Name: "evil", Size: 1, Mode: 04755, Typeflag: tar.TypeReg})
	tw.Write([]byte("x"))
	tw.Close()
	f.Close()
	uploadArchiveToFS(t, fsys, "/setuid.tar", path)
	if _, err := Extract(fsys, "/setuid.tar", "/out", "fail", Guards{MaxBytes: 1 << 30, MaxFiles: 1000}); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Lstat(filepath.Join(dir, "out", "evil"))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSetuid != 0 {
		t.Fatalf("extracted file kept the setuid bit: %v", fi.Mode())
	}
}

// TestExtract_AbsoluteZipEntryRejected confirms a zip entry whose name
// starts with "/" is rejected outright rather than silently rooted
// somewhere unexpected.
func TestExtract_AbsoluteZipEntryRejected(t *testing.T) {
	fsys, _ := newTestFS(t)
	hostDir := t.TempDir()
	zipPath := writeZipArchive(t, hostDir, "abs.zip", map[string]string{"/etc/passwd": "pwned"}, nil)
	uploadArchiveToFS(t, fsys, "/abs.zip", zipPath)
	if _, err := Extract(fsys, "/abs.zip", "/out", "fail", Guards{MaxBytes: 1 << 30, MaxFiles: 1000}); err == nil {
		t.Fatal("expected an absolute zip entry name to be rejected")
	}
}

// TestExtract_DuplicateEntryFailsSafely confirms that when the same
// destination path appears twice in an archive, the default "fail"
// conflict policy aborts rather than silently letting the second entry
// overwrite the first.
func TestExtract_DuplicateEntryFailsSafely(t *testing.T) {
	fsys, _ := newTestFS(t)
	hostDir := t.TempDir()
	path := filepath.Join(hostDir, "dup.tar")
	f, _ := os.Create(path)
	tw := tar.NewWriter(f)
	tw.WriteHeader(&tar.Header{Name: "a.txt", Size: 5, Mode: 0644, Typeflag: tar.TypeReg})
	tw.Write([]byte("first"))
	tw.WriteHeader(&tar.Header{Name: "a.txt", Size: 6, Mode: 0644, Typeflag: tar.TypeReg})
	tw.Write([]byte("second"))
	tw.Close()
	f.Close()
	uploadArchiveToFS(t, fsys, "/dup.tar", path)
	if _, err := Extract(fsys, "/dup.tar", "/out", "fail", Guards{MaxBytes: 1 << 30, MaxFiles: 1000}); err == nil {
		t.Fatal("expected the duplicate entry to abort extraction under the fail policy")
	}
}
