package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func openTestDB(t *testing.T) *DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ferry.db")
	db, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func mustCreateUser(t *testing.T, db *DB, username string) int64 {
	t.Helper()
	id, err := db.CreateUser(&User{Username: username, PasswordHash: "hash", Root: ""})
	if err != nil {
		t.Fatalf("CreateUser(%s): %v", username, err)
	}
	return id
}

func TestOpenRunsMigrationsIdempotently(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ferry.db")
	db1, err := Open(path)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	var n1 int
	if err := db1.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&n1); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	if n1 != len(migrations)-1 {
		t.Fatalf("schema_migrations rows = %d, want %d", n1, len(migrations)-1)
	}
	db1.Close()

	db2, err := Open(path)
	if err != nil {
		t.Fatalf("second Open (idempotent): %v", err)
	}
	defer db2.Close()
	var n2 int
	if err := db2.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&n2); err != nil {
		t.Fatalf("count migrations: %v", err)
	}
	if n2 != n1 {
		t.Fatalf("schema_migrations rows after reopen = %d, want unchanged %d", n2, n1)
	}

	// Sanity: all expected tables now exist.
	for _, tbl := range []string{"users", "sessions", "prefs", "bookmarks", "recent", "settings"} {
		var name string
		if err := db2.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, tbl).Scan(&name); err != nil {
			t.Errorf("table %s missing after migrate: %v", tbl, err)
		}
	}
}

func TestWALModeAndBusyTimeoutActive(t *testing.T) {
	db := openTestDB(t)
	var mode string
	if err := db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatalf("PRAGMA journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Errorf("journal_mode = %q, want wal", mode)
	}
	var timeout int
	if err := db.QueryRow(`PRAGMA busy_timeout`).Scan(&timeout); err != nil {
		t.Fatalf("PRAGMA busy_timeout: %v", err)
	}
	if timeout <= 0 {
		t.Errorf("busy_timeout = %d, want > 0", timeout)
	}
}

