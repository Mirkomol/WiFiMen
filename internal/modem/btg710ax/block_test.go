package btg710ax

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Mirkomol/WiFiMen/internal/source"
)

type radioState struct {
	mode string
	macs []string
}

// aclModem imitates the access control pages of both radios.
func aclModem(t *testing.T, state map[string]*radioState) *Client {
	t.Helper()
	radio := "0"
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/boaform/admin/formWlanRedirect":
			radio = r.URL.Query().Get("wlan_idx")
		case "/boaform/admin/formWlAc":
			r.ParseForm()
			st := state[r.PostForm.Get("wlan_idx")]
			switch {
			case r.PostForm.Has("setFilterMode"):
				st.mode = r.PostForm.Get("wlanAcEnabled")
			case r.PostForm.Has("addFilterMac"):
				st.macs = append(st.macs, r.PostForm.Get("mac"))
			case r.PostForm.Has("deleteSelFilterMac"):
				for i := range st.macs {
					if r.PostForm.Get(fmt.Sprintf("select%d", i)) == "ON" {
						st.macs = slices.Delete(st.macs, i, i+1)
						break
					}
				}
			}
		case "/admin/wlactrl.asp":
			st := state[radio]
			fmt.Fprint(w, `<input type="submit" value="Apply" name="setFilterMode">
				<input type="submit" value="Add" name="addFilterMac">
				<input type="submit" value="Del" name="deleteSelFilterMac">`)
			for i, m := range st.macs {
				fmt.Fprintf(w, `<tr><td align=center><font size="2">%s</td><td><input type="checkbox" name="select%d" value="ON"></td></tr>`, m, i)
			}
			fmt.Fprintf(w, `<input type="hidden" name="wlan_idx" value=%s>
				<script>document.formWlAcAdd.wlanAcEnabled.selectedIndex=%s</script>`, radio, st.mode)
		default:
			io.WriteString(w, "")
		}
	}))
	t.Cleanup(s.Close)
	c, err := New(strings.TrimPrefix(s.URL, "http://"), "admin", "secret")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestBlockAndUnblock(t *testing.T) {
	state := map[string]*radioState{"0": {mode: "0"}, "1": {mode: "0"}}
	c, ctx := aclModem(t, state), context.Background()
	const a, b = "02:00:00:00:00:0a", "02:00:00:00:00:0b"
	for _, mac := range []string{a, b} {
		if err := c.SetBlocked(ctx, mac, true); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := c.Blocked(ctx); err != nil || !slices.Equal(got, []string{a, b}) {
		t.Fatalf("Blocked = %v, %v", got, err)
	}
	if err := c.SetBlocked(ctx, a, false); err != nil {
		t.Fatal(err)
	}
	if state["0"].mode != aclDeny || len(state["1"].macs) != 1 {
		t.Errorf("after one unblock: %+v %+v", state["0"], state["1"])
	}
	if err := c.SetBlocked(ctx, b, false); err != nil {
		t.Fatal(err)
	}
	for _, st := range state {
		if st.mode != aclOff || len(st.macs) != 0 {
			t.Errorf("not restored: %+v", st)
		}
	}
}

func TestNeverTouchesAllowList(t *testing.T) {
	state := map[string]*radioState{"0": {mode: "0"}, "1": {mode: "1", macs: []string{"020000000001"}}}
	err := aclModem(t, state).SetBlocked(context.Background(), "02:00:00:00:00:0a", true)
	if !errors.Is(err, source.ErrAllowList) {
		t.Errorf("err = %v", err)
	}
	if state["0"].mode != "0" || state["1"].mode != "1" || len(state["0"].macs) != 0 {
		t.Error("modem was changed")
	}
}

func TestParseARP(t *testing.T) {
	got := parseARP("<tr><th>IP</th><th>MAC</th></tr>\n<tr><td>192.168.1.15\t</td><td>02-00-00-00-00-AB\t</td><tr><td>192.168.1.2\t</td><td>00-00-5e-00-53-01\t</td>")
	if len(got) != 2 || got["192.168.1.15"] != "02:00:00:00:00:ab" {
		t.Errorf("got %v", got)
	}
}
