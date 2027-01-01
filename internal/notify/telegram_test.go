package notify

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const token = "123456:abcdefghijklmnopqrstuvwxyz0123456789"

func TestPairingNeedsTheCode(t *testing.T) {
	var sent, chat string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		switch {
		case strings.HasSuffix(r.URL.Path, "getMe"):
			fmt.Fprint(w, `{"ok":true,"result":{"username":"home_bot"}}`)
		case strings.HasSuffix(r.URL.Path, "getUpdates"):
			fmt.Fprintf(w, `{"ok":true,"result":[{"message":{"text":"hi","chat":{"id":1,"type":"private"}}},
				{"message":{"text":"%s","chat":{"id":2,"type":"private"}}}]}`, sent)
		default:
			chat = r.PostForm.Get("chat_id")
			fmt.Fprint(w, `{"ok":true}`)
		}
	}))
	defer s.Close()
	tg, ctx := &Telegram{API: s.URL, Demo: true}, context.Background()
	if _, _, err := tg.Start(ctx, "nonsense"); !errors.Is(err, ErrToken) {
		t.Fatal(err)
	}
	code, bot, err := tg.Start(ctx, token)
	if err != nil || bot != "home_bot" || len(code) != 6 {
		t.Fatal(code, bot, err)
	}
	if err := tg.Confirm(ctx); !errors.Is(err, ErrNoCode) {
		t.Fatal("paired without the code:", err)
	}
	sent = "/start " + code
	if err := tg.Confirm(ctx); err != nil || chat != "2" {
		t.Fatal(chat, err)
	}
}

func TestErrorsHideTheToken(t *testing.T) {
	tg := &Telegram{API: "http://127.0.0.1:1", Demo: true}
	_, _, err := tg.Start(context.Background(), token)
	if err == nil || strings.Contains(err.Error(), "abcdefgh") {
		t.Errorf("err = %v", err)
	}
}
