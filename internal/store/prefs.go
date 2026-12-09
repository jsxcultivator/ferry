package store

import (
	"database/sql"
	"time"
)

// GetPrefs returns the raw JSON prefs blob for a user ("{}" if unset).
func (db *DB) GetPrefs(userID int64) (string, error) {
	var data string
	err := db.QueryRow(`SELECT data FROM prefs WHERE user_id=?`, userID).Scan(&data)
	if err == sql.ErrNoRows {
		return "{}", nil
	}
	return data, err
}

// SetPrefs upserts the raw JSON prefs blob.
func (db *DB) SetPrefs(userID int64, data string) error {
	_, err := db.Exec(`INSERT INTO prefs(user_id, data) VALUES(?,?)
		ON CONFLICT(user_id) DO UPDATE SET data=excluded.data`, userID, data)
	return err
}

// Bookmark mirrors the bookmarks table.
type Bookmark struct {
	ID        int64
	UserID    int64
	Path      string
	Label     string
	CreatedAt time.Time
}

func (db *DB) ListBookmarks(userID int64) ([]*Bookmark, error) {
	rows, err := db.Query(`SELECT id, user_id, path, label, created_at FROM bookmarks WHERE user_id=? ORDER BY created_at`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Bookmark
	for rows.Next() {
		var b Bookmark
		var created string
		if err := rows.Scan(&b.ID, &b.UserID, &b.Path, &b.Label, &created); err != nil {
			return nil, err
		}
		b.CreatedAt, _ = time.Parse(time.RFC3339, created)
		out = append(out, &b)
	}
	return out, rows.Err()
}

func (db *DB) CreateBookmark(userID int64, path, label string) (*Bookmark, error) {
	now := time.Now().UTC()
	res, err := db.Exec(`INSERT INTO bookmarks(user_id, path, label, created_at) VALUES(?,?,?,?)`,
		userID, path, label, now.Format(time.RFC3339Nano))
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Bookmark{ID: id, UserID: userID, Path: path, Label: label, CreatedAt: now}, nil
}

func (db *DB) DeleteBookmark(userID, id int64) error {
	res, err := db.Exec(`DELETE FROM bookmarks WHERE id=? AND user_id=?`, id, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (db *DB) UpdateBookmarkLabel(userID, id int64, label string) error {
	res, err := db.Exec(`UPDATE bookmarks SET label=? WHERE id=? AND user_id=?`, label, id, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Recent mirrors the recent table.
type Recent struct {
	Path     string
	Kind     string
	OpenedAt time.Time
}

func (db *DB) ListRecent(userID int64, limit int) ([]*Recent, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := db.Query(`SELECT path, kind, opened_at FROM recent WHERE user_id=? ORDER BY opened_at DESC LIMIT ?`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Recent
	for rows.Next() {
		var r Recent
		var opened string
		if err := rows.Scan(&r.Path, &r.Kind, &opened); err != nil {
			return nil, err
		}
		r.OpenedAt, _ = time.Parse(time.RFC3339, opened)
		out = append(out, &r)
	}
	return out, rows.Err()
}

// UpsertRecent records path as opened now, then trims to the 100 most
// recent entries for that user.
func (db *DB) UpsertRecent(userID int64, path, kind string) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := db.Exec(`INSERT INTO recent(user_id, path, kind, opened_at) VALUES(?,?,?,?)
		ON CONFLICT(user_id, path) DO UPDATE SET opened_at=excluded.opened_at, kind=excluded.kind`,
		userID, path, kind, now)
	if err != nil {
		return err
	}
	_, err = db.Exec(`DELETE FROM recent WHERE user_id=? AND path NOT IN (
		SELECT path FROM recent WHERE user_id=? ORDER BY opened_at DESC LIMIT 100)`, userID, userID)
	return err
}

func (db *DB) ClearRecent(userID int64) error {
	_, err := db.Exec(`DELETE FROM recent WHERE user_id=?`, userID)
	return err
}
