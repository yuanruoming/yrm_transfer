package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"yrm_transfer/internal/api"
	"yrm_transfer/internal/auth"
	"yrm_transfer/internal/db"
	"yrm_transfer/internal/files"
	"yrm_transfer/internal/version"
	"yrm_transfer/web"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// days reads a number of days; anything below one day is a mistake that would delete everything.
func days(key string, fallback int) time.Duration {
	n := fallback
	if raw := os.Getenv(key); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 3650 {
			log.Printf("ignoring %s=%q: use a number of days from 1 to 3650", key, raw)
		} else {
			n = v
		}
	}
	return time.Duration(n) * 24 * time.Hour
}

// healthcheck is run by Docker inside the container (`yrm_transfer healthcheck`).
func healthcheck(addr string) int {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "unhealthy:", err)
		return 1
	}
	client := &http.Client{Timeout: 4 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/api/health")
	if err != nil {
		fmt.Fprintln(os.Stderr, "unhealthy:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "unhealthy:", resp.Status)
		return 1
	}
	return 0
}

func main() {
	addr := envOr("LISTEN_ADDR", ":10444")
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck(addr))
	}
	dataDir := envOr("DATA_DIR", "./data")

	store, err := db.Open(dataDir)
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer store.Close()
	dist, err := web.DistFS()
	if err != nil {
		log.Fatalf("load the embedded page: %v", err)
	}

	fileStore, err := files.Open(filepath.Join(dataDir, "files"))
	if err != nil {
		log.Fatalf("files: %v", err)
	}

	app := api.New(store, auth.NewManager(store), fileStore, dist, days("TEXT_DAYS", 30), days("FILE_DAYS", 7))
	srv := &http.Server{Addr: addr, Handler: app, ReadHeaderTimeout: 10 * time.Second}
	srv.RegisterOnShutdown(app.Close)

	go func() {
		log.Printf("yrm_transfer %s listening on %s (data=%s)", version.Short(), addr, dataDir)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
