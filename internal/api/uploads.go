package api

import (
	"bytes"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"yrm_transfer/internal/db"
	"yrm_transfer/internal/files"
	"yrm_transfer/internal/thumbs"
)

const (
	maxFile       = 10 << 30
	maxChunk      = 32 << 20
	maxVideoThumb = 1 << 20
	reserve       = 512 << 20 // always left free on the disk
	stallTimeout  = 60 * time.Second
	uploadMaxIdle = 24 * time.Hour // an upload nobody continued
)

// What browsers can show. Everything else, SVG and HTML above all, is only ever downloaded.
var viewable = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif",
	".webp": "image/webp", ".avif": "image/avif", ".bmp": "image/bmp",
	".mp4": "video/mp4", ".m4v": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime",
	".mkv": "video/x-matroska", ".3gp": "video/3gpp",
}

// classifyFile goes by the extension, and by the type the browser sent when there is none.
func classifyFile(name, sent string) (kind, mimeType string) {
	mimeType = viewable[strings.ToLower(path.Ext(name))]
	if mimeType == "" && path.Ext(name) == "" {
		for _, t := range viewable {
			if t == sent {
				mimeType = t
			}
		}
	}
	if mimeType == "" {
		return "file", "application/octet-stream"
	}
	kind, _, _ = strings.Cut(mimeType, "/")
	return kind, mimeType
}

// cleanName keeps the last part of a path and drops control characters.
func cleanName(name string) string {
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name))
	if name == "" || !utf8.ValidString(name) || len(name) > 1024 {
		return "file"
	}
	return name
}

func (s *Server) keep(it db.Item) time.Duration {
	if it.IsFile() {
		return s.keepFiles
	}
	return s.keepText
}

func (s *Server) addProgress(it *db.Item) {
	if !it.Ready {
		it.Received = s.files.Received(it.ID)
		it.Active = s.files.Writing(it.ID) || s.files.Idle(it.ID) < 30*time.Second
	}
}

// room reports whether another file of this size fits, next to the uploads under way.
func (s *Server) room(need int64) bool {
	_, free, err := diskSpace(s.files.Dir())
	if err != nil {
		return true // unknown: writing fails if the disk is full
	}
	uploads, err := s.store.Uploads()
	if err != nil {
		return true
	}
	for _, it := range uploads {
		if s.files.Idle(it.ID) < time.Hour {
			need += it.Size - s.files.Received(it.ID)
		}
	}
	return need+reserve <= int64(free)
}

// handleUploadStart adds an upload to the timeline. Asking again with the same clientId
// returns the existing one, to continue from what has been received.
func (s *Server) handleUploadStart(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ClientID string `json:"clientId"`
		Name     string `json:"name"`
		Mime     string `json:"mime"`
		Size     int64  `json:"size"`
		Resume   bool   `json:"resume"` // must exist already: it was not cancelled meanwhile
	}
	if !readJSON(w, r, 16*1024, &body) {
		return
	}
	if !idPattern.MatchString(body.ClientID) || body.Size < 0 {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	if body.Size > maxFile {
		writeError(w, http.StatusRequestEntityTooLarge, "files can be up to 10 GB")
		return
	}
	it, err := s.store.FindUpload(body.ClientID)
	if errors.Is(err, db.ErrNotFound) && !body.Resume {
		if !s.room(body.Size) {
			writeError(w, http.StatusInsufficientStorage, "not enough space on the server")
			return
		}
		name := cleanName(body.Name)
		kind, mimeType := classifyFile(name, body.Mime)
		var added bool
		it, added, err = s.store.AddItem(db.Item{ClientID: body.ClientID, Kind: kind, Text: name, Mime: mimeType, Size: body.Size}, 0)
		if err == nil && !added {
			err = db.ErrNotFound // sent before and deleted since: the sender takes a new id
		}
		if err == nil {
			if err = s.files.Create(it.ID); err != nil {
				_ = s.store.Forget(it.ID)
			}
		}
		if err == nil && it.Size > 0 {
			it.Active = true
			s.hub.send("item", it)
		}
	}
	if err != nil {
		s.itemError(w, err)
		return
	}
	if it.Size != body.Size || !it.IsFile() {
		writeError(w, http.StatusConflict, "this is a different file")
		return
	}
	if !it.Ready && (it.Size == 0 || s.files.Received(it.ID) == it.Size) {
		// Empty, or the server stopped just before it could mark the file as complete.
		if _, err = s.files.Append(it.ID, it.Size, it.Size, http.NoBody, func() {}, func(int64) {}); err == nil {
			it, err = s.finishUpload(it)
		}
		if err != nil {
			s.itemError(w, err)
			return
		}
	}
	s.addProgress(&it)
	writeJSON(w, http.StatusOK, it)
}

