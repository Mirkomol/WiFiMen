package probe

import (
	"context"
	"time"
)

// Demo returns invented measurements, for the demo mode.
type Demo struct{}

// Ping implements Prober.
func (Demo) Ping(_ context.Context, host string) Ping {
	if host == InternetHost {
		return Ping{Ms: 62}
	}
	return Ping{Ms: 6}
}

// Resolve implements Prober.
func (Demo) Resolve(context.Context) (time.Duration, error) { return 20 * time.Millisecond, nil }

// WiFi implements Prober.
func (Demo) WiFi(context.Context) *WiFi {
	return &WiFi{RSSI: -71, Channel: 6, Rate: 72, Neighbors: 5}
}

// Speed implements Prober.
func (Demo) Speed(context.Context) (float64, error) { return 38, nil }