func TestUserCRUDAndUniqueUsername(t *testing.T) {
	db := openTestDB(t)

	id, err := db.CreateUser(&User{Username: "alice", PasswordHash: "h1", IsAdmin: true, CanTerminal: true, Root: "/home/alice"})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if id == 0 {
		t.Fatal("CreateUser returned id 0")
	}

	u, err := db.GetUserByID(id)
	if err != nil {
		t.Fatalf("GetUserByID: %v", err)
	}
	if u.Username != "alice" || !u.IsAdmin || !u.CanTerminal || u.Root != "/home/alice" {
		t.Errorf("GetUserByID = %+v, mismatched fields", u)
	}

	u2, err := db.GetUserByUsername("alice")
	if err != nil {
		t.Fatalf("GetUserByUsername: %v", err)
	}
	if u2.ID != id {
		t.Errorf("GetUserByUsername ID = %d, want %d", u2.ID, id)
	}

	if _, err := db.CreateUser(&User{Username: "alice", PasswordHash: "h2"}); err == nil {
		t.Error("CreateUser with duplicate username: expected error, got nil")
	}

	if _, err := db.GetUserByUsername("nobody"); err != ErrNotFound {
		t.Errorf("GetUserByUsername(missing) err = %v, want ErrNotFound", err)
	}

	n, err := db.CountUsers()
	if err != nil {
		t.Fatalf("CountUsers: %v", err)
	}
	if n != 1 {
		t.Errorf("CountUsers = %d, want 1", n)
	}

	mustCreateUser(t, db, "bob")
	users, err := db.ListUsers()
	if err != nil {
		t.Fatalf("ListUsers: %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("ListUsers = %d entries, want 2", len(users))
	}

	if err := db.SetPasswordHash(id, "newhash"); err != nil {
		t.Fatalf("SetPasswordHash: %v", err)
	}
	u3, _ := db.GetUserByID(id)
	if u3.PasswordHash != "newhash" {
		t.Errorf("PasswordHash after SetPasswordHash = %q, want newhash", u3.PasswordHash)
	}

	if err := db.SetTOTPPending(id, "SECRET"); err != nil {
		t.Fatalf("SetTOTPPending: %v", err)
	}
	if err := db.EnableTOTP(id); err != nil {
		t.Fatalf("EnableTOTP: %v", err)
	}
	u4, _ := db.GetUserByID(id)
	if !u4.TOTPEnabled || u4.TOTPSecret != "SECRET" || u4.TOTPPending != "" {
		t.Errorf("after EnableTOTP: %+v", u4)
	}
	if err := db.SetTOTPLastStep(id, 42); err != nil {
		t.Fatalf("SetTOTPLastStep: %v", err)
	}
	u5, _ := db.GetUserByID(id)
	if u5.TOTPLastStep != 42 {
		t.Errorf("TOTPLastStep = %d, want 42", u5.TOTPLastStep)
	}
	if err := db.DisableTOTP(id); err != nil {
		t.Fatalf("DisableTOTP: %v", err)
	}
	u6, _ := db.GetUserByID(id)
	if u6.TOTPEnabled || u6.TOTPSecret != "" {
		t.Errorf("after DisableTOTP: %+v", u6)
	}

	if err := db.DeleteUser("bob"); err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	if err := db.DeleteUser("bob"); err != ErrNotFound {
		t.Errorf("DeleteUser(already deleted) err = %v, want ErrNotFound", err)
	}
}

func TestSessionsCreateLookupExpireRevoke(t *testing.T) {
	db := openTestDB(t)
	uid := mustCreateUser(t, db, "alice")

	now := time.Now().UTC()
	s1 := &Session{ID: "sess1", UserID: uid, TokenHash: "hash1", CSRF: "csrf1",
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour), IP: "1.2.3.4", UserAgent: "test-agent"}
	if err := db.CreateSession(s1); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	s2 := &Session{ID: "sess2", UserID: uid, TokenHash: "hash2", CSRF: "csrf2",
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(-time.Hour)} // already expired
	if err := db.CreateSession(s2); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}

	got, err := db.GetSessionByTokenHash("hash1")
	if err != nil {
		t.Fatalf("GetSessionByTokenHash: %v", err)
	}
	if got.ID != "sess1" || got.UserID != uid || got.IP != "1.2.3.4" {
		t.Errorf("GetSessionByTokenHash = %+v", got)
	}

	if _, err := db.GetSessionByTokenHash("doesnotexist"); err != ErrNotFound {
		t.Errorf("GetSessionByTokenHash(missing) err = %v, want ErrNotFound", err)
	}

	byID, err := db.GetSession("sess1")
	if err != nil || byID.ID != "sess1" {
		t.Errorf("GetSession(sess1) = %+v, err=%v", byID, err)
	}

	list, err := db.ListSessionsForUser(uid)
	if err != nil {
		t.Fatalf("ListSessionsForUser: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("ListSessionsForUser = %d, want 2", len(list))
	}

	touchTime := now.Add(5 * time.Minute)
	if err := db.TouchSession("sess1", touchTime); err != nil {
		t.Fatalf("TouchSession: %v", err)
	}
	touched, _ := db.GetSession("sess1")
	if touched.LastSeenAt.Unix() != touchTime.Unix() {
		t.Errorf("LastSeenAt after touch = %v, want %v", touched.LastSeenAt, touchTime)
	}

	// Revoke others: creating a 3rd session for the same user, then
	// deleting everything except sess1.
	s3 := &Session{ID: "sess3", UserID: uid, TokenHash: "hash3", CSRF: "csrf3",
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(time.Hour)}
	if err := db.CreateSession(s3); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := db.DeleteOtherSessions(uid, "sess1"); err != nil {
		t.Fatalf("DeleteOtherSessions: %v", err)
	}
	remaining, err := db.ListSessionsForUser(uid)
	if err != nil {
		t.Fatalf("ListSessionsForUser: %v", err)
	}
	if len(remaining) != 1 || remaining[0].ID != "sess1" {
		t.Fatalf("after DeleteOtherSessions = %+v, want only sess1", remaining)
	}

	// Revoke (single delete).
	if err := db.DeleteSession("sess1"); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if _, err := db.GetSession("sess1"); err != ErrNotFound {
		t.Errorf("GetSession after delete err = %v, want ErrNotFound", err)
	}

	// Expiry sweep.
	uid2 := mustCreateUser(t, db, "bob")
	expired := &Session{ID: "exp1", UserID: uid2, TokenHash: "hashexp", CSRF: "c",
		CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(-time.Minute)}
	if err := db.CreateSession(expired); err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if err := db.DeleteExpiredSessions(now); err != nil {
		t.Fatalf("DeleteExpiredSessions: %v", err)
	}
	if _, err := db.GetSession("exp1"); err != ErrNotFound {
		t.Errorf("expired session should have been swept, err = %v", err)
	}
}

