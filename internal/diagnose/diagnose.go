// Package diagnose answers "why is it slow?" from measurements.
package diagnose

import (
	"math"

	"github.com/Mirkomol/WiFiMen/internal/collector"
	"github.com/Mirkomol/WiFiMen/internal/probe"
	"github.com/Mirkomol/WiFiMen/internal/source"
)

// Level says how much an area contributes to slowness.
type Level string

const (
	OK      Level = "ok"
	Warn    Level = "warn"
	Bad     Level = "bad"
	Unknown Level = "unknown"
)

// The five areas that can make a home network slow.
const (
	Provider = "provider"
	Modem    = "modem"
	Signal   = "signal"
	Band     = "band"
	Usage    = "usage"
)

// Finding is the judgement about one area. The interface turns Code and
// Params into words.
type Finding struct {
	Area   string         `json:"area"`
	Level  Level          `json:"level"`
	Code   string         `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

// Report is the whole diagnosis.
type Report struct {
	Verdict  *Finding  `json:"verdict"` // nil when nothing is wrong
	Findings []Finding `json:"findings"`
}

// Input is everything measured.
type Input struct {
	Gateway, Internet probe.Ping
	DNSFailed         bool
	WiFi              *probe.WiFi
	Health            *source.Health
	Speed             float64 // 0 when not tested
	SpeedFailed       bool
	Plan              float64 // the tariff in Mbit/s; 0 when unknown
	Down              float64 // current whole-home download, Mbit/s
	HaveDown          bool
	Devices           []collector.Device
}

// Thresholds.
const (
	lossBad       = 5.0 // percent
	gatewayWarnMs = 20.0
	gatewayBadMs  = 60.0
	extraWarnMs   = 150.0 // beyond the gateway round trip
	signalWarn    = -67   // dBm
	signalBad     = -75
	slowLink      = 40.0 // Mbit/s
	longUptime    = 14 * 24 * 3600
)

// Diagnose judges every area and picks the most likely cause.
func Diagnose(in Input) Report {
	busy := in.Plan > 0 && in.HaveDown && in.Down >= 0.8*in.Plan
	f := []Finding{provider(in, busy), modem(in), signal(in), band(in), usage(in, busy)}
	r := Report{Findings: f}
	// Broken things first; among mere warnings, what is easiest to fix first.
	for _, pass := range []struct {
		level Level
		order []int
	}{{Bad, []int{0, 1, 2, 4, 3}}, {Warn, []int{4, 2, 0, 3, 1}}} {
		for _, i := range pass.order {
			if f[i].Level == pass.level {
				r.Verdict = &f[i]
				return r
			}
		}
	}
	return r
}

func found(area string, level Level, code string, kv ...any) Finding {
	f := Finding{Area: area, Level: level, Code: code, Params: map[string]any{}}
	for i := 0; i+1 < len(kv); i += 2 {
		f.Params[kv[i].(string)] = kv[i+1]
	}
	return f
}

func provider(in Input, busy bool) Finding {
	extra := math.Max(0, in.Internet.Ms-in.Gateway.Ms)
	ms := math.Round(in.Internet.Ms)
	switch {
	case in.Gateway.Loss >= 100:
		return found(Provider, Unknown, "provider_unknown")
	case in.Internet.Loss >= 100:
		return found(Provider, Bad, "no_internet")
	case in.Gateway.Loss >= lossBad || in.Gateway.Ms >= gatewayBadMs:
		// A broken link to the modem drops lookups and pings by itself.
		return found(Provider, Unknown, "provider_behind_link")
	case in.DNSFailed:
		return found(Provider, Bad, "dns")
	case busy:
		// A full line delays everything, so the provider cannot be judged.
		return found(Provider, Unknown, "provider_busy")
	case in.Internet.Loss-in.Gateway.Loss >= lossBad:
		return found(Provider, Bad, "loss", "loss", math.Round(in.Internet.Loss))
	case in.Speed > 0 && in.Plan > 0 && in.Speed < 0.6*in.Plan:
		// A weak or 2.4 GHz link on this computer limits the test itself.
		if w := in.WiFi; w != nil && (w.RSSI < signalWarn || w.Channel <= 14) {
			return found(Provider, Unknown, "speed_wifi_limit", "speed", math.Round(in.Speed), "plan", in.Plan)
		}
		return found(Provider, Bad, "below_plan", "speed", math.Round(in.Speed), "plan", in.Plan)
	case extra >= extraWarnMs:
		return found(Provider, Warn, "latency", "ms", ms)
	case in.SpeedFailed:
		return found(Provider, Warn, "speed_failed")
	case in.Speed > 0:
		return found(Provider, OK, "provider_ok_speed", "ms", ms, "speed", math.Round(in.Speed))
	}
	return found(Provider, OK, "provider_ok", "ms", ms)
}

func modem(in Input) Finding {
	h := in.Health
	switch {
	case in.Gateway.Loss >= 100:
		return found(Modem, Bad, "unreachable")
	case h == nil:
		return found(Modem, Unknown, "modem_unknown")
	case h.CPU >= 85 || h.Memory >= 90:
		return found(Modem, Bad, "overloaded", "cpu", h.CPU, "memory", h.Memory)
	case h.UptimeSeconds >= longUptime:
		return found(Modem, Warn, "long_uptime", "days", h.UptimeSeconds/86400)
	}
	return found(Modem, OK, "modem_ok", "cpu", h.CPU, "memory", h.Memory)
}

func signal(in Input) Finding {
	g, w := in.Gateway, in.WiFi
	if g.Loss >= 100 {
		return found(Signal, Unknown, "signal_unknown")
	}
	switch {
	case w != nil && w.RSSI < signalBad:
		return found(Signal, Bad, "weak", "rssi", w.RSSI)
	case g.Loss >= lossBad || g.Ms >= gatewayBadMs:
		return found(Signal, Bad, "unstable", "ms", math.Round(g.Ms), "loss", math.Round(g.Loss))
	case w != nil && w.RSSI < signalWarn:
		return found(Signal, Warn, "fair", "rssi", w.RSSI)
	case g.Ms >= gatewayWarnMs:
		return found(Signal, Warn, "unstable", "ms", math.Round(g.Ms), "loss", math.Round(g.Loss))
	case w == nil:
		return found(Signal, OK, "link_ok", "ms", math.Round(g.Ms))
	}
	return found(Signal, OK, "signal_ok", "rssi", w.RSSI)
}

func band(in Input) Finding {
	var slow, fast, weak int
	for _, d := range in.Devices {
		if !d.Online {
			continue
		}
		if d.Band == source.Band24 {
			slow++
		} else {
			fast++
		}
		if d.LinkMbps < slowLink {
			weak++
		}
	}
	switch w := in.WiFi; {
	case slow >= 5 && slow >= 3*fast:
		return found(Band, Warn, "crowded", "slow", slow, "fast", fast)
	case w != nil && w.Channel <= 14 && w.Neighbors >= 4:
		return found(Band, Warn, "neighbors", "n", w.Neighbors, "channel", w.Channel)
	case w != nil && w.Channel <= 14:
		return found(Band, Warn, "this_on_24")
	case weak >= 2:
		return found(Band, Warn, "slow_devices", "n", weak)
	case slow+fast == 0:
		return found(Band, Unknown, "band_unknown")
	}
	return found(Band, OK, "band_ok", "slow", slow, "fast", fast)
}

func usage(in Input, busy bool) Finding {
	if !in.HaveDown {
		return found(Usage, Unknown, "usage_unknown")
	}
	var top *collector.Device
	for i, d := range in.Devices {
		if d.Online && (top == nil || d.Share > top.Share) {
			top = &in.Devices[i]
		}
	}
	mbps := math.Round(in.Down*10) / 10
	switch {
	case busy && top != nil && top.Share >= 0.4:
		return found(Usage, Bad, "saturated_by", "mbps", mbps, "mac", top.MAC)
	case busy:
		return found(Usage, Bad, "saturated", "mbps", mbps)
	case top != nil && top.Share >= 0.5 && in.Down >= 5:
		return found(Usage, Warn, "hog", "mbps", mbps, "mac", top.MAC)
	}
	return found(Usage, OK, "calm", "mbps", mbps)
}
