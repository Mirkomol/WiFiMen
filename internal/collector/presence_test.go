package collector

import (
	"testing"
	"time"
)

func TestArrivals(t *testing.T) {
	var a arrivals
	at := time.Unix(0, 0)
	see := func(minute int, macs ...string) { a.note(macs, at.Add(time.Duration(minute)*time.Minute)) }

	see(1, "home")
	for m := 2; m <= 20; m++ {
		if m == 20 {
			see(m, "home", "guest")
		} else {
			see(m, "home")
		}
	}
	if a.joined["home"] != 0 || a.joined["guest"] != 20*60 {
		t.Errorf("joined = %v", a.joined)
	}
	see(25) // a short nap does not count
	see(27, "guest")
	if a.joined["guest"] != 20*60 {
		t.Errorf("after a nap: %v", a.joined)
	}
	see(200, "guest") // the computer slept, so nothing is known
	if len(a.joined) != 0 {
		t.Errorf("after sleep: %v", a.joined)
	}
}