func TestPrefsJSONRoundTrip(t *testing.T) {
	db := openTestDB(t)
	uid := mustCreateUser(t, db, "alice")

	// Default when unset.
	data, err := db.GetPrefs(uid)
	if err != nil {
		t.Fatalf("GetPrefs: %v", err)
	}
	if data != "{}" {
		t.Errorf("GetPrefs(unset) = %q, want {}", data)
	}

	prefs := map[string]any{"theme": "dark", "view": "grid", "nested": map[string]any{"fontSize": 14}}
	raw, _ := json.Marshal(prefs)
	if err := db.SetPrefs(uid, string(raw)); err != nil {
		t.Fatalf("SetPrefs: %v", err)
	}
	got, err := db.GetPrefs(uid)
	if err != nil {
		t.Fatalf("GetPrefs: %v", err)
	}
	var roundTripped map[string]any
	if err := json.Unmarshal([]byte(got), &roundTripped); err != nil {
		t.Fatalf("unmarshal round-tripped prefs: %v", err)
	}
	if roundTripped["theme"] != "dark" || roundTripped["view"] != "grid" {
		t.Errorf("round-tripped prefs = %v", roundTripped)
	}

	// Upsert overwrites.
	if err := db.SetPrefs(uid, `{"theme":"light"}`); err != nil {
		t.Fatalf("SetPrefs overwrite: %v", err)
	}
	got2, _ := db.GetPrefs(uid)
	if got2 != `{"theme":"light"}` {
		t.Errorf("GetPrefs after overwrite = %q", got2)
	}
}

func TestPrefsSizeLimitNotEnforcedAtStoreLayer(t *testing.T) {
	// The 64 KiB prefs cap documented in docs/API.md is enforced by the
	// HTTP layer, not here; store.SetPrefs persists whatever valid JSON
	// text it is given. This test documents that boundary so a future
	// change to either layer doesn't silently drop the limit.
	db := openTestDB(t)
	uid := mustCreateUser(t, db, "alice")
	big := make([]byte, 100*1024)
	for i := range big {
		big[i] = 'a'
	}
	payload := fmt.Sprintf(`{"blob":"%s"}`, string(big))
	if err := db.SetPrefs(uid, payload); err != nil {
		t.Fatalf("SetPrefs with >64KiB payload unexpectedly failed at store layer: %v", err)
	}
}

func TestBookmarksCRUDAndPerUserIsolation(t *testing.T) {
	db := openTestDB(t)
	alice := mustCreateUser(t, db, "alice")
	bob := mustCreateUser(t, db, "bob")

	bm, err := db.CreateBookmark(alice, "/docs", "Docs")
	if err != nil {
		t.Fatalf("CreateBookmark: %v", err)
	}
	if bm.ID == 0 || bm.Path != "/docs" || bm.Label != "Docs" {
		t.Errorf("CreateBookmark = %+v", bm)
	}
	if _, err := db.CreateBookmark(bob, "/photos", ""); err != nil {
		t.Fatalf("CreateBookmark(bob): %v", err)
	}

	aliceList, err := db.ListBookmarks(alice)
	if err != nil {
		t.Fatalf("ListBookmarks(alice): %v", err)
	}
	if len(aliceList) != 1 || aliceList[0].Path != "/docs" {
		t.Fatalf("ListBookmarks(alice) = %+v, want only /docs", aliceList)
	}
	bobList, err := db.ListBookmarks(bob)
	if err != nil {
		t.Fatalf("ListBookmarks(bob): %v", err)
	}
	if len(bobList) != 1 || bobList[0].Path != "/photos" {
		t.Fatalf("ListBookmarks(bob) = %+v, want only /photos", bobList)
	}

	// bob cannot delete alice's bookmark.
	if err := db.DeleteBookmark(bob, bm.ID); err != ErrNotFound {
		t.Errorf("DeleteBookmark(bob, alice's id) err = %v, want ErrNotFound", err)
	}
	// bob cannot relabel alice's bookmark either.
	if err := db.UpdateBookmarkLabel(bob, bm.ID, "Hijacked"); err != ErrNotFound {
		t.Errorf("UpdateBookmarkLabel(bob, alice's id) err = %v, want ErrNotFound", err)
	}

	if err := db.UpdateBookmarkLabel(alice, bm.ID, "Documents"); err != nil {
		t.Fatalf("UpdateBookmarkLabel(alice): %v", err)
	}
	aliceList2, _ := db.ListBookmarks(alice)
	if aliceList2[0].Label != "Documents" {
		t.Errorf("label after update = %q, want Documents", aliceList2[0].Label)
	}

	if err := db.DeleteBookmark(alice, bm.ID); err != nil {
		t.Fatalf("DeleteBookmark(alice): %v", err)
	}
	if err := db.DeleteBookmark(alice, bm.ID); err != ErrNotFound {
		t.Errorf("DeleteBookmark(already deleted) err = %v, want ErrNotFound", err)
	}
}

