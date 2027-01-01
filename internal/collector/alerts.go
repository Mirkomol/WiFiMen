package collector

import (
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"net"
	"slices"
	"time"

	"github.com/Mirkomol/WiFiMen/internal/source"
	"github.com/Mirkomol/WiFiMen/internal/store"
)

// Kinds of events.
const (
	NewDevice    = "new_device"
	InternetDown = "internet_down"
	InternetUp   = "internet_up"
)

// ErrThisHost protects the computer WiFiMen runs on from being blocked.
var ErrThisHost = errors.New("this computer cannot be blocked")

// ErrCannotBlock is returned for modems that cannot block.
var ErrCannotBlock = errors.New("this modem cannot block devices")

// Notifier delivers a message outside the app.
type Notifier interface {
	Send(ctx context.Context, text string) error
}

var messages = map[string]map[string]string{
	"uz": {NewDevice: "Uy Wi-Fi’iga yangi qurilma ulandi: %s", InternetUp: "Internet qaytdi. %d daqiqa uzilgan edi."},
	"ru": {NewDevice: "К домашнему Wi-Fi подключилось новое устройство: %s", InternetUp: "Интернет вернулся. Не было %d мин."},
	"en": {NewDevice: "A new device joined your home Wi-Fi: %s", InternetUp: "The internet is back. It was down for %d min."},
}

func (c *Collector) event(ctx context.Context, at time.Time, kind, mac string, minutes int) {
	if err := c.Store.AddEvent(store.Event{At: at.Unix(), Kind: kind, MAC: mac, Minutes: minutes}); err != nil {
		log.Print("store: ", err)
	}
	if c.Notify == nil || kind == InternetDown { // nothing can be sent while offline
		return
	}
	lang, err := c.Store.Language()
	if err != nil || messages[lang] == nil {
		lang = "uz"
	}
	var text string
	if kind == NewDevice {
		text = fmt.Sprintf(messages[lang][kind], mac)
	} else {
		text = fmt.Sprintf(messages[lang][kind], minutes)
	}
	go func() {
		if err := c.Notify.Send(ctx, text); err != nil {
			log.Print(err)
		}
	}()
}

const (
	internetEvery  = 20 * time.Second
	failuresToDown = 3
)

// Reachable reports whether the internet answers. Either of two large public
// resolvers accepting a connection is enough.
func Reachable(ctx context.Context) bool {
	d := net.Dialer{Timeout: 4 * time.Second}
	for _, addr := range []string{"1.1.1.1:443", "8.8.8.8:443"} {
		if conn, err := d.DialContext(ctx, "tcp", addr); err == nil {
			conn.Close()
			return true
		}
	}
	return false
}

// outage turns a series of checks into one "down" and one "up" event.
type outage struct {
	failures int
	since    time.Time
}

func (c *Collector) checkInternet(ctx context.Context, o *outage, ok bool, now time.Time) {
	if !ok {
		if o.failures == 0 {
			o.since = now
		}
		if o.failures++; o.failures == failuresToDown {
			c.event(ctx, o.since, InternetDown, "", 0)
		}
		return
	}
	if o.failures >= failuresToDown {
		c.event(ctx, now, InternetUp, "", max(1, int(now.Sub(o.since).Round(time.Minute).Minutes())))
	}
	o.failures = 0
}

// WatchInternet records outages until ctx ends.
func (c *Collector) WatchInternet(ctx context.Context, reachable func(context.Context) bool) {
	var o outage
	for {
		ok := reachable(ctx)
		if ctx.Err() != nil {
			return
		}
		c.checkInternet(ctx, &o, ok, time.Now().Round(0))
		select {
		case <-ctx.Done():
			return
		case <-time.After(internetEvery):
		}
	}
}

func (c *Collector) readBlocked(ctx context.Context) error {
	b, ok := c.Modem.(source.Blocker)
	if !ok {
		return nil
	}
	if _, err := c.readHost(ctx, b); err != nil {
		return err
	}
	macs, err := b.Blocked(ctx)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.blocked = macs
	c.mu.Unlock()
	return nil
}

// readHost learns this computer's MAC from the modem's own table.
func (c *Collector) readHost(ctx context.Context, b source.Blocker) (found []string, err error) {
	table, err := b.Addresses(ctx)
	if err != nil {
		return nil, err
	}
	for _, ip := range c.HostIPs {
		if mac, ok := table[ip]; ok {
			found = append(found, mac)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seenAs = found
	// The table can keep an old address too; the lowest one keeps it steady.
	c.ips = map[string]string{}
	for _, ip := range slices.Sorted(maps.Keys(table)) {
		if _, ok := c.ips[table[ip]]; !ok {
			c.ips[table[ip]] = ip
		}
	}
	c.relayed = slices.ContainsFunc(found, func(mac string) bool { return !c.HostMACs[mac] })
	return found, nil
}

// isHost reports whether mac is this computer. Call with the lock held.
func (c *Collector) isHost(mac string) bool {
	return c.HostMACs[mac] || slices.Contains(c.seenAs, mac)
}

// SetBlocked blocks or unblocks a device and refreshes the picture.
func (c *Collector) SetBlocked(ctx context.Context, mac string, blocked bool) error {
	b, ok := c.Modem.(source.Blocker)
	if !ok {
		return ErrCannotBlock
	}
	if blocked {
		// Not knowing which device this computer is, block nothing.
		found, err := c.readHost(ctx, b)
		if err != nil {
			return err
		}
		if len(found) == 0 {
			return errors.New("the modem does not list this computer")
		}
		if c.HostMACs[mac] || slices.Contains(found, mac) {
			return ErrThisHost
		}
	}
	err := b.SetBlocked(ctx, mac, blocked)
	// Read back even after a failure: part of the change may have happened.
	if readErr := c.readBlocked(ctx); err == nil {
		err = readErr
	}
	if err == nil {
		c.mu.Lock()
		if slices.Contains(c.blocked, mac) != blocked {
			err = errors.New("the modem did not apply the change")
		}
		c.mu.Unlock()
	}
	c.publish()
	return err
}
