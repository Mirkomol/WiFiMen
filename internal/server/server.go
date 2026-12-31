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
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Mirkomol/WiFiMen/internal/collector"
	"github.com/Mirkomol/WiFiMen/internal/diagnose"
	"github.com/Mirkomol/WiFiMen/internal/store"
)

//go:embed web
var web embed.FS

var macPattern = regexp.MustCompile(`^(?:[0-9a-f]{2}:){5}[0-9a-f]{2}$`)

// New returns the handler. It answers only requests addressed to this
// computer, which stops other web sites from reaching it through DNS rebinding.
func New(c *collector.Collector, s *store.Store, d diagnose.Runner) http.Handler {
	var running sync.Mutex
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
		if !macPattern.MatchString(mac) || !readJSON(w, r, &body) {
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

	mux.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) {
		plan, err := s.Plan()
		reply(w, settings{plan}, err)
	})
	mux.HandleFunc("PUT /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var body settings
		if !readJSON(w, r, &body) || body.Plan < 0 || body.Plan > 10000 {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := s.SetPlan(body.Plan); err != nil {
			reply(w, nil, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/diagnose", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Speed bool `json:"speed"`
		}
		if !readJSON(w, r, &body) {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if !running.TryLock() {
			http.Error(w, "a check is already running", http.StatusConflict)
			return
		}
		defer running.Unlock()
		snap, err := c.Snapshot()
		if err != nil {
			reply(w, nil, err)
			return
		}
		plan, err := s.Plan()
		if err != nil {
			reply(w, nil, err)
			return
		}
		reply(w, d.Run(r.Context(), snap, plan, body.Speed), nil)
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

type settings struct {
	Plan float64 `json:"plan"`
}

// readJSON decodes a small request. Requiring the JSON content type forces a
// preflight for cross-origin callers, which this server never approves.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return r.Header.Get("Content-Type") == "application/json" &&
		json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(v) == nil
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
