package store

import (
	"database/sql"
	"time"
)

// Session mirrors the sessions table.
type Session struct {
	ID         string
	UserID     int64
	TokenHash  string
	CSRF       string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
	IP         string
	UserAgent  string
}

func (db *DB) CreateSession(s *Session) error {
	_, err := db.Exec(`INSERT INTO sessions(id, user_id, token_hash, csrf, created_at, last_seen_at, expires_at, ip, user_agent)
		VALUES(?,?,?,?,?,?,?,?,?)`,
		s.ID, s.UserID, s.TokenHash, s.CSRF,
		s.CreatedAt.UTC().Format(time.RFC3339Nano), s.LastSeenAt.UTC().Format(time.RFC3339Nano),
		s.ExpiresAt.UTC().Format(time.RFC3339Nano), s.IP, s.UserAgent)
	return err
}

func scanSession(row interface{ Scan(...any) error }) (*Session, error) {
	var s Session
	var created, lastSeen, expires string
	if err := row.Scan(&s.ID, &s.UserID, &s.TokenHash, &s.CSRF, &created, &lastSeen, &expires, &s.IP, &s.UserAgent); err != nil {
		return nil, err
	}
	s.CreatedAt, _ = time.Parse(time.RFC3339, created)
	s.LastSeenAt, _ = time.Parse(time.RFC3339, lastSeen)
	s.ExpiresAt, _ = time.Parse(time.RFC3339, expires)
	return &s, nil
}

const sessionCols = `id, user_id, token_hash, csrf, created_at, last_seen_at, expires_at, ip, user_agent`

func (db *DB) GetSessionByTokenHash(hash string) (*Session, error) {
	row := db.QueryRow(`SELECT `+sessionCols+` FROM sessions WHERE token_hash=?`, hash)
	s, err := scanSession(row)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	return s, err
}

func (db *DB) GetSession(id string) (*Session, error) {
	row := db.QueryRow(`SELECT `+sessionCols+` FROM sessions WHERE id=?`, id)
	s, err := scanSession(row)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	return s, err
}

func (db *DB) ListSessionsForUser(userID int64) ([]*Session, error) {
	rows, err := db.Query(`SELECT `+sessionCols+` FROM sessions WHERE user_id=? ORDER BY created_at DESC`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Session
	for rows.Next() {
		s, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// TouchSession updates last_seen_at; callers throttle calls to this.
func (db *DB) TouchSession(id string, when time.Time) error {
	_, err := db.Exec(`UPDATE sessions SET last_seen_at=? WHERE id=?`, when.UTC().Format(time.RFC3339Nano), id)
	return err
}

func (db *DB) DeleteSession(id string) error {
	_, err := db.Exec(`DELETE FROM sessions WHERE id=?`, id)
	return err
}

// DeleteOtherSessions removes every session for userID except keepID.
func (db *DB) DeleteOtherSessions(userID int64, keepID string) error {
	_, err := db.Exec(`DELETE FROM sessions WHERE user_id=? AND id<>?`, userID, keepID)
	return err
}

func (db *DB) DeleteExpiredSessions(now time.Time) error {
	_, err := db.Exec(`DELETE FROM sessions WHERE expires_at<?`, now.UTC().Format(time.RFC3339Nano))
	return err
}
