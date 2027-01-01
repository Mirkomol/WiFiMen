package store

import (
	"path/filepath"
	"testing"
	"time"
)

func TestReportAndDetails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 5, 10, 22, 0, 0, 0, time.UTC)
	s.AddTraffic(now, 100, 10)
	s.AddTraffic(now.AddDate(0, 0, -1), 900, 90)
	s.AddEvent(Event{At: now.Unix() - 60, Kind: "internet_up", Minutes: 4})
	for i := range 40 {
		s.AddQuality(now.Add(-2*time.Hour), i < 20, false) // 20:00 is half bad
		s.AddQuality(now.Add(-4*time.Hour), false, false)
	}
	r, err := s.Report(now)
	if err != nil {
		t.Fatal(err)
	}
	want := Report{Down: 1000, Up: 100, BusiestDay: "2026-05-09", Outages: 1, OutageMinutes: 4, Hours: 2, Near: 25, WorstHour: 20}
	if r != want {
		t.Errorf("report = %+v", r)
	}

	s.Seen("m", now)
	if ok, err := s.Describe("m", "name", "phone", "Ali"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	s.Close()
	// Opening an existing database again must keep the added columns working.
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if d, err := s.Devices(); err != nil || d[0].Kind != "phone" || d[0].Owner != "Ali" {
		t.Errorf("%+v %v", d, err)
	}
}
