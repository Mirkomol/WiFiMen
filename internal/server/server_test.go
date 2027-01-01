package server

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Mirkomol/WiFiMen/internal/collector"
	"github.com/Mirkomol/WiFiMen/internal/diagnose"
	"github.com/Mirkomol/WiFiMen/internal/modem/demo"
	"github.com/Mirkomol/WiFiMen/internal/notify"
	"github.com/Mirkomol/WiFiMen/internal/probe"
	"github.com/Mirkomol/WiFiMen/internal/store"
)

func TestGuards(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.Seen("02:00:00:00:00:01", time.Now())
	h := New(&collector.Collector{Store: st}, st,
		diagnose.Runner{Probe: probe.Demo{}, Modem: demo.New(), Gateway: "192.168.1.1"}, &notify.Telegram{Demo: true}, &probe.Monitor{})

	for _, c := range []struct {
		method, host, path, kind, body string
		want                           int
	}{
		{"GET", "localhost:8090", "/api/state", "", "", 200},
		{"PUT", "localhost", "/api/settings", "application/json", `{"plan":100}`, 204},
		{"PUT", "localhost", "/api/devices/02:00:00:00:00:01/blocked", "text/plain", `{"blocked":true}`, 400},
		{"PUT", "localhost", "/api/devices/02:00:00:00:00:01/blocked", "application/json", `{}`, 400},
		{"PUT", "localhost", "/api/groups/2.4GHz", "application/json", `{"name":"Home"}`, 204},
		{"PUT", "localhost", "/api/groups/other", "application/json", `{"name":"x"}`, 400},
		{"PUT", "localhost", "/api/language", "application/json", `{"language":"ru"}`, 204},
		{"POST", "localhost", "/api/telegram", "application/json", `{"token":"x"}`, 400},
		{"PUT", "localhost", "/api/settings", "application/json", `{"plan":-1}`, 400},
		{"POST", "localhost", "/api/diagnose", "text/plain", `{}`, 400},
		{"POST", "localhost", "/api/diagnose", "application/json", `{"speed":true}`, 200},
		{"GET", "evil.example", "/api/state", "", "", 403},
		{"PUT", "127.0.0.1:8090", "/api/devices/02:00:00:00:00:01", "text/plain", `{"name":"x"}`, 400},
		{"PUT", "127.0.0.1:8090", "/api/devices/02:00:00:00:00:01", "application/json", `{"name":"x"}`, 204},
		{"PUT", "127.0.0.1:8090", "/api/devices/02:00:00:00:00:02", "application/json", `{"name":"x"}`, 404},
		{"PUT", "127.0.0.1:8090", "/api/devices/02:00:00:00:00:01", "application/json", `{"name":"` + strings.Repeat("a", 41) + `"}`, 400},
	} {
		r := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		r.Host = c.host
		if c.kind != "" {
			r.Header.Set("Content-Type", c.kind)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s %s host=%s: %d, want %d", c.method, c.path, c.host, w.Code, c.want)
		}
	}
}
