package store

import "time"

// AddQuality counts one connection measurement in its hour. near means the
// trouble was at home, far that it was beyond the modem.
func (s *Store) AddQuality(t time.Time, near, far bool) error {
	hour := t.Unix() / 3600
	_, err := s.db.Exec(`INSERT INTO quality(hour, samples, near, far) VALUES(?, 1, ?, ?)
		ON CONFLICT(hour) DO UPDATE SET samples = samples + 1, near = near + excluded.near, far = far + excluded.far`,
		hour, near, far)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`DELETE FROM quality WHERE hour < ?`, hour-31*24)
	return err
}

// Report sums up the last seven days. It only covers the time WiFiMen ran.
type Report struct {
	Down          uint64  `json:"down"`
	Up            uint64  `json:"up"`
	BusiestDay    string  `json:"busiestDay"`
	Outages       int     `json:"outages"`
	OutageMinutes int     `json:"outageMinutes"`
	Hours         int     `json:"hours"`     // hours with connection measurements
	Near          float64 `json:"near"`      // percent of the time with trouble at home
	Far           float64 `json:"far"`       // and beyond the modem
	WorstHour     int     `json:"worstHour"` // hour of the day, -1 if none stands out
}

const (
	// An hour of the day needs this much measuring, and this share of
	// trouble, before it is called the worst.
	enoughSamples = 30
	noticeable    = 0.1
)

// Report returns the summary for the week ending at now.
func (s *Store) Report(now time.Time) (Report, error) {
	r := Report{WorstHour: -1}
	days, err := s.Days(now, 7)
	if err != nil {
		return r, err
	}
	var most uint64
	for _, d := range days {
		r.Down, r.Up = r.Down+d.Down, r.Up+d.Up
		if d.Down+d.Up > most {
			most, r.BusiestDay = d.Down+d.Up, d.Day
		}
	}
	week := now.AddDate(0, 0, -7)
	err = s.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(minutes), 0) FROM events WHERE kind = 'internet_up' AND at > ?`,
		week.Unix()).Scan(&r.Outages, &r.OutageMinutes)
	if err != nil {
		return r, err
	}
	rows, err := s.db.Query(`SELECT hour, samples, near, far FROM quality WHERE hour > ?`, week.Unix()/3600)
	if err != nil {
		return r, err
	}
	defer rows.Close()
	var samples, near, far int
	var byHour [24]struct{ samples, bad int }
	for rows.Next() {
		var hour int64
		var n, a, b int
		if err := rows.Scan(&hour, &n, &a, &b); err != nil {
			return r, err
		}
		r.Hours++
		samples, near, far = samples+n, near+a, far+b
		h := &byHour[time.Unix(hour*3600, 0).In(now.Location()).Hour()]
		h.samples, h.bad = h.samples+n, h.bad+a+b
	}
	if samples > 0 {
		r.Near, r.Far = 100*float64(near)/float64(samples), 100*float64(far)/float64(samples)
	}
	worst := noticeable
	for hour, h := range byHour {
		if h.samples >= enoughSamples && float64(h.bad)/float64(h.samples) > worst {
			worst, r.WorstHour = float64(h.bad)/float64(h.samples), hour
		}
	}
	return r, rows.Err()
}
