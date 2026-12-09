package store

import (
	"database/sql"
	"errors"
	"time"
)

// ErrNotFound is returned by repo Get methods when no row matches.
var ErrNotFound = errors.New("not found")

// User mirrors the users table.
type User struct {
	ID           int64
	Username     string
	PasswordHash string
	IsAdmin      bool
	CanTerminal  bool
	ReadOnly     bool
	Root         string
	TOTPSecret   string
	TOTPPending  string
	TOTPEnabled  bool
	TOTPLastStep int64
	CreatedAt    time.Time
}

func scanUser(row interface{ Scan(...any) error }) (*User, error) {
	var u User
	var isAdmin, canTerm, ro, totpEn int
	var created string
	if err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &isAdmin, &canTerm, &ro, &u.Root,
		&u.TOTPSecret, &u.TOTPPending, &totpEn, &u.TOTPLastStep, &created); err != nil {
		return nil, err
	}
	u.IsAdmin = isAdmin != 0
	u.CanTerminal = canTerm != 0
	u.ReadOnly = ro != 0
	u.TOTPEnabled = totpEn != 0
	u.CreatedAt, _ = time.Parse(time.RFC3339, created)
	return &u, nil
}

const userCols = `id, username, password_hash, is_admin, can_terminal, read_only, root, totp_secret, totp_pending, totp_enabled, totp_last_step, created_at`

// CreateUser inserts a new user.
func (db *DB) CreateUser(u *User) (int64, error) {
	res, err := db.Exec(`INSERT INTO users(username, password_hash, is_admin, can_terminal, read_only, root, created_at)
		VALUES(?,?,?,?,?,?,?)`,
		u.Username, u.PasswordHash, boolInt(u.IsAdmin), boolInt(u.CanTerminal), boolInt(u.ReadOnly), u.Root, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (db *DB) GetUserByUsername(username string) (*User, error) {
	row := db.QueryRow(`SELECT `+userCols+` FROM users WHERE username=?`, username)
	u, err := scanUser(row)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	return u, err
}

func (db *DB) GetUserByID(id int64) (*User, error) {
	row := db.QueryRow(`SELECT `+userCols+` FROM users WHERE id=?`, id)
	u, err := scanUser(row)
	if err == sql.ErrNoRows {
		return nil, ErrNotFound
	}
	return u, err
}

func (db *DB) ListUsers() ([]*User, error) {
	rows, err := db.Query(`SELECT ` + userCols + ` FROM users ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (db *DB) CountUsers() (int, error) {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (db *DB) DeleteUser(username string) error {
	res, err := db.Exec(`DELETE FROM users WHERE username=?`, username)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (db *DB) SetPasswordHash(userID int64, hash string) error {
	_, err := db.Exec(`UPDATE users SET password_hash=? WHERE id=?`, hash, userID)
	return err
}

func (db *DB) SetTOTPPending(userID int64, secret string) error {
	_, err := db.Exec(`UPDATE users SET totp_pending=? WHERE id=?`, secret, userID)
	return err
}

func (db *DB) EnableTOTP(userID int64) error {
	_, err := db.Exec(`UPDATE users SET totp_secret=totp_pending, totp_pending='', totp_enabled=1, totp_last_step=0 WHERE id=?`, userID)
	return err
}

func (db *DB) DisableTOTP(userID int64) error {
	_, err := db.Exec(`UPDATE users SET totp_secret='', totp_pending='', totp_enabled=0, totp_last_step=0 WHERE id=?`, userID)
	return err
}

func (db *DB) ResetTOTP(userID int64) error {
	return db.DisableTOTP(userID)
}

func (db *DB) SetTOTPLastStep(userID int64, step int64) error {
	_, err := db.Exec(`UPDATE users SET totp_last_step=? WHERE id=?`, step, userID)
	return err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