func (s *Server) finishUpload(it db.Item) (db.Item, error) {
	done, err := s.store.FinishUpload(it.ID, s.keepFiles)
	if errors.Is(err, db.ErrNotFound) {
		s.files.Remove(it.ID) // cancelled at the last moment
	}
	if err == nil {
		s.hub.send("item", done)
	}
	return done, err
}

// stallReader fails when no data arrives for a while.
type stallReader struct {
	r    io.Reader
	ctrl *http.ResponseController
	stop <-chan struct{}
}

func (s stallReader) Read(p []byte) (int, error) {
	_ = s.ctrl.SetReadDeadline(time.Now().Add(stallTimeout))
	select {
	case <-s.stop:
		return 0, errors.New("replaced by a newer request")
	default:
	}
	return s.r.Read(p)
}

// handleUploadChunk takes the next part of a file, from ?offset= on.
func (s *Server) handleUploadChunk(w http.ResponseWriter, r *http.Request) {
	it, err := s.store.GetItem(itemID(r))
	if err == nil && !it.IsFile() {
		err = db.ErrNotFound
	}
	if err != nil {
		s.itemError(w, err)
		return
	}
	if it.Ready {
		writeJSON(w, http.StatusOK, it)
		return
	}
	offset, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	if err != nil || offset < 0 {
		writeError(w, http.StatusBadRequest, "invalid offset")
		return
	}

	ctrl := http.NewResponseController(w)
	defer func() { _ = ctrl.SetReadDeadline(time.Time{}) }()
	stopped := make(chan struct{}, 1)
	stop := func() {
		select {
		case stopped <- struct{}{}:
		default:
		}
		_ = ctrl.SetReadDeadline(time.Now())
	}
	body := stallReader{r: http.MaxBytesReader(w, r.Body, maxChunk), ctrl: ctrl, stop: stopped}
	received, err := s.files.Append(it.ID, offset, it.Size, body, stop, func(n int64) {
		s.hub.send("progress", map[string]int64{"id": it.ID, "received": n})
	})
	switch {
	case errors.Is(err, files.ErrOffset), errors.Is(err, files.ErrBusy):
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "received": received})
		return
	case errors.Is(err, os.ErrNotExist):
		writeError(w, http.StatusNotFound, "this item no longer exists")
		return
	case err != nil:
		if r.Context().Err() == nil {
			log.Printf("[upload] item %d stopped at %d of %d: %v", it.ID, received, it.Size, err)
		}
		if !s.room(0) {
			writeError(w, http.StatusInsufficientStorage, "not enough space on the server")
			return
		}
		writeError(w, http.StatusServiceUnavailable, "upload interrupted")
		return
	}
	if received == it.Size {
		if it, err = s.finishUpload(it); err != nil {
			s.itemError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, it)
		return
	}
	s.hub.send("progress", map[string]int64{"id": it.ID, "received": received})
	s.addProgress(&it)
	writeJSON(w, http.StatusOK, it)
}

