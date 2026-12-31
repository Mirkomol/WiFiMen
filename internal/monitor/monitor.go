// Package monitor turns two counter readings into rates.
package monitor

import (
	"sort"
	"time"

	"github.com/Mirkomol/WiFiMen/internal/source"
)

// Rate returns megabits per second. A counter that went backwards
// (modem restart) gives zero.
func Rate(prev, cur uint64, d time.Duration) float64 {
	if cur < prev || d <= 0 {
		return 0
	}
	return float64(cur-prev) * 8 / 1e6 / d.Seconds()
}

// Usage is one device's activity between two readings.
type Usage struct {
	source.Client
	Packets uint64
	Share   float64 // 0..1 of all Wi-Fi packets; an estimate of traffic share
}

// Usages compares two client lists, busiest first.
func Usages(prev, cur []source.Client) []Usage {
	type key struct {
		mac  string
		band source.Band
	}
	old := map[key]source.Client{}
	for _, c := range prev {
		old[key{c.MAC, c.Band}] = c
	}
	out := make([]Usage, 0, len(cur))
	var total uint64
	for _, c := range cur {
		u := Usage{Client: c}
		// A new or reconnected device has no usable baseline.
		if p, ok := old[key{c.MAC, c.Band}]; ok && c.TxPackets >= p.TxPackets && c.RxPackets >= p.RxPackets {
			u.Packets = c.TxPackets - p.TxPackets + c.RxPackets - p.RxPackets
		}
		total += u.Packets
		out = append(out, u)
	}
	for i := range out {
		if total > 0 {
			out[i].Share = float64(out[i].Packets) / float64(total)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Packets > out[j].Packets })
	return out
}
