//go:build linux

package fsx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// With FERRY_ROOT=/ the virtual path is the host path, and absolute
// symlinks (everywhere on a real system) must resolve instead of being
// rejected as "escaping" like they are inside a one-folder sandbox.
func TestWholeServerResolvesAbsoluteSymlinks(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "sites-available", "default")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("server {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "sites-enabled"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "sites-enabled", "default")
	if err := os.Symlink(target, link); err != nil { // absolute target
		t.Fatal(err)
	}

	whole, err := New("/")
	if err != nil {
		t.Fatal(err)
	}
	defer whole.Close()
	if !whole.Whole() {
		t.Fatal("New(\"/\") is not whole-server")
	}
	e, err := whole.Stat(link)
	if err != nil {
		t.Fatal(err)
	}
	if e.Type != "symlink" || e.LinkType != "file" {
		t.Fatalf("whole-server symlink = %s/%s, want symlink/file", e.Type, e.LinkType)
	}
	rel, _, _ := CleanVirtual(link)
	if b, err := whole.Root().ReadFile(rel); err != nil || string(b) != "server {}\n" {
		t.Fatalf("read through absolute symlink: %q %v", b, err)
	}

	// The same link inside a one-folder sandbox stays "outside".
	sandbox, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer sandbox.Close()
	e, err = sandbox.Stat("/sites-enabled/default")
	if err != nil {
		t.Fatal(err)
	}
	if e.LinkType != "outside" {
		t.Fatalf("sandbox symlink type = %s, want outside", e.LinkType)
	}
	if _, err := sandbox.Root().ReadFile("sites-enabled/default"); err == nil {
		t.Fatal("sandbox followed an absolute symlink")
	}
}

func TestWholeServerNeverRemovesRoot(t *testing.T) {
	whole, _ := New("/")
	if err := whole.Root().RemoveAll("."); err == nil {
		t.Fatal(`RemoveAll(".") on the whole server must fail`)
	}
	if err := whole.Root().RemoveAll("/"); err == nil {
		t.Fatal(`RemoveAll("/") on the whole server must fail`)
	}
}

func TestIsSpecial(t *testing.T) {
	for _, p := range []string{"/dev/zero", "/dev/null"} {
		fi, err := os.Stat(p)
		if err != nil {
			t.Skip(err)
		}
		if !IsSpecial(fi) {
			t.Errorf("%s not detected as special", p)
		}
	}
	fi, _ := os.Stat("/etc/hostname")
	if fi != nil && IsSpecial(fi) {
		t.Error("/etc/hostname detected as special")
	}
}

func TestWholeServerSearchSkipsPseudoFilesystems(t *testing.T) {
	whole, _ := New("/")
	out, err := whole.Search(t.Context(), "/", "self", true, false, 50, 3000)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range out.Results {
		if p := r.Entry.Path; strings.HasPrefix(p, "/proc/") || strings.HasPrefix(p, "/sys/") || strings.HasPrefix(p, "/dev/") || p == "/proc/self" {
			t.Fatalf("search entered a pseudo filesystem: %s", r.Entry.Path)
		}
	}
}
