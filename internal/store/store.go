// Package store keeps device names and traffic history in SQLite.
package store

import (
	"database/sql"
	"errors"
	"slices"
	"strings"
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
		CREATE TABLE IF NOT EXISTS events(id INTEGER PRIMARY KEY AUTOINCREMENT, at INTEGER NOT NULL,
			kind TEXT NOT NULL, mac TEXT NOT NULL, minutes INTEGER NOT NULL, seen INTEGER NOT NULL DEFAULT 0);
		CREATE TABLE IF NOT EXISTS groups(key TEXT PRIMARY KEY, name TEXT NOT NULL);
		CREATE TABLE IF NOT EXISTS quality(hour INTEGER PRIMARY KEY, samples INTEGER NOT NULL,
			near INTEGER NOT NULL, far INTEGER NOT NULL);
		CREATE TABLE IF NOT EXISTS days(day TEXT PRIMARY KEY, down INTEGER NOT NULL, up INTEGER NOT NULL);`)
	if err != nil {
		db.Close()
		return nil, err
	}
	// Columns added after the first release.
	for _, column := range []string{"kind", "owner"} {
		_, err := db.Exec(`ALTER TABLE devices ADD COLUMN ` + column + ` TEXT NOT NULL DEFAULT ''`)
		if err != nil && !strings.Contains(err.Error(), "duplicate column") {
			db.Close()
			return nil, err
		}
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
	Kind      string // phone, computer, tv, other or unset
	Owner     string
	FirstSeen time.Time
	LastSeen  time.Time
}

// Seen records that mac was connected at t and reports whether it is new.
func (s *Store) Seen(mac string, t time.Time) (bool, error) {
	res, err := s.db.Exec(`INSERT OR IGNORE INTO devices(mac, first_seen, last_seen) VALUES(?, ?, ?)`, mac, t.Unix(), t.Unix())
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return n > 0, err
	}
	_, err = s.db.Exec(`UPDATE devices SET last_seen = ? WHERE mac = ?`, t.Unix(), mac)
	return false, err
}

// Describe sets what the user says about a known device and reports whether it
// exists.
func (s *Store) Describe(mac, name, kind, owner string) (bool, error) {
	res, err := s.db.Exec(`UPDATE devices SET name = ?, kind = ?, owner = ? WHERE mac = ?`, name, kind, owner, mac)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// Devices returns every known device, most recently seen first.
func (s *Store) Devices() ([]Device, error) {
	rows, err := s.db.Query(`SELECT mac, name, kind, owner, first_seen, last_seen FROM devices ORDER BY last_seen DESC, mac`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Device
	for rows.Next() {
		var d Device
		var first, last int64
		if err := rows.Scan(&d.MAC, &d.Name, &d.Kind, &d.Owner, &first, &last); err != nil {
			return nil, err
		}
		d.FirstSeen, d.LastSeen = time.Unix(first, 0), time.Unix(last, 0)
		out = append(out, d)
	}
	return out, rows.Err()
}

// Plan returns the tariff speed in Mbit/s, or 0 when not set.
func (s *Store) Plan() (float64, error) { return s.number("plan") }

// SetPlan stores the tariff speed.
func (s *Store) SetPlan(mbps float64) error { return s.setNumber("plan", mbps) }

// Event is something worth telling the user about.
type Event struct {
	ID      int64  `json:"id"`
	At      int64  `json:"at"`
	Kind    string `json:"kind"`
	MAC     string `json:"mac,omitempty"`
	Minutes int    `json:"minutes,omitempty"`
}

// AddEvent stores e and keeps the newest five hundred.
func (s *Store) AddEvent(e Event) error {
	if _, err := s.db.Exec(`INSERT INTO events(at, kind, mac, minutes) VALUES(?, ?, ?, ?)`, e.At, e.Kind, e.MAC, e.Minutes); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM events WHERE id <= (SELECT MAX(id) FROM events) - 500`)
	return err
}

// Events returns what the user has not dismissed, newest first.
func (s *Store) Events() ([]Event, error) {
	rows, err := s.db.Query(`SELECT id, at, kind, mac, minutes FROM events WHERE seen = 0 ORDER BY id DESC LIMIT 20`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		if err := rows.Scan(&e.ID, &e.At, &e.Kind, &e.MAC, &e.Minutes); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Dismiss hides an event.
func (s *Store) Dismiss(id int64) error {
	_, err := s.db.Exec(`UPDATE events SET seen = 1 WHERE id = ?`, id)
	return err
}

// Language returns the language last chosen in the panel.
func (s *Store) Language() (string, error) {
	p, err := s.number("language")
	codes := []string{"uz", "ru", "en"}
	if err != nil || int(p) < 0 || int(p) >= len(codes) {
		return "uz", err
	}
	return codes[int(p)], nil
}

// SetLanguage stores the language for messages sent outside the app.
func (s *Store) SetLanguage(code string) error {
	i := slices.Index([]string{"uz", "ru", "en"}, code)
	if i < 0 {
		return errors.New("unknown language")
	}
	return s.setNumber("language", float64(i))
}

func (s *Store) number(key string) (float64, error) {
	var v float64
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return v, err
}

func (s *Store) setNumber(key string, v float64) error {
	_, err := s.db.Exec(`INSERT INTO settings(key, value) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, v)
	return err
}

// GroupNames returns the names given to networks and repeaters.
func (s *Store) GroupNames() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT key, name FROM groups`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var key, name string
		if err := rows.Scan(&key, &name); err != nil {
			return nil, err
		}
		out[key] = name
	}
	return out, rows.Err()
}

// NameGroup names a network or repeater; an empty name removes it.
func (s *Store) NameGroup(key, name string) error {
	if name == "" {
		_, err := s.db.Exec(`DELETE FROM groups WHERE key = ?`, key)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO groups(key, name) VALUES(?, ?)
		ON CONFLICT(key) DO UPDATE SET name = excluded.name`, key, name)
	return err
}
