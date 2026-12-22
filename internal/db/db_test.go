package db

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

// The first version had device columns and no files. Its items must survive the update.
func TestMigrateFirstVersion(t *testing.T) {
	dir := t.TempDir()
	old, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "yrm_transfer.db")))
	if err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(time.Hour).UnixMilli()
	if _, err := old.Exec(`
		CREATE TABLE items (
			id INTEGER PRIMARY KEY AUTOINCREMENT, client_id TEXT NOT NULL UNIQUE, kind TEXT NOT NULL, text TEXT NOT NULL,
			device_id TEXT NOT NULL, device_kind TEXT NOT NULL, created_at INTEGER NOT NULL,
			pinned_at INTEGER NULL, expires_at INTEGER NULL, deleted_at INTEGER NULL);
		CREATE INDEX items_expires ON items(expires_at);
		INSERT INTO items VALUES(3, 'c3', 'text', 'hello', 'd', 'phone', 5, NULL, ?, NULL), (7, 'c7', 'link', 'https://a.b', 'd', 'phone', 6, 9, NULL, NULL);`, future); err != nil {
		t.Fatal(err)
	}
	old.Close()

	for range 2 { // the second start must change nothing
		s, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		items, _, err := s.ListItems(Query{Limit: 10})
		pins, _ := s.ListPins(Query{})
		if err != nil || len(items) != 1 || items[0].Text != "hello" || !items[0].Ready || len(pins) != 1 || pins[0].ID != 7 {
			t.Errorf("%v %+v %+v", err, items, pins)
		}
		var n int
		s.DB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'items_expires'`).Scan(&n)
		if n != 1 {
			t.Error("index missing")
		}
		s.Close()
	}
}
