package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

// Store wraps the SQLite database.
type Store struct {
	DB      *sql.DB
	DataDir string
}

// Open creates the data directory, opens SQLite in WAL mode and creates the tables.
func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)",
		filepath.ToSlash(filepath.Join(dataDir, "yrm_transfer.db")))
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	sqlDB.SetMaxOpenConns(1)
	if err := migrate(sqlDB); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("create tables: %w", err)
	}
	return &Store{DB: sqlDB, DataDir: dataDir}, nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.DB.Close()
}

func migrate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// The first version noted which device an item came from and knew no files.
	var old bool
	if err := tx.QueryRow(`SELECT COUNT(*) > 0 FROM pragma_table_info('items') WHERE name = 'device_id'`).Scan(&old); err != nil {
		return err
	}
	if old {
		if _, err := tx.Exec(`DROP INDEX IF EXISTS items_expires; ALTER TABLE items RENAME TO items_old`); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(schema); err != nil {
		return err
	}
	if old {
		if _, err := tx.Exec(`
			INSERT INTO items(id, client_id, kind, text, created_at, pinned_at, expires_at, deleted_at)
			SELECT id, client_id, kind, text, created_at, pinned_at, expires_at, deleted_at FROM items_old;
			DROP TABLE items_old`); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Times are Unix seconds in sessions and Unix milliseconds in items.
const schema = `
CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS sessions (
	token TEXT PRIMARY KEY,
	csrf_token TEXT NOT NULL,
	expires_at INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	last_seen_at INTEGER NOT NULL,
	remember INTEGER NOT NULL DEFAULT 1
);

-- AUTOINCREMENT: ids are the order of the timeline and must never be reused.
CREATE TABLE IF NOT EXISTS items (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	client_id TEXT NOT NULL UNIQUE,   -- made by the sender, so a retry does not add it twice
	kind TEXT NOT NULL,               -- text, link, image, video, file
	text TEXT NOT NULL,               -- the name of a file
	mime TEXT NOT NULL DEFAULT '',
	size INTEGER NOT NULL DEFAULT 0,
	ready INTEGER NOT NULL DEFAULT 1, -- 0 while a file is still being uploaded
	created_at INTEGER NOT NULL,
	pinned_at INTEGER NULL,
	expires_at INTEGER NULL,          -- NULL while pinned or uploading
	deleted_at INTEGER NULL           -- kept for a moment so that Undo works
);
CREATE INDEX IF NOT EXISTS items_expires ON items(expires_at);
`
