package db

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

// UndoWindow is how long a deleted item can still be restored.
const UndoWindow = 10 * time.Minute

// ErrNotFound means the item does not exist, has expired or was deleted.
var ErrNotFound = errors.New("item not found")

// Item is one entry of the timeline.
type Item struct {
	ID        int64  `json:"id"`
	ClientID  string `json:"clientId"`
	Kind      string `json:"kind"`
	Text      string `json:"text"` // the name of a file
	Mime      string `json:"-"`
	Size      int64  `json:"size"`
	Ready     bool   `json:"ready"`
	CreatedAt int64  `json:"createdAt"`
	PinnedAt  *int64 `json:"pinnedAt"`
	ExpiresAt *int64 `json:"expiresAt"`

	// Filled in by the API while a file is being uploaded.
	Received int64 `json:"received"`
	Active   bool  `json:"active"`
}

// IsFile tells pictures, videos and files from text and links.
func (it Item) IsFile() bool {
	return it.Kind == "image" || it.Kind == "video" || it.Kind == "file"
}

const itemColumns = `id, client_id, kind, text, mime, size, ready, created_at, pinned_at, expires_at`

// alive leaves out deleted items and expired ones the hourly clean-up has not reached yet.
const alive = `deleted_at IS NULL AND (expires_at IS NULL OR expires_at > ?)`

func scanItem(row interface{ Scan(...any) error }) (Item, error) {
	var it Item
	err := row.Scan(&it.ID, &it.ClientID, &it.Kind, &it.Text, &it.Mime, &it.Size, &it.Ready, &it.CreatedAt, &it.PinnedAt, &it.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return it, err
}

func (s *Store) queryItems(query string, args ...any) ([]Item, error) {
	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Item, 0)
	for rows.Next() {
		it, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// GetItem returns one item.
func (s *Store) GetItem(id int64) (Item, error) {
	return scanItem(s.DB.QueryRow(`SELECT `+itemColumns+` FROM items WHERE id = ? AND `+alive, id, time.Now().UnixMilli()))
}

// AddItem stores a new item. Sending the same ClientID again returns the first one; added
// tells the two apart. An upload (Ready false) starts to expire when it is complete.
func (s *Store) AddItem(it Item, keep time.Duration) (saved Item, added bool, err error) {
	now := time.Now()
	var expires *int64
	if it.Ready {
		t := now.Add(keep).UnixMilli()
		expires = &t
	}
	res, err := s.DB.Exec(
		`INSERT INTO items(client_id, kind, text, mime, size, ready, created_at, expires_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(client_id) DO NOTHING`,
		it.ClientID, it.Kind, it.Text, it.Mime, it.Size, it.Ready, now.UnixMilli(), expires,
	)
	if err != nil {
		return Item{}, false, err
	}
	n, _ := res.RowsAffected()
	saved, err = scanItem(s.DB.QueryRow(`SELECT `+itemColumns+` FROM items WHERE client_id = ?`, it.ClientID))
	return saved, n == 1, err
}

// FindUpload returns the item a sender started before.
func (s *Store) FindUpload(clientID string) (Item, error) {
	return scanItem(s.DB.QueryRow(`SELECT `+itemColumns+` FROM items WHERE client_id = ? AND `+alive, clientID, time.Now().UnixMilli()))
}

// FinishUpload marks an upload as complete.
func (s *Store) FinishUpload(id int64, keep time.Duration) (Item, error) {
	if _, err := s.DB.Exec(`UPDATE items SET ready = 1, expires_at = ? WHERE id = ? AND ready = 0`, time.Now().Add(keep).UnixMilli(), id); err != nil {
		return Item{}, err
	}
	return s.GetItem(id)
}

// Uploads returns the unfinished uploads.
func (s *Store) Uploads() ([]Item, error) {
	return s.queryItems(`SELECT ` + itemColumns + ` FROM items WHERE ready = 0`)
}

// Exists also counts deleted items, which can still be restored.
func (s *Store) Exists(id int64) (bool, error) {
	var n int
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM items WHERE id = ?`, id).Scan(&n)
	return n > 0, err
}

// Forget removes an item for good, without Undo.
func (s *Store) Forget(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM items WHERE id = ?`, id)
	return err
}

// Query selects a part of the timeline.
type Query struct {
	Kind   string // "" = every kind, "file" = pictures, videos and files
	Search string
	Before int64 // only ids below this one, 0 = from the newest
	Limit  int
}

func (q Query) where() (string, []any) {
	cond, args := alive, []any{time.Now().UnixMilli()}
	if q.Kind == "file" {
		cond += ` AND kind IN ('image', 'video', 'file')`
	} else if q.Kind != "" {
		cond += ` AND kind = ?`
		args = append(args, q.Kind)
	}
	if q.Search != "" {
		cond += ` AND text LIKE ? ESCAPE '\'`
		args = append(args, "%"+strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q.Search)+"%")
	}
	return cond, args
}

