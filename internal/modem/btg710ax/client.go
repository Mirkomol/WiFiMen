// Package btg710ax reads the Vortex BT-G710AX (Realtek) web panel.
package btg710ax

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Mirkomol/WiFiMen/internal/source"
)

// ErrLogin means the modem did not open a session.
var ErrLogin = errors.New("modem rejected the login")

var errNoSession = errors.New("no modem session")

// Client talks to one modem. The modem ties a session to the caller's IP
// address and serves one request at a time, so calls are serialized.
type Client struct {
	base, user, password string
	http                 *http.Client
	mu                   sync.Mutex
}

var _ source.Modem = (*Client)(nil)

// New returns a client for host. Only private and loopback addresses are
// accepted, because the modem takes the password over plain HTTP.
func New(host, user, password string) (*Client, error) {
	name := host
	if h, _, err := net.SplitHostPort(host); err == nil {
		name = h
	}
	ip := net.ParseIP(name)
	if ip == nil || !(ip.IsPrivate() || ip.IsLoopback()) {
		return nil, fmt.Errorf("%q is not a local network address", host)
	}
	return &Client{
		base: "http://" + host, user: user, password: password,
		http: &http.Client{
			Timeout: 10 * time.Second,
			// A redirect is how the modem says "log in first".
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
		},
	}, nil
}

func (c *Client) do(ctx context.Context, method, path, body string) (int, string, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, strings.NewReader(body))
	if err != nil {
		return 0, "", err
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := c.http.Do(req)
	if err != nil {
		// Without a session the modem sends a bare HTML login notice with
		// no status line, which is not valid HTTP.
		if msg := err.Error(); strings.Contains(msg, "malformed HTTP response") && strings.Contains(msg, "<TITLE>Login</TITLE>") {
			return 0, "", errNoSession
		}
		return 0, "", err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return res.StatusCode, string(b), err
}

func (c *Client) page(ctx context.Context, path string) (string, error) {
	status, body, err := c.do(ctx, http.MethodGet, path, "")
	switch {
	case err != nil:
		return "", err
	case status == http.StatusFound || strings.Contains(body, "/admin/formLogin "):
		return "", errNoSession
	case status != http.StatusOK:
		return "", fmt.Errorf("modem answered %d for %s", status, path)
	}
	return body, nil
}

const statsPath = "/admin/pon-stats.asp"

func (c *Client) login(ctx context.Context) error {
	_, loginPage, err := c.do(ctx, http.MethodGet, "/admin/login.asp", "")
	if err != nil {
		return err
	}
	m := saveButton.FindStringSubmatch(loginPage)
	if m == nil {
		return errors.New("unexpected login page: is this a BT-G710AX?")
	}
	body := form(
		field{"username", c.user},
		field{"save", m[1]},
		field{"submit-url", "/admin/login.asp"},
		field{"challenge", ""},
		field{"encodePassword", base64.StdEncoding.EncodeToString([]byte(c.password))},
	)
	// The answer to the login itself is not trusted; the page check below is.
	if _, _, err := c.do(ctx, http.MethodPost, "/boaform/admin/formLogin", body); err != nil && !errors.Is(err, errNoSession) {
		return err
	}
	if _, err := c.page(ctx, statsPath); errors.Is(err, errNoSession) {
		return ErrLogin
	} else {
		return err
	}
}

// Verify ends any existing session and logs in again, proving that the
// password itself is correct.
func (c *Client) Verify(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	logout := form(field{"save", "logout"}, field{"submit-url", "/admin/logout.asp"})
	if _, _, err := c.do(ctx, http.MethodPost, "/boaform/admin/formLogout", logout); err != nil && !errors.Is(err, errNoSession) {
		return err
	}
	if _, err := c.page(ctx, statsPath); err == nil {
		return errors.New("could not end the current session; log out in the browser and retry")
	} else if !errors.Is(err, errNoSession) {
		return err
	}
	return c.login(ctx)
}

// session runs fn, logging in once if the session has ended.
func (c *Client) session(ctx context.Context, fn func() error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	err := fn()
	if !errors.Is(err, errNoSession) {
		return err
	}
	if err := c.login(ctx); err != nil {
		return err
	}
	return fn()
}

// Traffic returns the whole-home byte counters.
func (c *Client) Traffic(ctx context.Context) (t source.Traffic, err error) {
	err = c.session(ctx, func() error {
		body, err := c.page(ctx, statsPath)
		if err != nil {
			return err
		}
		t, err = parseTraffic(body)
		return err
	})
	return t, err
}

// Clients returns the connected Wi-Fi devices on both bands.
func (c *Client) Clients(ctx context.Context) (out []source.Client, err error) {
	bands := []struct {
		index string
		band  source.Band
	}{{"0", source.Band5}, {"1", source.Band24}}
	err = c.session(ctx, func() error {
		out = nil
		for _, b := range bands {
			// The modem remembers the selected radio, so select it first.
			_, _, err := c.do(ctx, http.MethodGet,
				"/boaform/admin/formWlanRedirect?redirect-url=/admin/wlstatbl.asp&wlan_idx="+b.index, "")
			if err != nil {
				return err
			}
			body, err := c.page(ctx, "/admin/wlstatbl.asp")
			if err != nil {
				return err
			}
			if m := wlanIndex.FindStringSubmatch(body); m == nil || m[1] != b.index {
				return errors.New("modem returned the wrong radio; is its panel open in a browser?")
			}
			out = append(out, parseClients(body, b.band)...)
		}
		return nil
	})
	return out, err
}
