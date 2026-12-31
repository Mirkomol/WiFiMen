package diagnose

import (
	"context"

	"github.com/Mirkomol/WiFiMen/internal/collector"
	"github.com/Mirkomol/WiFiMen/internal/probe"
	"github.com/Mirkomol/WiFiMen/internal/source"
)

// Runner gathers the measurements.
type Runner struct {
	Probe   probe.Prober
	Modem   source.Modem
	Gateway string // the modem's address
}

// Run measures and diagnoses. snap must be taken before the call, so the
// speed test does not count as household usage. A speed test downloads data.
func (r Runner) Run(ctx context.Context, snap collector.Snapshot, plan float64, speedTest bool) Report {
	in := Input{Plan: plan, Devices: snap.Devices}
	// Average the last half minute of traffic.
	if n := len(snap.Live); n > 0 && snap.Error == "" {
		last := snap.Live[max(0, n-6):]
		for _, s := range last {
			in.Down += s.Down / float64(len(last))
		}
		in.HaveDown = true
	}

	// Pings first: scanning for Wi-Fi networks disturbs them.
	internet := make(chan probe.Ping, 1)
	go func() { internet <- r.Probe.Ping(ctx, probe.InternetHost) }()
	in.Gateway = r.Probe.Ping(ctx, r.Gateway)
	in.Internet = <-internet

	_, err := r.Probe.Resolve(ctx)
	in.DNSFailed = err != nil
	if h, ok := r.Modem.(source.HealthReporter); ok {
		if v, err := h.Health(ctx); err == nil {
			in.Health = &v
		}
	}
	in.WiFi = r.Probe.WiFi(ctx)
	if speedTest && in.Internet.Loss < 100 {
		v, err := r.Probe.Speed(ctx)
		in.Speed, in.SpeedFailed = v, err != nil
	}
	return Diagnose(in)
}
