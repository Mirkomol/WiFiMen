package btg710ax

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Mirkomol/WiFiMen/internal/source"
)

// Blocking uses each radio's WLAN access control in "deny listed" mode. The
// "allow listed" mode would shut out every device not on the list, so it is
// never selected, and a modem already using it is left alone.
const (
	aclOff  = "0"
	aclDeny = "2"
)

var _ source.Blocker = (*Client)(nil)

var (
	// The select's markup is a fixed template; this script line holds the truth.
	aclMode  = regexp.MustCompile(`wlanAcEnabled\.selectedIndex\s*=\s*(\d)`)
	aclEntry = regexp.MustCompile(`(?is)<td[^>]*>(?:\s*<font[^>]*>)?\s*((?:[0-9a-f]{2}[:-]?){5}[0-9a-f]{2})\s*(?:</font>)?\s*</td>.*?name="?(select\d+)"?`)
	buttons  = map[string]*regexp.Regexp{
		"setFilterMode":      regexp.MustCompile(`value="([^"]*)"\s+name="setFilterMode"`),
		"addFilterMac":       regexp.MustCompile(`value="([^"]*)"\s+name="addFilterMac"`),
		"deleteSelFilterMac": regexp.MustCompile(`value="([^"]*)"\s+name="deleteSelFilterMac"`),
	}
)

type acl struct {
	mode    string
	entries map[string]string // MAC with colons -> checkbox name
	labels  map[string]string // button name -> its text, which the form posts
}

func parseACL(page string) (acl, error) {
	m := aclMode.FindStringSubmatch(page)
	if m == nil {
		return acl{}, errors.New("unexpected access control page")
	}
	a := acl{mode: m[1], entries: map[string]string{}, labels: map[string]string{}}
	for name, re := range buttons {
		if b := re.FindStringSubmatch(page); b != nil {
			a.labels[name] = b[1]
		} else {
			return acl{}, errors.New("unexpected access control page")
		}
	}
	for _, e := range aclEntry.FindAllStringSubmatch(page, -1) {
		hex := strings.ToLower(strings.NewReplacer(":", "", "-", "").Replace(e[1]))
		var parts []string
		for i := 0; i < len(hex); i += 2 {
			parts = append(parts, hex[i:i+2])
		}
		a.entries[strings.Join(parts, ":")] = e[2]
	}
	return a, nil
}

var arpRow = regexp.MustCompile(`(?i)<td>\s*(\d+\.\d+\.\d+\.\d+)\s*</td>\s*<td>\s*((?:[0-9a-f]{2}-){5}[0-9a-f]{2})\s*</td>`)

func parseARP(page string) map[string]string {
	out := map[string]string{}
	for _, m := range arpRow.FindAllStringSubmatch(page, -1) {
		out[m[1]] = strings.ToLower(strings.ReplaceAll(m[2], "-", ":"))
	}
	return out
}

// Addresses reads the modem's ARP table.
func (c *Client) Addresses(ctx context.Context) (out map[string]string, err error) {
	err = c.session(ctx, func() error {
		body, err := c.page(ctx, "/arptable.asp")
		out = parseARP(body)
		return err
	})
	return out, err
}

var radios = []string{"0", "1"}

// readACL selects a radio and reads its list. Call with the lock held.
func (c *Client) readACL(ctx context.Context, radio string) (acl, error) {
	if _, _, err := c.do(ctx, http.MethodGet,
		"/boaform/admin/formWlanRedirect?redirect-url=/admin/wlactrl.asp&wlan_idx="+radio, ""); err != nil {
		return acl{}, err
	}
	body, err := c.page(ctx, "/admin/wlactrl.asp")
	if err != nil {
		return acl{}, err
	}
	if m := wlanIndex.FindStringSubmatch(body); m == nil || m[1] != radio {
		return acl{}, errors.New("modem returned the wrong radio; is its panel open in a browser?")
	}
	return parseACL(body)
}

// Blocked returns the addresses denied on either radio.
func (c *Client) Blocked(ctx context.Context) (out []string, err error) {
	err = c.session(ctx, func() error {
		out = nil
		for _, r := range radios {
			a, err := c.readACL(ctx, r)
			if err != nil {
				return err
			}
			if a.mode != aclDeny {
				continue
			}
			for mac := range a.entries {
				if !slices.Contains(out, mac) {
					out = append(out, mac)
				}
			}
		}
		slices.Sort(out)
		return nil
	})
	return out, err
}

// SetBlocked adds or removes mac on both radios and checks the result. The
// modem may restart Wi-Fi while doing it.
func (c *Client) SetBlocked(ctx context.Context, mac string, blocked bool) error {
	return c.session(ctx, func() error {
		// Look at both radios before changing either.
		for _, r := range radios {
			a, err := c.readACL(ctx, r)
			if err != nil {
				return err
			}
			if a.mode != aclOff && a.mode != aclDeny {
				return source.ErrAllowList
			}
		}
		for _, r := range radios {
			if err := c.setOnRadio(ctx, r, mac, blocked); err != nil {
				return fmt.Errorf("radio %s: %w", r, err)
			}
		}
		return nil
	})
}

func (c *Client) setOnRadio(ctx context.Context, radio, mac string, blocked bool) error {
	a, err := c.readACL(ctx, radio)
	if err != nil {
		return err
	}
	const path = "/boaform/admin/formWlAc"
	tail := []field{{"submit-url", "/admin/wlactrl.asp"}, {"wlan_idx", radio}}
	post := func(fields ...field) error {
		_, _, err := c.do(ctx, http.MethodPost, path, form(append(fields, tail...)...))
		// A restarting radio can cut the answer off; the re-read decides.
		if errors.Is(err, errNoSession) {
			return err
		}
		a, err = c.settle(ctx, radio)
		return err
	}
	setMode := func(mode string) error {
		return post(field{"wlanAcEnabled", mode}, field{"setFilterMode", a.labels["setFilterMode"]})
	}

	_, listed := a.entries[mac]
	switch {
	case blocked:
		if a.mode != aclDeny {
			// Entries left from before would start applying; refuse to guess.
			if len(a.entries) > 0 {
				return errors.New("the modem has old access list entries; clear them in its panel first")
			}
			if err := setMode(aclDeny); err != nil {
				return err
			}
		}
		if !listed {
			err := post(field{"wlanAcEnabled", aclDeny}, field{"mac", strings.ReplaceAll(mac, ":", "")},
				field{"addFilterMac", a.labels["addFilterMac"]})
			if err != nil {
				return err
			}
		}
		if _, ok := a.entries[mac]; !ok || a.mode != aclDeny {
			return errors.New("the modem did not accept the block")
		}
	case listed:
		err := post(field{a.entries[mac], "ON"}, field{"deleteSelFilterMac", a.labels["deleteSelFilterMac"]})
		if err != nil {
			return err
		}
		if _, ok := a.entries[mac]; ok {
			return errors.New("the modem still lists the device")
		}
		// With nothing left to deny, return the radio to how it was.
		if len(a.entries) == 0 && a.mode == aclDeny {
			return setMode(aclOff)
		}
	}
	return nil
}

// settle re-reads the list, waiting out a Wi-Fi restart.
func (c *Client) settle(ctx context.Context, radio string) (a acl, err error) {
	for range 10 {
		if a, err = c.readACL(ctx, radio); err == nil || errors.Is(err, errNoSession) {
			return a, err
		}
		select {
		case <-ctx.Done():
			return a, ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
	return a, err
}
