package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"yrm_transfer/internal/version"
)

// message is one Server-Sent Event. An empty name asks the streams to check their session.
type message struct {
	name string
	data []byte
}

// hub passes changes on to every open page.
type hub struct {
	mu      sync.Mutex
	streams map[chan message]struct{}
	closed  bool
}

func newHub() *hub {
	return &hub{streams: map[chan message]struct{}{}}
}

func (h *hub) join() chan message {
	h.mu.Lock()
	defer h.mu.Unlock()
	ch := make(chan message, 64)
	if h.closed {
		close(ch)
		return ch
	}
	h.streams[ch] = struct{}{}
	return ch
}

func (h *hub) leave(ch chan message) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.streams, ch)
}

func (h *hub) send(name string, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.streams {
		select {
		case ch <- message{name, data}:
		default:
			// Too slow to keep up: end the stream. The page reconnects and loads the list again.
			delete(h.streams, ch)
			close(ch)
		}
	}
}

// close ends every stream, otherwise they would hold up the shutdown.
func (h *hub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for ch := range h.streams {
		delete(h.streams, ch)
		close(ch)
	}
}

// handleEvents streams changes: "hello" (server version), "item" (new or changed), "remove".
func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	ch := s.hub.join()
	defer s.hub.leave(ch)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no") // nginx would hold events back
	w.WriteHeader(http.StatusOK)
	hello, _ := json.Marshal(map[string]string{"version": version.Short()})
	_, _ = fmt.Fprintf(w, "event: hello\ndata: %s\n\n", hello)
	flusher.Flush()

	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepAlive.C:
			if !s.auth.Alive(r) {
				return
			}
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
		case m, ok := <-ch:
			if !ok {
				return
			}
			if m.name == "" {
				if !s.auth.Alive(r) {
					return
				}
				continue
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", m.name, m.data); err != nil {
				return
			}
		}
		flusher.Flush()
	}
}
