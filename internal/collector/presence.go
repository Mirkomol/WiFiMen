package collector

import "time"

// A phone that sleeps drops off for a while, so only a longer absence counts
// as leaving.
const away = 10 * time.Minute

// arrivals remembers since when each device has been home.
type arrivals struct {
	last   time.Time // of the previous reading
	seen   map[string]time.Time
	joined map[string]int64
}

// note records the devices present now. When WiFiMen was not watching just
// before, nobody's arrival time is known.
func (a *arrivals) note(macs []string, now time.Time) {
	watching := !a.last.IsZero() && now.Sub(a.last) < away
	if a.seen == nil || !watching {
		a.seen, a.joined = map[string]time.Time{}, map[string]int64{}
	}
	for _, mac := range macs {
		if before, ok := a.seen[mac]; watching && (!ok || now.Sub(before) >= away) {
			a.joined[mac] = now.Unix()
		}
		a.seen[mac] = now
	}
	a.last = now
}
