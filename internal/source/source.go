// Package source defines what a modem driver can report.
package source

import "context"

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

// Modem is implemented by every supported modem.
type Modem interface {
	Traffic(ctx context.Context) (Traffic, error)
	Clients(ctx context.Context) ([]Client, error)
}
