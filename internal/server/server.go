// Package server serves the web panel and its API.
package server

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Mirkomol/WiFiMen/internal/collector"
	"github.com/Mirkomol/WiFiMen/internal/diagnose"
	"github.com/Mirkomol/WiFiMen/internal/notify"
	"github.com/Mirkomol/WiFiMen/internal/probe"
	"github.com/Mirkomol/WiFiMen/internal/source"
	"github.com/Mirkomol/WiFiMen/internal/store"
)

//go:embed web
var web embed.FS

var macPattern = regexp.MustCompile(`^(?:[0-9a-f]{2}:){5}[0-9a-f]{2}$`)
var groupPattern = regexp.MustCompile(`^(2\.4GHz|5GHz|[0-9a-f]{2}:[0-9a-f]{2}:[0-9a-f]{2})$`)

// New returns the handler. It answers only requests addressed to this
// computer, which stops other web sites from reaching it through DNS rebinding.
func New(c *collector.Collector, s *store.Store, d diagnose.Runner, tg *notify.Telegram, link *probe.Monitor) http.Handler {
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
	mux.HandleFunc("GET /api/link", func(w http.ResponseWriter, r *http.Request) {
		reply(w, link.Samples(), nil)
	})
	var scanning sync.Mutex
	mux.HandleFunc("GET /api/channels", func(w http.ResponseWriter, r *http.Request) {
		scanner, ok := d.Probe.(probe.Scanner)
		if !ok || !scanning.TryLock() {
			fail(w, http.StatusConflict, "busy")
			return
		}
		defer scanning.Unlock()
		found, err := scanner.Scan(r.Context())
		reply(w, found, err)
	})
	mux.HandleFunc("GET /api/report", func(w http.ResponseWriter, r *http.Request) {
		week, err := s.Report(time.Now())
		reply(w, week, err)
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
			Name  string `json:"name"`
			Kind  string `json:"kind"`
			Owner string `json:"owner"`
		}
		mac := r.PathValue("mac")
		if !macPattern.MatchString(mac) || !readJSON(w, r, &body) {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		name := strings.TrimSpace(body.Name)
		owner := strings.TrimSpace(body.Owner)
		if utf8.RuneCountInString(name) > 40 || utf8.RuneCountInString(owner) > 30 ||
			!slices.Contains([]string{"", "phone", "computer", "tv", "other"}, body.Kind) {
			http.Error(w, "bad device", http.StatusBadRequest)
			return
		}
		found, err := s.Describe(mac, name, body.Kind, owner)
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

	mux.HandleFunc("PUT /api/devices/{mac}/blocked", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Blocked *bool `json:"blocked"`
		}
		mac := r.PathValue("mac")
		if !macPattern.MatchString(mac) || !readJSON(w, r, &body) || body.Blocked == nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		// A change half done is worse than a slow one, so a closed page does
		// not cancel it.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Minute)
		defer cancel()
		err := c.SetBlocked(ctx, mac, *body.Blocked)
		switch {
		case err == nil:
			w.WriteHeader(http.StatusNoContent)
		case errors.Is(err, collector.ErrThisHost):
			fail(w, http.StatusConflict, "this_host")
		case errors.Is(err, source.ErrAllowList):
			fail(w, http.StatusConflict, "allow_list")
		default:
			log.Print("block: ", err)
			fail(w, http.StatusBadGateway, "block_failed")
		}
	})
	mux.HandleFunc("DELETE /api/events/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := s.Dismiss(id); err != nil {
			reply(w, nil, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("PUT /api/groups/{key}", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		key := r.PathValue("key")
		if !groupPattern.MatchString(key) || !readJSON(w, r, &body) || len([]rune(body.Name)) > 40 {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := s.NameGroup(key, strings.TrimSpace(body.Name)); err != nil {
			reply(w, nil, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("PUT /api/language", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Language string `json:"language"`
		}
		if !readJSON(w, r, &body) || s.SetLanguage(body.Language) != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/telegram", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]bool{"connected": tg.Connected()}, nil)
	})
	telegramFail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, notify.ErrToken):
			fail(w, http.StatusBadRequest, "token")
		case errors.Is(err, notify.ErrNoCode):
			fail(w, http.StatusConflict, "no_code")
		default:
			log.Print(err)
			fail(w, http.StatusBadGateway, "telegram_failed")
		}
	}
	mux.HandleFunc("POST /api/telegram", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Token string `json:"token"`
		}
		if !readJSON(w, r, &body) {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		code, bot, err := tg.Start(r.Context(), strings.TrimSpace(body.Token))
		if err != nil {
			telegramFail(w, err)
			return
		}
		reply(w, map[string]string{"code": code, "bot": bot}, nil)
	})
	mux.HandleFunc("POST /api/telegram/confirm", func(w http.ResponseWriter, r *http.Request) {
		var body struct{}
		if !readJSON(w, r, &body) {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if err := tg.Confirm(r.Context()); err != nil {
			telegramFail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("DELETE /api/telegram", func(w http.ResponseWriter, r *http.Request) {
		if err := tg.Forget(); err != nil {
			reply(w, nil, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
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

// fail answers with a code the interface turns into words.
func fail(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": code})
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
