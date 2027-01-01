// Package collector polls the modem and keeps the current picture of the network.
package collector

import (
	"context"
	"errors"
	"log"
	"slices"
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
	Kind     string      `json:"kind"`
	Owner    string      `json:"owner"`
	Since    int64       `json:"since"` // arrived at, 0 if unknown
	IP       string      `json:"ip"`
	Via      string      `json:"via,omitempty"` // repeater it connects through
	Online   bool        `json:"online"`
	Band     source.Band `json:"band,omitempty"`
	LinkMbps float64     `json:"link"`
	Share    float64     `json:"share"`
	Packets  float64     `json:"pps"`
	LastSeen int64       `json:"lastSeen"`
	Private  bool        `json:"private"` // randomized address
	ThisHost bool        `json:"thisHost"`
	Blocked  bool        `json:"blocked"`

	relayedHost bool // this computer, seen through a repeater
}

// Snapshot is everything the home page shows.
type Snapshot struct {
	Error    string        `json:"error"` // "", "login" or "unreachable"
	Demo     bool          `json:"demo"`
	Live     []Sample      `json:"live"`
	Today    store.Day     `json:"today"`
	Devices  []Device      `json:"devices"`
	CanBlock bool          `json:"canBlock"`
	Events   []store.Event `json:"events"`
	Relayed  bool          `json:"relayed"`
	// Names of networks and repeaters, by band or repeater prefix.
	Groups map[string]string `json:"groups"`
}

const (
	liveSamples  = 60
	clientsEvery = 3  // traffic ticks per device-list read
	blockedEvery = 60 // and per block-list read, which rarely changes
	addressEvery = 12 // and per address-table read
)

// Collector owns the polling loop.
type Collector struct {
	Modem    source.Modem
	Store    *store.Store
	Interval time.Duration
	HostMACs map[string]bool
	HostIPs  []string
	Demo     bool
	Notify   Notifier // may be nil

	mu      sync.Mutex
	live    []Sample
	usages  []monitor.Usage
	gap     float64 // seconds covered by the current usages
	errCode string
	subs    map[chan struct{}]bool
	blocked []string
	seenAs  []string          // this computer's MACs as the modem sees them
	ips     map[string]string // MAC to local IP
	relayed bool              // a repeater rewrites them
	home    arrivals
	// baseline is set once known devices exist, so a first run stays quiet.
	baseline bool

	prev      *source.Traffic
	prevAt    time.Time
	clients   []source.Client
	clientsAt time.Time
}

// Run polls until ctx ends.
func (c *Collector) Run(ctx context.Context) {
	if known, err := c.Store.Devices(); err == nil {
		c.baseline = len(known) > 0
	}
	for tick := 0; ; tick++ {
		wait := c.Interval
		err := c.poll(ctx, tick%clientsEvery == 0)
		if b, ok := c.Modem.(source.Blocker); ok && err == nil && tick%addressEvery == 0 {
			if _, err := c.readHost(ctx, b); err != nil && ctx.Err() == nil {
				log.Print("addresses: ", err)
			}
		}
		if err == nil && tick%blockedEvery == 0 {
			// Not worth calling the modem unreachable over.
			if err := c.readBlocked(ctx); err != nil && ctx.Err() == nil {
				log.Print("block list: ", err)
			}
		}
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
		c.mu.Unlock()
		c.publish()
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
		isNew, err := c.Store.Seen(cl.MAC, now)
		if err != nil {
			log.Print("store: ", err)
		}
		if isNew && c.baseline {
			c.event(ctx, now, NewDevice, cl.MAC, 0)
		}
	}
	c.baseline = c.baseline || len(clients) > 0
	usages := monitor.Usages(c.clients, clients)
	gap := now.Sub(c.clientsAt).Seconds()
	c.clients, c.clientsAt = clients, now
	macs := make([]string, len(clients))
	for i, cl := range clients {
		macs[i] = cl.MAC
	}
	c.mu.Lock()
	c.home.note(macs, now)
	c.usages, c.gap = usages, gap
	c.mu.Unlock()
	return nil
}

func (c *Collector) publish() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for ch := range c.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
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
	events, err := c.Store.Events()
	if err != nil {
		return Snapshot{}, err
	}
	groups, err := c.Store.GroupNames()
	if err != nil {
		return Snapshot{}, err
	}
	_, canBlock := c.Modem.(source.Blocker)
	s := Snapshot{Groups: groups, CanBlock: canBlock, Events: events, Demo: c.Demo, Today: store.Day{Day: now.Format("2006-01-02")}, Devices: []Device{}}
	if len(days) > 0 {
		s.Today = days[len(days)-1]
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	s.Error, s.Relayed = c.errCode, c.relayed
	s.Live = append([]Sample{}, c.live...)
	online := map[string]monitor.Usage{}
	for _, u := range c.usages {
		online[u.MAC] = u
	}
	for _, d := range known {
		out := Device{
			MAC: d.MAC, IP: c.ips[d.MAC], Name: d.Name, Kind: d.Kind, Owner: d.Owner, Since: c.home.joined[d.MAC], LastSeen: d.LastSeen.Unix(),
			Private: privateMAC(d.MAC), ThisHost: c.isHost(d.MAC), Blocked: slices.Contains(c.blocked, d.MAC),
		}
		if u, ok := online[d.MAC]; ok && !out.Blocked {
			out.Online, out.Band, out.LinkMbps, out.Share = true, u.Band, u.LinkMbps, u.Share
			if c.gap > 0 {
				out.Packets = float64(u.Packets) / c.gap
			}
		}
		out.relayedHost = out.ThisHost && !c.HostMACs[d.MAC]
		s.Devices = append(s.Devices, out)
	}
	markRepeaters(s.Devices)
	return s, nil
}

// privateMAC reports a locally administered (usually randomized) address.
func privateMAC(mac string) bool {
	return len(mac) > 1 && strings.ContainsRune("26ae", rune(mac[1]))
}
