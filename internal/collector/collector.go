// Package collector polls the modem and keeps the current picture of the network.
package collector

import (
	"context"
	"errors"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/Mirkomol/WiFiMen/internal/modem/btg710ax"
	"github.com/Mirkomol/WiFiMen/internal/monitor"
	"github.com/Mirkomol/WiFiMen/internal/source"
	"github.com/Mirkomol/WiFiMen/internal/store"
)

// Sample is the whole-home speed at one moment, in megabits per second.
type Sample struct {
	At   int64   `json:"at"`
	Down float64 `json:"down"`
	Up   float64 `json:"up"`
}

// Device is one device as shown to the user.
type Device struct {
	MAC      string      `json:"mac"`
	Name     string      `json:"name"`
	Online   bool        `json:"online"`
	Band     source.Band `json:"band,omitempty"`
	LinkMbps float64     `json:"link"`
	Share    float64     `json:"share"`
	Packets  float64     `json:"pps"`
	LastSeen int64       `json:"lastSeen"`
	Private  bool        `json:"private"` // randomized address
	ThisHost bool        `json:"thisHost"`
}

// Snapshot is everything the home page shows.
type Snapshot struct {
	Error   string    `json:"error"` // "", "login" or "unreachable"
	Demo    bool      `json:"demo"`
	Live    []Sample  `json:"live"`
	Today   store.Day `json:"today"`
	Devices []Device  `json:"devices"`
}

const (
	liveSamples  = 60
	clientsEvery = 3 // traffic ticks per device-list read
)

// Collector owns the polling loop.
type Collector struct {
	Modem    source.Modem
	Store    *store.Store
	Interval time.Duration
	HostMACs map[string]bool
	Demo     bool

	mu      sync.Mutex
	live    []Sample
	usages  []monitor.Usage
	gap     float64 // seconds covered by the current usages
	errCode string
	subs    map[chan struct{}]bool

	prev      *source.Traffic
	prevAt    time.Time
	clients   []source.Client
	clientsAt time.Time
}

// Run polls until ctx ends.
func (c *Collector) Run(ctx context.Context) {
	for tick := 0; ; tick++ {
		wait := c.Interval
		err := c.poll(ctx, tick%clientsEvery == 0)
		code := ""
		if err != nil && ctx.Err() == nil {
			log.Print("modem: ", err)
			code = "unreachable"
			if errors.Is(err, btg710ax.ErrLogin) {
				// Do not hammer the modem with a password it rejects.
				code, wait = "login", time.Minute
			}
			tick = -1 // read devices again as soon as it works
		}
		c.mu.Lock()
		c.errCode = code
		for ch := range c.subs {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func (c *Collector) poll(ctx context.Context, readClients bool) error {
	t, err := c.Modem.Traffic(ctx)
	if err != nil {
		return err
	}
	// Round(0) drops the monotonic clock, which stops while a Mac sleeps.
	now := time.Now().Round(0)
	if c.prev != nil {
		elapsed := now.Sub(c.prevAt)
		var down, up uint64
		if t.DownBytes >= c.prev.DownBytes && t.UpBytes >= c.prev.UpBytes {
			down, up = t.DownBytes-c.prev.DownBytes, t.UpBytes-c.prev.UpBytes
		}
		// After a long gap (sleep) the bytes count only within the same day,
		// and never as a speed.
		long := elapsed > 4*c.Interval
		if !long || now.YearDay() == c.prevAt.YearDay() && elapsed < 6*time.Hour {
			if err := c.Store.AddTraffic(now, down, up); err != nil {
				log.Print("store: ", err)
			}
		}
		if !long {
			s := Sample{now.Unix(),
				monitor.Rate(c.prev.DownBytes, t.DownBytes, elapsed),
				monitor.Rate(c.prev.UpBytes, t.UpBytes, elapsed)}
			c.mu.Lock()
			c.live = append(c.live, s)
			if len(c.live) > liveSamples {
				c.live = c.live[len(c.live)-liveSamples:]
			}
			c.mu.Unlock()
		}
	}
	c.prev, c.prevAt = &t, now

	if !readClients {
		return nil
	}
	clients, err := c.Modem.Clients(ctx)
	if err != nil {
		return err
	}
	for _, cl := range clients {
		if err := c.Store.Seen(cl.MAC, now); err != nil {
			log.Print("store: ", err)
		}
	}
	usages := monitor.Usages(c.clients, clients)
	gap := now.Sub(c.clientsAt).Seconds()
	c.clients, c.clientsAt = clients, now
	c.mu.Lock()
	c.usages, c.gap = usages, gap
	c.mu.Unlock()
	return nil
}

// Subscribe signals after every poll until cancel is called.
func (c *Collector) Subscribe() (ch chan struct{}, cancel func()) {
	ch = make(chan struct{}, 1)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.subs == nil {
		c.subs = map[chan struct{}]bool{}
	}
	c.subs[ch] = true
	return ch, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		delete(c.subs, ch)
	}
}

// Snapshot returns the current picture.
func (c *Collector) Snapshot() (Snapshot, error) {
	now := time.Now()
	known, err := c.Store.Devices()
	if err != nil {
		return Snapshot{}, err
	}
	days, err := c.Store.Days(now, 1)
	if err != nil {
		return Snapshot{}, err
	}
	s := Snapshot{Demo: c.Demo, Today: store.Day{Day: now.Format("2006-01-02")}, Devices: []Device{}}
	if len(days) > 0 {
		s.Today = days[len(days)-1]
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	s.Error = c.errCode
	s.Live = append([]Sample{}, c.live...)
	online := map[string]monitor.Usage{}
	for _, u := range c.usages {
		online[u.MAC] = u
	}
	for _, d := range known {
		out := Device{
			MAC: d.MAC, Name: d.Name, LastSeen: d.LastSeen.Unix(),
			Private: privateMAC(d.MAC), ThisHost: c.HostMACs[d.MAC],
		}
		if u, ok := online[d.MAC]; ok {
			out.Online, out.Band, out.LinkMbps, out.Share = true, u.Band, u.LinkMbps, u.Share
			if c.gap > 0 {
				out.Packets = float64(u.Packets) / c.gap
			}
		}
		s.Devices = append(s.Devices, out)
	}
	return s, nil
}

// privateMAC reports a locally administered (usually randomized) address.
func privateMAC(mac string) bool {
	return len(mac) > 1 && strings.ContainsRune("26ae", rune(mac[1]))
}
