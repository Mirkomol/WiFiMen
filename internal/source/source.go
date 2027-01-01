// Package source defines what a modem driver can report.
package source

import (
	"context"
	"errors"
)

// Band is a Wi-Fi frequency band.
type Band string

const (
	Band24 Band = "2.4GHz"
	Band5  Band = "5GHz"
)

// Traffic holds the whole-home byte counters since the modem started.
type Traffic struct {
	UpBytes   uint64
	DownBytes uint64
}

// Client is one connected Wi-Fi device. Counters are packets, not bytes.
type Client struct {
	MAC         string
	Band        Band
	TxPackets   uint64 // modem to device (download)
	RxPackets   uint64 // device to modem (upload)
	LinkMbps    float64
	PowerSaving bool
}

// Health is the modem's own condition.
type Health struct {
	CPU           int // percent
	Memory        int // percent
	UptimeSeconds int
}

// HealthReporter is implemented by modems that can report their condition.
type HealthReporter interface {
	Health(ctx context.Context) (Health, error)
}

// ErrAllowList means the modem only admits listed devices, a mode WiFiMen
// does not edit.
var ErrAllowList = errors.New("the modem uses an allow list; change it in the modem panel")

// Blocker is implemented by modems that can keep a device off the network.
type Blocker interface {
	// Addresses maps each local IP to the MAC the modem sees for it, which a
	// Wi-Fi repeater can make different from the device's own.
	Addresses(ctx context.Context) (map[string]string, error)
	Blocked(ctx context.Context) ([]string, error)
	SetBlocked(ctx context.Context, mac string, blocked bool) error
}

// Modem is implemented by every supported modem.
type Modem interface {
	Traffic(ctx context.Context) (Traffic, error)
	Clients(ctx context.Context) ([]Client, error)
}