func (s *Server) readyFile(w http.ResponseWriter, r *http.Request) (db.Item, bool) {
	it, err := s.store.GetItem(itemID(r))
	if err == nil && (!it.IsFile() || !it.Ready) {
		err = db.ErrNotFound
	}
	if err != nil {
		s.itemError(w, err)
		return it, false
	}
	return it, true
}

// handleFile sends a file, in parts when asked to (video seeking, continued downloads).
func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) {
	it, ok := s.readyFile(w, r)
	if !ok {
		return
	}
	f, err := os.Open(s.files.Path(it.ID))
	if err != nil {
		writeError(w, http.StatusNotFound, "the file is missing on the server")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not read the file")
		return
	}
	disposition := "inline"
	if it.Kind == "file" || r.URL.Query().Has("download") {
		disposition = "attachment"
	}
	h := w.Header()
	h.Set("Content-Type", it.Mime)
	h.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": it.Text}))
	h.Set("Content-Security-Policy", "default-src 'none'; media-src 'self'; img-src 'self'; style-src 'unsafe-inline'; sandbox")
	h.Set("Cache-Control", "private, max-age=86400")
	h.Set("ETag", `"`+strconv.FormatInt(it.ID, 10)+`"`)
	http.ServeContent(w, r, "", info.ModTime(), f)
}

// handleVideoThumb takes a picture from a video, made by the browser that sends it: there is
// no video decoder here. It is decoded and made small like any other picture.
func (s *Server) handleVideoThumb(w http.ResponseWriter, r *http.Request) {
	it, err := s.store.GetItem(itemID(r))
	if err == nil && it.Kind != "video" {
		err = db.ErrNotFound
	}
	if err != nil {
		s.itemError(w, err)
		return
	}
	sent, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxVideoThumb))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "the preview is too large")
		return
	}
	s.thumbMu.Lock()
	defer s.thumbMu.Unlock()
	data, err := thumbs.Make(bytes.NewReader(sent))
	if err != nil {
		writeError(w, http.StatusBadRequest, "this is not a picture")
		return
	}
	s.saveThumb(it.ID, data)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) saveThumb(id int64, data []byte) {
	tmp := s.files.ThumbPath(id) + ".tmp"
	if os.WriteFile(tmp, data, 0o644) == nil {
		_ = os.Rename(tmp, s.files.ThumbPath(id))
	}
}

// handleThumb sends a small preview: of a picture, made on first use, or of a video, when
// the sender could make one.
func (s *Server) handleThumb(w http.ResponseWriter, r *http.Request) {
	it, ok := s.readyFile(w, r)
	if !ok {
		return
	}
	var data []byte
	err := os.ErrNotExist
	switch it.Kind {
	case "image":
		data, err = s.thumb(it.ID)
	case "video":
		data, err = os.ReadFile(s.files.ThumbPath(it.ID))
	}
	if err != nil {
		writeError(w, http.StatusNotFound, "no preview")
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(data))
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(data)
}

func (s *Server) thumb(id int64) ([]byte, error) {
	if data, err := os.ReadFile(s.files.ThumbPath(id)); err == nil {
		return data, nil
	}
	// One at a time: a large photo takes hundreds of megabytes while it is decoded.
	s.thumbMu.Lock()
	defer s.thumbMu.Unlock()
	if data, err := os.ReadFile(s.files.ThumbPath(id)); err == nil {
		return data, nil
	}
	f, err := os.Open(s.files.Path(id))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := thumbs.Make(f)
	if err != nil {
		return nil, err
	}
	s.saveThumb(id, data)
	return data, nil
}

func (s *Server) handleStorage(w http.ResponseWriter, _ *http.Request) {
	out := map[string]int64{"used": s.files.Used()}
	if _, free, err := diskSpace(s.files.Dir()); err == nil {
		out["free"] = int64(free)
	}
	writeJSON(w, http.StatusOK, out)
}
