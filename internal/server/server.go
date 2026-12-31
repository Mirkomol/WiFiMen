// Package server serves the web panel and its API.
package server

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Mirkomol/WiFiMen/internal/collector"
	"github.com/Mirkomol/WiFiMen/internal/store"
)

//go:embed web
var web embed.FS

var macPattern = regexp.MustCompile(`^(?:[0-9a-f]{2}:){5}[0-9a-f]{2}$`)

// New returns the handler. It answers only requests addressed to this
// computer, which stops other web sites from reaching it through DNS rebinding.
func New(c *collector.Collector, s *store.Store) http.Handler {
	files, err := fs.Sub(web, "web")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /", http.FileServerFS(files))

	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		snap, err := c.Snapshot()
		reply(w, snap, err)
	})
	mux.HandleFunc("GET /api/days", func(w http.ResponseWriter, r *http.Request) {
		days, err := s.Days(time.Now(), 30)
		reply(w, days, err)
	})
	mux.HandleFunc("GET /api/stream", func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		updates, cancel := c.Subscribe()
		defer cancel()
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		for {
			snap, err := c.Snapshot()
			if err != nil {
				log.Print("snapshot: ", err)
				return
			}
			b, err := json.Marshal(snap)
			if err != nil {
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil {
				return
			}
			flusher.Flush()
			select {
			case <-r.Context().Done():
				return
			case <-updates:
			}
		}
	})
	mux.HandleFunc("PUT /api/devices/{mac}", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		mac := r.PathValue("mac")
		// Requiring JSON forces a preflight for cross-origin callers.
		if r.Header.Get("Content-Type") != "application/json" || !macPattern.MatchString(mac) ||
			json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body) != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		name := strings.TrimSpace(body.Name)
		if utf8.RuneCountInString(name) > 40 {
			http.Error(w, "name too long", http.StatusBadRequest)
			return
		}
		found, err := s.Rename(mac, name)
		switch {
		case err != nil:
			reply(w, nil, err)
		case !found:
			http.NotFound(w, r)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if host != "localhost" && host != "127.0.0.1" && host != "::1" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		mux.ServeHTTP(w, r)
	})
}

func reply(w http.ResponseWriter, v any, err error) {
	if err != nil {
		log.Print("api: ", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}
