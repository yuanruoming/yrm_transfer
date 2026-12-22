package api

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"yrm_transfer/internal/db"
)

const (
	pageSize    = 50
	maxPageSize = 500
	maxText     = 100 * 1024
)

var (
	linkPattern = regexp.MustCompile(`(?i)^https?://\S+$`)
	idPattern   = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)
)

// classify tidies up the text and tells a single web address from other text.
// Indentation is kept: the text may be code.
func classify(raw string) (kind, text string) {
	text = strings.TrimRightFunc(strings.TrimLeft(raw, "\r\n"), unicode.IsSpace)
	if link := strings.TrimSpace(text); linkPattern.MatchString(link) {
		if u, err := url.Parse(link); err == nil && u.Host != "" {
			return "link", link
		}
	}
	return "text", text
}

func readJSON(w http.ResponseWriter, r *http.Request, limit int64, into any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, limit)).Decode(into); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return false
	}
	return true
}

func (s *Server) itemError(w http.ResponseWriter, err error) {
	if errors.Is(err, db.ErrNotFound) {
		writeError(w, http.StatusNotFound, "this item no longer exists")
		return
	}
	log.Printf("[items] %v", err)
	writeError(w, http.StatusInternalServerError, "database error")
}

func itemID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	return id
}

func (s *Server) handleListItems(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	q := db.Query{Search: strings.TrimSpace(v.Get("q")), Limit: pageSize}
	filter := v.Get("filter")
	switch filter {
	case "text", "link":
		q.Kind = filter
	case "", "all", "pin":
	default:
		writeError(w, http.StatusBadRequest, "unknown filter")
		return
	}
	q.Before, _ = strconv.ParseInt(v.Get("before"), 10, 64)
	if n, err := strconv.Atoi(v.Get("limit")); err == nil && n > 0 {
		q.Limit = min(n, maxPageSize)
	}

	pins, items, more := []db.Item{}, []db.Item{}, false
	var err error
	if q.Before == 0 {
		if pins, err = s.store.ListPins(q); err != nil {
			s.itemError(w, err)
			return
		}
	}
	if filter != "pin" {
		if items, more, err = s.store.ListItems(q); err != nil {
			s.itemError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"pins": pins, "items": items, "hasMore": more})
}

func (s *Server) handleAddItem(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ClientID   string `json:"clientId"`
		Text       string `json:"text"`
		DeviceID   string `json:"deviceId"`
		DeviceKind string `json:"deviceKind"`
	}
	// JSON escapes can take six bytes per character.
	if !readJSON(w, r, 6*maxText+4096, &body) {
		return
	}
	kind, text := classify(body.Text)
	switch {
	case text == "":
		writeError(w, http.StatusBadRequest, "nothing to send")
		return
	case len(text) > maxText || !utf8.ValidString(text):
		writeError(w, http.StatusRequestEntityTooLarge, "text is too long (100 KB at most)")
		return
	case !idPattern.MatchString(body.ClientID) || !idPattern.MatchString(body.DeviceID) ||
		(body.DeviceKind != "phone" && body.DeviceKind != "computer"):
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	it, added, err := s.store.AddItem(body.ClientID, db.Item{Kind: kind, Text: text, DeviceID: body.DeviceID, DeviceKind: body.DeviceKind}, s.keepText)
	if err != nil {
		s.itemError(w, err)
		return
	}
	if added {
		s.hub.send("item", it)
	}
	writeJSON(w, http.StatusOK, it)
}

func (s *Server) handlePinItem(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Pinned bool `json:"pinned"`
	}
	if !readJSON(w, r, 1024, &body) {
		return
	}
	it, err := s.store.SetPinned(itemID(r), body.Pinned, s.keepText)
	if err != nil {
		s.itemError(w, err)
		return
	}
	s.hub.send("item", it)
	writeJSON(w, http.StatusOK, it)
}

func (s *Server) handleDeleteItem(w http.ResponseWriter, r *http.Request) {
	id := itemID(r)
	if err := s.store.DeleteItem(id); err != nil {
		s.itemError(w, err)
		return
	}
	s.hub.send("remove", map[string]int64{"id": id})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRestoreItem(w http.ResponseWriter, r *http.Request) {
	it, err := s.store.RestoreItem(itemID(r))
	if err != nil {
		s.itemError(w, err)
		return
	}
	s.hub.send("item", it)
	writeJSON(w, http.StatusOK, it)
}

// purgeLoop removes expired items at the start and then once an hour.
func (s *Server) purgeLoop() {
	for {
		ids, err := s.store.Purge()
		if err != nil {
			log.Printf("[items] clean-up failed: %v", err)
		}
		for _, id := range ids {
			s.hub.send("remove", map[string]int64{"id": id})
		}
		select {
		case <-s.done:
			return
		case <-time.After(time.Hour):
		}
	}
}
