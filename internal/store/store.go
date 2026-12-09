// Package store wraps the SQLite database: connection setup (WAL,
// busy_timeout), embedded migrations, and repositories for users, sessions,
// prefs, bookmarks, and recent. Ferry does not index the filesystem.
package store

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

// DB wraps the sql.DB with ferry-specific helpers.
type DB struct {
	*sql.DB
}

// Open opens (creating if needed) the SQLite database at path, sets WAL mode
// and a busy timeout, and runs pending migrations.
func Open(path string) (*DB, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)", path)
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(1) // modernc sqlite + WAL: serialize writers simply and reliably
	db := &DB{sqlDB}
	if err := db.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// Backup performs an online consistent copy via VACUUM INTO.
func (db *DB) Backup(destPath string) error {
	_, err := db.Exec(fmt.Sprintf("VACUUM INTO '%s'", escapeSQLString(destPath)))
	return err
}

func escapeSQLString(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\'' {
			out = append(out, '\'', '\'')
		} else {
			out = append(out, s[i])
		}
	}
	return string(out)
}
