package btg710ax

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// Reference values computed with the modem's JavaScript algorithm.
func TestChecksum(t *testing.T) {
	for in, want := range map[string]int{
		"a":               40703,
		"username=admin&": 6167,
		"username=admin&save=%D0%90&submit-url=%2Fadmin%2Flogin.asp&challenge=&encodePassword=c2VjcmV0&": 60380,
		strings.Repeat("~", 1000): 61804,
	} {
		if got := checksum(in); got != want {
			t.Errorf("checksum(%.20q) = %d, want %d", in, got, want)
		}
	}
}

func fakeModem(t *testing.T, password string) *Client {
	t.Helper()
	read := func(name string) string {
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	stats, table := read("pon-stats.html"), read("wlstatbl.html")
	loggedIn, radio := false, "0"
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/admin/login.asp":
			io.WriteString(w, `<input id="loginBtn" name="save" type="submit" value="Login">`)
		case "/boaform/admin/formLogin":
			r.ParseForm()
			loggedIn = r.PostForm.Get("username") == "admin" && r.PostForm.Get("encodePassword") == "c2VjcmV0"
		case "/boaform/admin/formLogout":
			loggedIn = false
		default:
			if !loggedIn {
				// Like the real modem: bare HTML without a status line.
				conn, _, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				io.WriteString(conn, "<HTML><HEAD><TITLE>Login</TITLE></HEAD>\n<BODY></BODY></HTML>")
				conn.Close()
				return
			}
			switch r.URL.Path {
			case "/admin/pon-stats.asp":
				io.WriteString(w, stats)
			case "/boaform/admin/formWlanRedirect":
				radio = r.URL.Query().Get("wlan_idx")
			case "/admin/wlstatbl.asp":
				io.WriteString(w, strings.Replace(table, "IDX", radio, 1))
			}
		}
	}))
	t.Cleanup(s.Close)
	c, err := New(strings.TrimPrefix(s.URL, "http://"), "admin", password)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestReadsAfterLogin(t *testing.T) {
	c, ctx := fakeModem(t, "secret"), context.Background()
	tr, err := c.Traffic(ctx)
	if err != nil || tr.UpBytes != 5701170108 || tr.DownBytes != 70614068057 {
		t.Fatalf("Traffic = %+v, %v", tr, err)
	}
	cl, err := c.Clients(ctx)
	if err != nil || len(cl) != 4 {
		t.Fatalf("Clients = %+v, %v", cl, err)
	}
	if cl[1].LinkMbps != 206.5 || !cl[1].PowerSaving || cl[0].Band == cl[2].Band {
		t.Errorf("unexpected clients: %+v", cl)
	}
	if err := c.Verify(ctx); err != nil {
		t.Errorf("Verify: %v", err)
	}
}

func TestWrongPassword(t *testing.T) {
	if _, err := fakeModem(t, "nope").Traffic(context.Background()); !errors.Is(err, ErrLogin) {
		t.Errorf("err = %v, want ErrLogin", err)
	}
}

func TestRefusesPublicAddress(t *testing.T) {
	for _, host := range []string{"8.8.8.8", "example.com"} {
		if _, err := New(host, "a", "b"); err == nil {
			t.Errorf("New(%q) accepted", host)
		}
	}
}
