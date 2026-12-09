//go:build linux

package fsx

import (
	"fmt"
	"io"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/jsxcultivator/ferry/internal/apierr"
)

// copyExecutable copies src to dst with world-read+execute permissions, so
// an unprivileged re-exec target isn't blocked by a 0700 go-build tmp dir
// it can't even traverse into.
func copyExecutable(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// requireRoot skips the test unless running as root, since useradd/chown
// to an arbitrary uid and dropping privileges both require it. The real
// test box (FERRY_SLOT=... runner) runs as root; a developer's machine or
// CI container usually doesn't, so this degrades to a skip rather than a
// failure everywhere else.
func requireRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("skipping: requires root (useradd/chown to arbitrary uid)")
	}
}

// createTempUser makes a system user named ferrytest_<rand> (useradd -r -M:
// no home dir, system uid range) and registers cleanup to remove it even if
// the test fails partway through. Returns the username, uid and gid of its
// primary group.
func createTempUser(t *testing.T) (username string, uid, gid int) {
	t.Helper()
	requireRoot(t)
	username = fmt.Sprintf("ferrytest_%d", rand.Intn(1_000_000))
	if out, err := exec.Command("useradd", "-r", "-M", "-s", "/usr/sbin/nologin", username).CombinedOutput(); err != nil {
		t.Fatalf("useradd %s: %v: %s", username, err, out)
	}
	t.Cleanup(func() {
		if out, err := exec.Command("userdel", "-r", username).CombinedOutput(); err != nil {
			// -r also tries to remove a home dir that doesn't exist with -M;
			// that's a benign warning, so only fail loudly if the user is
			// still present afterward.
			if _, lookErr := exec.Command("id", "-u", username).CombinedOutput(); lookErr == nil {
				t.Errorf("userdel %s left the user behind: %v: %s", username, err, out)
			}
		}
	})
	out, err := exec.Command("id", "-u", username).CombinedOutput()
	if err != nil {
		t.Fatalf("id -u %s: %v: %s", username, err, out)
	}
	uid, err = strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatalf("parse uid: %v", err)
	}
	out, err = exec.Command("id", "-g", username).CombinedOutput()
	if err != nil {
		t.Fatalf("id -g %s: %v: %s", username, err, out)
	}
	gid, err = strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatalf("parse gid: %v", err)
	}
	return username, uid, gid
}

// TestChown_RealUserAndGroup_FileAndRecursiveDir exercises fsx.Chown
// against a genuinely created system user/group (not a faked Stat_t), on
// both a single file and a directory tree with chown's recursive flag, and
// confirms the new ownership through an independent Lstat plus the owner
// names fsx reports in Entry.
func TestChown_RealUserAndGroup_FileAndRecursiveDir(t *testing.T) {
	username, uid, gid := createTempUser(t)
	fsys, dir := newTestFS(t)

	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "d", "sub"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "d", "a.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "d", "sub", "b.txt"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	// Single file, non-recursive.
	entry, err := fsys.Chown("/f.txt", username, username, false)
	if err != nil {
		t.Fatalf("Chown file: %v", err)
	}
	if entry.UID != uid || entry.GID != gid {
		t.Fatalf("Entry uid/gid = %d/%d, want %d/%d", entry.UID, entry.GID, uid, gid)
	}
	if entry.Owner != username || entry.Group != username {
		t.Fatalf("Entry owner/group = %q/%q, want %q/%q", entry.Owner, entry.Group, username, username)
	}
	var st syscall.Stat_t
	if err := syscall.Lstat(filepath.Join(dir, "f.txt"), &st); err != nil {
		t.Fatal(err)
	}
	if int(st.Uid) != uid || int(st.Gid) != gid {
		t.Fatalf("real Lstat uid/gid = %d/%d, want %d/%d", st.Uid, st.Gid, uid, gid)
	}

	// Directory, recursive: every descendant must change too.
	if _, err := fsys.Chown("/d", username, username, true); err != nil {
		t.Fatalf("Chown dir recursive: %v", err)
	}
	for _, rel := range []string{"d", filepath.Join("d", "a.txt"), filepath.Join("d", "sub"), filepath.Join("d", "sub", "b.txt")} {
		var st syscall.Stat_t
		full := filepath.Join(dir, rel)
		if err := syscall.Lstat(full, &st); err != nil {
			t.Fatal(err)
		}
		if int(st.Uid) != uid || int(st.Gid) != gid {
			t.Errorf("%s: uid/gid = %d/%d, want %d/%d", rel, st.Uid, st.Gid, uid, gid)
		}
	}
}

