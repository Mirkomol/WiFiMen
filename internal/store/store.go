// Package store keeps device names and traffic history in SQLite.
package store

import (
	"database/sql"
	"errors"
	"time"

	_ "modernc.org/sqlite"
)

// Store is safe for concurrent use.
type Store struct{ db *sql.DB }

// Day is the traffic measured on one calendar day.
type Day struct {
	Day  string `json:"day"`
	Down uint64 `json:"down"`
	Up   uint64 `json:"up"`
}

const (
	dayFormat = "2006-01-02"
	keepDays  = 365
)

// Open creates or opens the database at path.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`
		CREATE TABLE IF NOT EXISTS devices(mac TEXT PRIMARY KEY, name TEXT NOT NULL DEFAULT '',
			first_seen INTEGER NOT NULL, last_seen INTEGER NOT NULL);
		CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY, value REAL NOT NULL);
		CREATE TABLE IF NOT EXISTS days(day TEXT PRIMARY KEY, down INTEGER NOT NULL, up INTEGER NOT NULL);`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db}, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// AddTraffic adds measured bytes to the day of t and drops old days.
func (s *Store) AddTraffic(t time.Time, down, up uint64) error {
	_, err := s.db.Exec(`INSERT INTO days(day, down, up) VALUES(?, ?, ?)
		ON CONFLICT(day) DO UPDATE SET down = down + excluded.down, up = up + excluded.up`,
		t.Format(dayFormat), int64(down), int64(up))
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`DELETE FROM days WHERE day < ?`, t.AddDate(0, 0, -keepDays).Format(dayFormat))
	return err
}

// Days returns the last n days up to now, oldest first. Days without
// measurements are left out.
func (s *Store) Days(now time.Time, n int) ([]Day, error) {
	rows, err := s.db.Query(`SELECT day, down, up FROM days WHERE day > ? ORDER BY day`,
		now.AddDate(0, 0, -n).Format(dayFormat))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Day{}
	for rows.Next() {
		var d Day
		if err := rows.Scan(&d.Day, &d.Down, &d.Up); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Device is a device that has been seen on the network.
type Device struct {
	MAC       string
	Name      string
	FirstSeen time.Time
	LastSeen  time.Time
}

// Seen records that mac was connected at t.
func (s *Store) Seen(mac string, t time.Time) error {
	_, err := s.db.Exec(`INSERT INTO devices(mac, first_seen, last_seen) VALUES(?, ?, ?)
		ON CONFLICT(mac) DO UPDATE SET last_seen = excluded.last_seen`, mac, t.Unix(), t.Unix())
	return err
}

// Rename sets the name of a known device and reports whether it exists.
func (s *Store) Rename(mac, name string) (bool, error) {
	res, err := s.db.Exec(`UPDATE devices SET name = ? WHERE mac = ?`, name, mac)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// Devices returns every known device, most recently seen first.
func (s *Store) Devices() ([]Device, error) {
	rows, err := s.db.Query(`SELECT mac, name, first_seen, last_seen FROM devices ORDER BY last_seen DESC, mac`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Device
	for rows.Next() {
		var d Device
		var first, last int64
		if err := rows.Scan(&d.MAC, &d.Name, &first, &last); err != nil {
			return nil, err
		}
		d.FirstSeen, d.LastSeen = time.Unix(first, 0), time.Unix(last, 0)
		out = append(out, d)
	}
	return out, rows.Err()
}

// Plan returns the tariff speed in Mbit/s, or 0 when not set.
func (s *Store) Plan() (float64, error) {
	var v float64
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = 'plan'`).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return v, err
}

// SetPlan stores the tariff speed.
func (s *Store) SetPlan(mbps float64) error {
	_, err := s.db.Exec(`INSERT INTO settings(key, value) VALUES('plan', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, mbps)
	return err
}
