package collector

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Mirkomol/WiFiMen/internal/modem/demo"
	"github.com/Mirkomol/WiFiMen/internal/source"
	"github.com/Mirkomol/WiFiMen/internal/store"
)

type fake struct{ n uint64 }

func (f *fake) Traffic(context.Context) (source.Traffic, error) {
	f.n++
	return source.Traffic{DownBytes: f.n * 1000, UpBytes: f.n * 100}, nil
}

func (f *fake) Clients(context.Context) ([]source.Client, error) {
	return []source.Client{{MAC: "0a:00:00:00:00:01", Band: source.Band5, TxPackets: f.n * 10}}, nil
}

func TestPollBuildsSnapshot(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	c := &Collector{Modem: &fake{}, Store: st, Interval: time.Second}
	for range 3 {
		if err := c.poll(context.Background(), true); err != nil {
			t.Fatal(err)
		}
	}
	s, err := c.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Live) != 2 || s.Today.Down != 2000 || s.Today.Up != 200 {
		t.Errorf("live=%d today=%+v", len(s.Live), s.Today)
	}
	if len(s.Devices) != 1 || !s.Devices[0].Online || !s.Devices[0].Private || s.Devices[0].Share != 1 {
		t.Errorf("devices=%+v", s.Devices)
	}
	if ok, _ := st.Describe("0a:00:00:00:00:01", "Phone", "", ""); !ok {
		t.Error("rename failed")
	}
}

func TestAlerts(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	c := &Collector{Modem: demo.New(), Store: st, Interval: time.Second, HostIPs: []string{demo.HostIP}}

	// The very first read learns the devices without alerting.
	if err := c.poll(ctx, true); err != nil {
		t.Fatal(err)
	}
	if e, _ := st.Events(); len(e) != 0 {
		t.Fatalf("first run alerted: %+v", e)
	}

	var o outage
	at := time.Unix(1000, 0)
	for i, ok := range []bool{false, false, true, false, false, false, false, true} {
		c.checkInternet(ctx, &o, ok, at.Add(time.Duration(i)*time.Minute))
	}
	e, _ := st.Events()
	if len(e) != 2 || e[0].Kind != InternetUp || e[0].Minutes != 4 || e[1].Kind != InternetDown {
		t.Fatalf("events = %+v", e)
	}
	// Known only through the modem's table, as behind a repeater.
	if err := c.SetBlocked(ctx, "02:00:5e:00:00:06", true); !errors.Is(err, ErrThisHost) {
		t.Errorf("blocking this computer: %v", err)
	}
	c.HostIPs = nil
	if err := c.SetBlocked(ctx, "02:00:5e:00:00:01", true); err == nil {
		t.Error("blocked without knowing which device is this computer")
	}
}
