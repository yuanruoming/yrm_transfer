// Package api serves the HTTP API and the embedded page.
package api

import (
	"context"
	"encoding/json"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"yrm_transfer/internal/auth"
	"yrm_transfer/internal/db"
	"yrm_transfer/internal/files"
	"yrm_transfer/internal/version"
)

// Server holds the dependencies of the handlers.
type Server struct {
	http.Handler
	store     *db.Store
	auth      *auth.Manager
	files     *files.Store
	webFS     fs.FS
	hub       *hub
	keepText  time.Duration
	keepFiles time.Duration
	thumbMu   sync.Mutex
	done      chan struct{}
}

// New builds the server. Items are kept for keepText or keepFiles unless pinned.
func New(store *db.Store, authMgr *auth.Manager, fileStore *files.Store, webDist fs.FS, keepText, keepFiles time.Duration) *Server {
	s := &Server{
		store: store, auth: authMgr, files: fileStore, webFS: webDist, hub: newHub(),
		keepText: keepText, keepFiles: keepFiles, done: make(chan struct{}),
	}

	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders)
	r.Route("/api", func(api chi.Router) {
		api.Get("/health", s.handleHealth)
		api.Get("/bootstrap", s.handleBootstrap)
		api.Post("/auth/setup", s.handleSetup)
		api.Post("/auth/login", s.handleLogin)

		api.Group(func(p chi.Router) {
			p.Use(s.auth.RequireAdmin)
			p.Post("/auth/password", s.handleChangePassword)
			p.Post("/auth/logout", s.handleLogout)
			p.Post("/auth/logout-all", s.handleLogoutAll)

			p.Get("/events", s.handleEvents)
			p.Get("/items", s.handleListItems)
			p.Post("/items", s.handleAddItem)
			p.Post("/items/{id}/pin", s.handlePinItem)
			p.Post("/items/{id}/restore", s.handleRestoreItem)
			p.Delete("/items/{id}", s.handleDeleteItem)
			p.Get("/items/{id}/file", s.handleFile)
			p.Get("/items/{id}/thumb", s.handleThumb)
			p.Put("/items/{id}/thumb", s.handleVideoThumb)
			p.Post("/uploads", s.handleUploadStart)
			p.Put("/uploads/{id}", s.handleUploadChunk)
			p.Get("/storage", s.handleStorage)
		})
		api.NotFound(func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusNotFound, "not found")
		})
	})
	r.Get("/*", s.handlePage)
	s.Handler = r

	go s.purgeLoop()
	return s
}

// Close ends the open event streams and the clean-up.
func (s *Server) Close() {
	close(s.done)
	s.hub.close()
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// handleHealth is what Docker's HEALTHCHECK asks: the server answers and the database works.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.store.DB.PingContext(ctx); err != nil {
		log.Printf("[health] database: %v", err)
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.auth.CheckAndRenew(w, r)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": false, "setupRequired": s.auth.IsSetupRequired()})
		return
	}
	s.writeSession(w, sess)
}

func (s *Server) writeSession(w http.ResponseWriter, sess *auth.Session) {
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"csrfToken":     sess.CSRFToken,
		"username":      s.auth.Username(),
		"version":       version.Short(),
		"build":         version.Build(),
	})
}

func (s *Server) handlePage(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if info, err := fs.Stat(s.webFS, name); name != "" && err == nil && !info.IsDir() {
		if strings.HasPrefix(name, "assets/") {
			// Their names change with their content.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		http.FileServerFS(s.webFS).ServeHTTP(w, r)
		return
	}
	data, err := fs.ReadFile(s.webFS, "index.html")
	if err != nil {
		http.Error(w, "the page was not built", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache") // an update must show up on the next visit
	_, _ = w.Write(data)
}