// TestChown_PermissionDenied_UnprivilegedProcess re-execs this test binary
// as the freshly created unprivileged user and has it attempt to chown (via
// fsx, i.e. through os.Root like the real server) a file it does not own,
// inside a directory that the unprivileged user CAN read/traverse (0755)
// but cannot act as root within. It asserts the request fails with
// apierr.PermissionDenied and that the message names the process user.
//
// This is driven through a re-exec rather than this test process dropping
// its own privileges permanently, because Go does not support reliably and
// reversibly dropping to an unprivileged uid mid-process (other goroutines,
// the test runner's own cleanup, etc.) -- re-exec is the standard pattern.
func TestChown_PermissionDenied_UnprivilegedProcess(t *testing.T) {
	if os.Getenv("FERRY_CHOWN_HELPER") == "1" {
		// Child mode: we're already running as the unprivileged user
		// (set up entirely by the parent invocation below). Exercise the
		// exact fsx.Chown path the server uses and report the outcome on
		// stdout for the parent to assert on, since t.Skip/t.Fatal in this
		// re-exec'd process would otherwise just look like a normal `go
		// test` run to anyone reading output casually.
		fsys, err := New(os.Getenv("FERRY_CHOWN_ROOT"))
		if err != nil {
			fmt.Println("OPEN_ERR:" + err.Error())
			os.Exit(2)
		}
		defer fsys.Close()
		_, cerr := fsys.Chown("/root-owned.txt", "0", "0", false)
		if cerr == nil {
			fmt.Println("UNEXPECTED_SUCCESS")
			os.Exit(3)
		}
		ae, ok := apierr.As(cerr)
		if !ok {
			fmt.Println("NOT_API_ERROR:" + cerr.Error())
			os.Exit(4)
		}
		fmt.Printf("CODE:%s\nMESSAGE:%s\n", ae.Code, ae.Message)
		return
	}

	username, uid, gid := createTempUser(t)

	// internal/fsx's own package test dir under /root/ferry-test is 0700,
	// so an unprivileged user can't even traverse to it. Use a dedicated
	// 0755 directory under /tmp instead, per the task's own guidance.
	base := fmt.Sprintf("/tmp/ferrytest-%d", rand.Intn(1_000_000))
	if err := os.Mkdir(base, 0755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })

	// A root-owned file inside it that the unprivileged user has no
	// business chowning.
	target := filepath.Join(base, "root-owned.txt")
	if err := os.WriteFile(target, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}

	requireRoot(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// go test builds the test binary under a 0700 go-build tmp dir that an
	// unprivileged user can't even traverse to exec. Copy it somewhere
	// world-executable before re-exec'ing as the unprivileged uid.
	runnable := base + ".bin"
	if err := copyExecutable(exe, runnable); err != nil {
		t.Fatalf("copying test binary for re-exec: %v", err)
	}
	defer os.Remove(runnable)

	cmd := exec.Command(runnable, "-test.run", "TestChown_PermissionDenied_UnprivilegedProcess", "-test.v")
	cmd.Env = append(os.Environ(),
		"FERRY_CHOWN_HELPER=1",
		"FERRY_CHOWN_ROOT="+base,
		"USER="+username, // currentUsername() in fsx reads $USER for the permission_denied message
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Credential: &syscall.Credential{Uid: uint32(uid), Gid: uint32(gid)},
	}
	out, runErr := cmd.CombinedOutput()
	outStr := string(out)
	if runErr != nil && outStr == "" {
		t.Fatalf("re-exec as %s (uid=%d) failed before producing output: %v (exe=%s)", username, uid, runErr, exe)
	}
	if !strings.Contains(outStr, "CODE:permission_denied") {
		t.Fatalf("expected the unprivileged chown to fail with permission_denied; got:\n%s", outStr)
	}
	if !strings.Contains(outStr, username) {
		t.Fatalf("expected the permission_denied message to name the process user %q; got:\n%s", username, outStr)
	}
}
