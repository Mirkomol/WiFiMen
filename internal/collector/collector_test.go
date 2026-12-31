package collector

import (
	"context"
	"path/filepath"
	"testing"
	"time"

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
	if ok, _ := st.Rename("0a:00:00:00:00:01", "Phone"); !ok {
		t.Error("rename failed")
	}
}