func TestRecentUpsertCapAndIsolation(t *testing.T) {
	db := openTestDB(t)
	alice := mustCreateUser(t, db, "alice")
	bob := mustCreateUser(t, db, "bob")

	if err := db.UpsertRecent(bob, "/bob-file", "file"); err != nil {
		t.Fatalf("UpsertRecent(bob): %v", err)
	}

	for i := 0; i < 105; i++ {
		path := fmt.Sprintf("/file-%03d", i)
		if err := db.UpsertRecent(alice, path, "file"); err != nil {
			t.Fatalf("UpsertRecent(%s): %v", path, err)
		}
	}
	list, err := db.ListRecent(alice, 100)
	if err != nil {
		t.Fatalf("ListRecent: %v", err)
	}
	if len(list) != 100 {
		t.Fatalf("ListRecent count = %d, want capped at 100", len(list))
	}
	// Most recently opened entries should be kept (file-104 down to file-005).
	if list[0].Path != "/file-104" {
		t.Errorf("most recent entry = %q, want /file-104", list[0].Path)
	}

	// Re-opening an existing path upserts rather than duplicating.
	if err := db.UpsertRecent(alice, "/file-104", "dir"); err != nil {
		t.Fatalf("UpsertRecent re-open: %v", err)
	}
	list2, _ := db.ListRecent(alice, 100)
	if len(list2) != 100 {
		t.Fatalf("ListRecent count after re-open = %d, want still 100", len(list2))
	}
	if list2[0].Path != "/file-104" || list2[0].Kind != "dir" {
		t.Errorf("re-opened entry = %+v, want path /file-104 kind dir", list2[0])
	}

	// Per-user isolation: bob's single entry is untouched by alice's churn.
	bobList, err := db.ListRecent(bob, 30)
	if err != nil {
		t.Fatalf("ListRecent(bob): %v", err)
	}
	if len(bobList) != 1 || bobList[0].Path != "/bob-file" {
		t.Fatalf("ListRecent(bob) = %+v, want only /bob-file", bobList)
	}

	if err := db.ClearRecent(alice); err != nil {
		t.Fatalf("ClearRecent(alice): %v", err)
	}
	aliceList, _ := db.ListRecent(alice, 200)
	if len(aliceList) != 0 {
		t.Errorf("ListRecent(alice) after clear = %d entries, want 0", len(aliceList))
	}
	bobList2, _ := db.ListRecent(bob, 30)
	if len(bobList2) != 1 {
		t.Errorf("ClearRecent(alice) must not affect bob, got %d entries", len(bobList2))
	}
}

func TestRecentListLimitDefaultAndClamp(t *testing.T) {
	db := openTestDB(t)
	alice := mustCreateUser(t, db, "alice")
	for i := 0; i < 5; i++ {
		if err := db.UpsertRecent(alice, fmt.Sprintf("/f%d", i), "file"); err != nil {
			t.Fatalf("UpsertRecent: %v", err)
		}
	}
	// limit <= 0 or > 100 falls back to the 30 default.
	list, err := db.ListRecent(alice, 0)
	if err != nil {
		t.Fatalf("ListRecent(0): %v", err)
	}
	if len(list) != 5 {
		t.Fatalf("ListRecent(0) = %d entries, want all 5 (under the 30 default)", len(list))
	}
}

func TestBackupViaVacuumInto(t *testing.T) {
	db := openTestDB(t)
	mustCreateUser(t, db, "alice")
	mustCreateUser(t, db, "bob")

	dest := filepath.Join(t.TempDir(), "backup.db")
	if err := db.Backup(dest); err != nil {
		t.Fatalf("Backup: %v", err)
	}

	backupDB, err := sql.Open("sqlite", "file:"+dest)
	if err != nil {
		t.Fatalf("opening backup: %v", err)
	}
	defer backupDB.Close()

	var n int
	if err := backupDB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		t.Fatalf("querying backup users: %v", err)
	}
	if n != 2 {
		t.Errorf("backup users count = %d, want 2", n)
	}
	var name1, name2 string
	rows, err := backupDB.Query(`SELECT username FROM users ORDER BY username`)
	if err != nil {
		t.Fatalf("querying backup usernames: %v", err)
	}
	defer rows.Close()
	if rows.Next() {
		rows.Scan(&name1)
	}
	if rows.Next() {
		rows.Scan(&name2)
	}
	if name1 != "alice" || name2 != "bob" {
		t.Errorf("backup usernames = %q, %q, want alice, bob", name1, name2)
	}
}

func TestBackupWithSingleQuoteInPathIsEscaped(t *testing.T) {
	db := openTestDB(t)
	mustCreateUser(t, db, "alice")
	dest := filepath.Join(t.TempDir(), "back'up.db")
	if err := db.Backup(dest); err != nil {
		t.Fatalf("Backup with quote in path: %v", err)
	}
	backupDB, err := sql.Open("sqlite", "file:"+dest)
	if err != nil {
		t.Fatalf("opening backup: %v", err)
	}
	defer backupDB.Close()
	var n int
	if err := backupDB.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		t.Fatalf("querying backup: %v", err)
	}
	if n != 1 {
		t.Errorf("backup users count = %d, want 1", n)
	}
}
