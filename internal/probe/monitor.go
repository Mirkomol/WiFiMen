package probe

import (
	"context"
	"sync"
	"time"
)

// Sample is one measurement of both hops at a moment.
type Sample struct {
	At       int64 `json:"at"`
	Modem    Ping  `json:"modem"`    // this computer to the modem
	Internet Ping  `json:"internet"` // this computer to the internet
}

const (
	every   = 10 * time.Second
	keepFor = 180 // samples: half an hour
)

// Monitor keeps a short history of the connection's delay and loss. It is held
// in memory only.
type Monitor struct {
	// Record, if set, receives each sample to keep for longer.
	Record func(Sample)

	mu      sync.Mutex
	samples []Sample
}

// Run measures until ctx ends.
func (m *Monitor) Run(ctx context.Context, p Prober, gateway string) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		s := Sample{At: time.Now().Unix()}
		var wg sync.WaitGroup
		wg.Go(func() { s.Modem = p.Ping(ctx, gateway) })
		wg.Go(func() { s.Internet = p.Ping(ctx, InternetHost) })
		wg.Wait()
		if ctx.Err() != nil {
			return
		}
		m.add(s)
		if m.Record != nil {
			m.Record(s)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (m *Monitor) add(s Sample) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.samples = append(m.samples, s)
	if len(m.samples) > keepFor {
		m.samples = m.samples[len(m.samples)-keepFor:]
	}
}

// Samples returns the history, oldest first.
func (m *Monitor) Samples() []Sample {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Sample{}, m.samples...)
}

// Trouble says where a sample went wrong: near is between this computer and
// the modem, far is beyond it.
func (s Sample) Trouble() (near, far bool) {
	near = s.Modem.Loss > 2 || s.Modem.Ms > 30
	return near, !near && (s.Internet.Loss > 2 || s.Internet.Ms > 150)
}
