// Package demo is a made-up modem for trying WiFiMen without hardware.
package demo

import (
	"context"
	"math"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/Mirkomol/WiFiMen/internal/source"
)

// Modem produces changing traffic for a few invented devices.
type Modem struct {
	mu      sync.Mutex
	start   time.Time
	last    time.Time
	traffic source.Traffic
	clients []source.Client
}

var _ source.Modem = (*Modem)(nil)

// New returns a demo modem.
func New() *Modem {
	now := time.Now()
	m := &Modem{start: now, last: now}
	for i, c := range []struct {
		mac  string
		band source.Band
		link float64
	}{
		{"02:00:5e:00:00:01", source.Band24, 58}, {"02:00:5e:00:00:02", source.Band24, 206},
		{"00:00:5e:00:53:03", source.Band24, 20}, {"02:00:5e:00:00:04", source.Band24, 144},
		{"00:00:5e:00:53:05", source.Band24, 72}, {"02:00:5e:00:00:06", source.Band5, 866},
	} {
		m.clients = append(m.clients, source.Client{MAC: c.mac, Band: c.band, LinkMbps: c.link, TxPackets: uint64(i)})
	}
	return m
}

func (m *Modem) advance() {
	now := time.Now()
	d := now.Sub(m.last).Seconds()
	m.last = now
	wave := 1 + math.Sin(now.Sub(m.start).Seconds()/17)
	down := (2 + 9*wave + rand.Float64()*3) * 1e6 / 8 * d
	m.traffic.DownBytes += uint64(down)
	m.traffic.UpBytes += uint64(down * (0.1 + rand.Float64()*0.1))
	for i := range m.clients {
		n := uint64(down / 1500 * rand.Float64() / float64(1+i*i))
		m.clients[i].TxPackets += n
		m.clients[i].RxPackets += n / 3
	}
}

// Health implements source.HealthReporter.
func (m *Modem) Health(context.Context) (source.Health, error) {
	return source.Health{CPU: 7, Memory: 55, UptimeSeconds: 16 * 86400}, nil
}

// Traffic implements source.Modem.
func (m *Modem) Traffic(context.Context) (source.Traffic, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.advance()
	return m.traffic, nil
}

// Clients implements source.Modem.
func (m *Modem) Clients(context.Context) ([]source.Client, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.advance()
	return append([]source.Client{}, m.clients...), nil
}
