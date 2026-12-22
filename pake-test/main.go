// Test page for the Pake shell. Listens on this computer only and keeps nothing on disk.
package main

import (
	_ "embed"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

//go:embed index.html
var page []byte

const addr = "127.0.0.1:8099"

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(page)
	})
	mux.HandleFunc("GET /download", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="transfer-test.txt"; filename*=UTF-8''transfer-%E6%B5%8B%E8%AF%95.txt`)
		io.WriteString(w, strings.Repeat("YRM Transfer download test\n", 1000))
	})
	// Counts the bytes and throws them away, like one chunk of a real upload.
	mux.HandleFunc("POST /upload", func(w http.ResponseWriter, r *http.Request) {
		n, err := io.Copy(io.Discard, http.MaxBytesReader(w, r.Body, 64<<20))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, n)
	})
	// The same kind of cookie as "Remember me": HttpOnly, 90 days.
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{
			Name: "pake_test", Value: fmt.Sprint(time.Now().Unix()), Path: "/",
			MaxAge: 90 * 24 * 3600, HttpOnly: true, SameSite: http.SameSiteLaxMode,
		})
	})
	mux.HandleFunc("GET /session", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("pake_test"); err == nil {
			fmt.Fprint(w, c.Value)
		}
	})
	log.Printf("Open http://localhost:8099 (Ctrl+C to stop)")
	log.Fatal(http.ListenAndServe(addr, mux))
}
