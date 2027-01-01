// Package notify sends alerts to the owner's Telegram.
package notify

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zalando/go-keyring"
)

const service = "WiFiMen telegram"

var tokenPattern = regexp.MustCompile(`^\d{5,}:[A-Za-z0-9_-]{30,}$`)

// Errors the interface explains to the user.
var (
	ErrToken  = errors.New("that does not look like a bot token")
	ErrNoCode = errors.New("the code has not reached the bot yet")
)

// Telegram keeps the bot token and chat in the system keychain. The zero value
// with API set is ready to use.
type Telegram struct {
	API  string // https://api.telegram.org
	Demo bool   // never touches the keychain or the network

	mu      sync.Mutex
	pending struct{ token, code string }
}

func (t *Telegram) load() (token string, chat int64) {
	if t.Demo {
		return "", 0
	}
	v, err := keyring.Get(service, "bot")
	if err != nil {
		return "", 0
	}
	token, id, _ := strings.Cut(v, "\n")
	chat, _ = strconv.ParseInt(id, 10, 64)
	return token, chat
}

// Connected reports whether alerts can be sent.
func (t *Telegram) Connected() bool {
	_, chat := t.load()
	return chat != 0
}

// Start checks the token and returns the code the owner must send to the bot,
// which proves the chat is theirs.
func (t *Telegram) Start(ctx context.Context, token string) (code, bot string, err error) {
	if !tokenPattern.MatchString(token) {
		return "", "", ErrToken
	}
	var me struct {
		Username string `json:"username"`
	}
	if err := t.call(ctx, token, "getMe", nil, &me); err != nil {
		return "", "", err
	}
	b := make([]byte, 4)
	rand.Read(b)
	code = fmt.Sprintf("%06d", (uint32(b[0])<<24|uint32(b[1])<<16|uint32(b[2])<<8|uint32(b[3]))%1_000_000)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pending.token, t.pending.code = token, code
	return code, me.Username, nil
}

// Confirm finds the private chat that sent the code and saves it.
func (t *Telegram) Confirm(ctx context.Context) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.pending.token == "" {
		return ErrNoCode
	}
	var updates []struct {
		Message struct {
			Text string `json:"text"`
			Chat struct {
				ID   int64  `json:"id"`
				Type string `json:"type"`
			} `json:"chat"`
		} `json:"message"`
	}
	if err := t.call(ctx, t.pending.token, "getUpdates", url.Values{"offset": {"-20"}}, &updates); err != nil {
		return err
	}
	for _, u := range updates {
		m := u.Message
		if m.Chat.Type == "private" && strings.Contains(m.Text, t.pending.code) {
			if !t.Demo {
				if err := keyring.Set(service, "bot", t.pending.token+"\n"+strconv.FormatInt(m.Chat.ID, 10)); err != nil {
					return err
				}
			}
			token := t.pending.token
			t.pending.token, t.pending.code = "", ""
			return t.send(ctx, token, m.Chat.ID, "WiFiMen ✅")
		}
	}
	return ErrNoCode
}

// Forget removes the saved bot.
func (t *Telegram) Forget() error {
	if t.Demo {
		return nil
	}
	err := keyring.Delete(service, "bot")
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

// Send delivers text if a chat is connected; otherwise it does nothing.
func (t *Telegram) Send(ctx context.Context, text string) error {
	token, chat := t.load()
	if chat == 0 {
		return nil
	}
	return t.send(ctx, token, chat, text)
}

func (t *Telegram) send(ctx context.Context, token string, chat int64, text string) error {
	return t.call(ctx, token, "sendMessage", url.Values{"chat_id": {strconv.FormatInt(chat, 10)}, "text": {text}}, nil)
}

func (t *Telegram) call(ctx context.Context, token, method string, form url.Values, result any) error {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.API+"/bot"+token+"/"+method, strings.NewReader(form.Encode()))
	if err != nil {
		return errors.New("telegram: bad request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		// The error text holds the URL, and so the token. Keep only the cause.
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err
		}
		return fmt.Errorf("telegram: %w", err)
	}
	defer res.Body.Close()
	var body struct {
		OK          bool            `json:"ok"`
		Description string          `json:"description"`
		Result      json.RawMessage `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&body); err != nil || !body.OK {
		return fmt.Errorf("telegram: %s (%d)", body.Description, res.StatusCode)
	}
	if result != nil {
		return json.Unmarshal(body.Result, result)
	}
	return nil
}
