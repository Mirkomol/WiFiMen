package collector

import "testing"

func TestMarkRepeaters(t *testing.T) {
	d := []Device{
		{MAC: "0a:00:5e:00:00:01", Private: true}, {MAC: "0a:00:5e:00:00:02", Private: true},
		{MAC: "06:00:5e:00:00:03", Private: true},
		{MAC: "0e:00:5e:00:00:04", Private: true, relayedHost: true},
		// A maker's own prefix is shared by identical gadgets, not a repeater.
		{MAC: "00:00:5e:00:53:05"}, {MAC: "00:00:5e:00:53:06"},
	}
	markRepeaters(d)
	for i, want := range []string{"0a:00:5e", "0a:00:5e", "", "0e:00:5e", "", ""} {
		if d[i].Via != want || want != "" && d[i].Private {
			t.Errorf("device %d: %+v, want via %q", i, d[i], want)
		}
	}
}