// ListPins returns every matching pinned item, the last pinned first.
func (s *Store) ListPins(q Query) ([]Item, error) {
	cond, args := q.where()
	return s.queryItems(`SELECT `+itemColumns+` FROM items WHERE pinned_at IS NOT NULL AND `+cond+` ORDER BY pinned_at DESC, id DESC`, args...)
}

// ListItems returns matching items that are not pinned, newest first, and whether there are more.
func (s *Store) ListItems(q Query) ([]Item, bool, error) {
	cond, args := q.where()
	if q.Before > 0 {
		cond += ` AND id < ?`
		args = append(args, q.Before)
	}
	list, err := s.queryItems(`SELECT `+itemColumns+` FROM items WHERE pinned_at IS NULL AND `+cond+` ORDER BY id DESC LIMIT ?`, append(args, q.Limit+1)...)
	if err != nil {
		return nil, false, err
	}
	if len(list) > q.Limit {
		return list[:q.Limit], true, nil
	}
	return list, false, nil
}

// SetPinned pins or unpins an item. An unpinned item starts a new full period, otherwise
// an old one would vanish at once.
func (s *Store) SetPinned(id int64, pinned bool, keep time.Duration) (Item, error) {
	now := time.Now()
	var err error
	if pinned {
		_, err = s.DB.Exec(`UPDATE items SET pinned_at = ?, expires_at = NULL WHERE id = ? AND pinned_at IS NULL AND ready = 1 AND `+alive, now.UnixMilli(), id, now.UnixMilli())
	} else {
		_, err = s.DB.Exec(`UPDATE items SET pinned_at = NULL, expires_at = ? WHERE id = ? AND pinned_at IS NOT NULL AND `+alive, now.Add(keep).UnixMilli(), id, now.UnixMilli())
	}
	if err != nil {
		return Item{}, err
	}
	return s.GetItem(id)
}

// DeleteItem hides an item; Purge removes it for good after UndoWindow.
func (s *Store) DeleteItem(id int64) error {
	now := time.Now().UnixMilli()
	res, err := s.DB.Exec(`UPDATE items SET deleted_at = ? WHERE id = ? AND `+alive, now, id, now)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// RestoreItem undoes DeleteItem.
func (s *Store) RestoreItem(id int64) (Item, error) {
	if _, err := s.DB.Exec(`UPDATE items SET deleted_at = NULL WHERE id = ?`, id); err != nil {
		return Item{}, err
	}
	return s.GetItem(id)
}

// Purge removes expired items and those deleted more than UndoWindow ago. It returns all
// removed ids, and separately the expired ones, which open pages may still show.
func (s *Store) Purge() (removed, expired []int64, err error) {
	now := time.Now()
	rows, err := s.DB.Query(`DELETE FROM items WHERE expires_at <= ? OR deleted_at <= ? RETURNING id, deleted_at IS NULL`,
		now.UnixMilli(), now.Add(-UndoWindow).UnixMilli())
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var visible bool
		if err := rows.Scan(&id, &visible); err != nil {
			return nil, nil, err
		}
		removed = append(removed, id)
		if visible {
			expired = append(expired, id)
		}
	}
	return removed, expired, rows.Err()
}
