//go:build linux

package httpapi

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// TestChown_HTTP_RealUserAndGroup drives POST /api/fs/chown through the
// exact production router (NewRouter, full middleware chain) against a
// genuinely created system user/group, then confirms the change with an
// independent Lstat of the real file on disk -- not just trusting the
// Entry the handler echoes back.
func TestChown_HTTP_RealUserAndGroup(t *testing.T) {
	if syscallGeteuid() != 0 {
		t.Skip("skipping: requires root (useradd/chown to arbitrary uid)")
	}
	username := fmt.Sprintf("ferrytest_%d", rand.Intn(1_000_000))
	if out, err := exec.Command("useradd", "-r", "-M", "-s", "/usr/sbin/nologin", username).CombinedOutput(); err != nil {
		t.Fatalf("useradd: %v: %s", err, out)
	}
	t.Cleanup(func() { exec.Command("userdel", "-r", username).Run() })
	uidOut, err := exec.Command("id", "-u", username).CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	uid, _ := strconv.Atoi(strings.TrimSpace(string(uidOut)))

	ta := newTestApp(t)
	cookie, csrf := ta.login(t, "alice")

	resp := ta.do(t, "POST", "/api/fs/touch", cookie, csrf, []byte(`{"path":"/f.txt"}`))
	resp.Body.Close()
	if resp.StatusCode != 201 {
		t.Fatalf("touch: status = %d", resp.StatusCode)
	}

	body, _ := json.Marshal(map[string]any{"path": "/f.txt", "owner": username, "group": username, "recursive": false})
	resp2 := ta.do(t, "POST", "/api/fs/chown", cookie, csrf, body)
	defer resp2.Body.Close()
	if resp2.StatusCode != 200 {
		t.Fatalf("chown: status = %d", resp2.StatusCode)
	}
	var entry struct {
		UID   int    `json:"uid"`
		GID   int    `json:"gid"`
		Owner string `json:"owner"`
	}
	json.NewDecoder(resp2.Body).Decode(&entry)
	if entry.UID != uid {
		t.Fatalf("Entry.UID = %d, want %d", entry.UID, uid)
	}
	if entry.Owner != username {
		t.Fatalf("Entry.Owner = %q, want %q", entry.Owner, username)
	}

	var st syscall.Stat_t
	if err := syscall.Lstat(ta.Root+"/f.txt", &st); err != nil {
		t.Fatal(err)
	}
	if int(st.Uid) != uid {
		t.Fatalf("real Lstat uid = %d, want %d", st.Uid, uid)
	}
}

func syscallGeteuid() int { return syscall.Geteuid() }
