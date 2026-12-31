// Package probe measures the connection from this computer.
package probe

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Ping is the result of a round of pings.
type Ping struct {
	Ms   float64 `json:"ms"`   // median round trip
	Loss float64 `json:"loss"` // percent; 100 means no answer
}

// WiFi describes this computer's own wireless link.
type WiFi struct {
	RSSI      int `json:"rssi"` // dBm
	Channel   int `json:"channel"`
	Rate      int `json:"rate"`      // Mbit/s
	Neighbors int `json:"neighbors"` // other networks on the same channel
}

// InternetHost is pinged to judge the provider.
const InternetHost = "1.1.1.1"

// Prober is what a diagnosis needs to measure.
type Prober interface {
	Ping(ctx context.Context, host string) Ping
	Resolve(ctx context.Context) (time.Duration, error)
	// WiFi returns nil when there is no wireless link or it cannot be read.
	WiFi(ctx context.Context) *WiFi
	// Speed returns the download speed in Mbit/s. It uses real data.
	Speed(ctx context.Context) (float64, error)
}

// System measures with the operating system's tools.
type System struct{}

// Duplicate replies end in "(DUP!)" and must not hide lost ones.
var pingTime = regexp.MustCompile(`(?m)time=([\d.]+) ms\s*$`)

const pingCount = 15

// Ping implements Prober.
func (System) Ping(ctx context.Context, host string) Ping {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	// ping exits non-zero on loss, so only the output matters.
	out, _ := exec.CommandContext(ctx, "ping", "-c", strconv.Itoa(pingCount), "-i", "0.2", host).Output()
	return parsePing(string(out), pingCount)
}

func parsePing(out string, sent int) Ping {
	var times []float64
	for _, m := range pingTime.FindAllStringSubmatch(out, -1) {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			times = append(times, v)
		}
	}
	if len(times) == 0 {
		return Ping{Loss: 100}
	}
	slices.Sort(times)
	return Ping{Ms: times[len(times)/2], Loss: 100 * float64(max(0, sent-len(times))) / float64(sent)}
}

// Resolve implements Prober.
func (System) Resolve(ctx context.Context) (time.Duration, error) {
	return resolve(ctx, lookupNames, net.DefaultResolver.LookupHost)
}

// A single name can be blocked or broken on some networks, so DNS counts as
// working when any of these resolves.
var lookupNames = []string{"google.com", "cloudflare.com", "wikipedia.org"}

func resolve(ctx context.Context, names []string, lookup func(context.Context, string) ([]string, error)) (time.Duration, error) {
	var err error
	for _, name := range names {
		one, cancel := context.WithTimeout(ctx, 3*time.Second)
		start := time.Now()
		_, err = lookup(one, name)
		cancel()
		if err == nil {
			return time.Since(start), nil
		}
	}
	return 0, err
}

// WiFi implements Prober. Only macOS is supported.
func (System) WiFi(ctx context.Context) *WiFi {
	if runtime.GOOS != "darwin" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "system_profiler", "SPAirPortDataType", "-json").Output()
	if err != nil {
		return nil
	}
	return parseAirport(out)
}

func parseAirport(b []byte) *WiFi {
	type network struct {
		Channel string `json:"spairport_network_channel"`
		Signal  string `json:"spairport_signal_noise"`
		Rate    int    `json:"spairport_network_rate"`
	}
	var doc struct {
		Data []struct {
			Interfaces []struct {
				Current *network  `json:"spairport_current_network_information"`
				Others  []network `json:"spairport_airport_other_local_wireless_networks"`
			} `json:"spairport_airport_interfaces"`
		} `json:"SPAirPortDataType"`
	}
	if json.Unmarshal(b, &doc) != nil {
		return nil
	}
	channel := func(s string) int {
		n, _ := strconv.Atoi(strings.SplitN(s, " ", 2)[0])
		return n
	}
	for _, d := range doc.Data {
		for _, i := range d.Interfaces {
			if i.Current == nil || i.Current.Signal == "" {
				continue
			}
			w := &WiFi{Channel: channel(i.Current.Channel), Rate: i.Current.Rate}
			if _, err := fmt.Sscanf(i.Current.Signal, "%d dBm", &w.RSSI); err != nil {
				return nil
			}
			for _, o := range i.Others {
				if channel(o.Channel) == w.Channel {
					w.Neighbors++
				}
			}
			return w
		}
	}
	return nil
}

const (
	speedURL     = "https://speed.cloudflare.com/__down?bytes=6000000"
	speedStreams = 4
)

// Speed implements Prober: it downloads about 24 MB from Cloudflare.
func (System) Speed(ctx context.Context) (float64, error) {
	return speed(ctx, speedURL)
}

func speed(ctx context.Context, url string) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		total int64
		fail  error
	)
	start := time.Now()
	for range speedStreams {
		wg.Go(func() {
			var n int64
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err == nil {
				var res *http.Response
				if res, err = http.DefaultClient.Do(req); err == nil {
					defer res.Body.Close()
					if res.StatusCode != http.StatusOK {
						err = fmt.Errorf("speed test server answered %d", res.StatusCode)
					} else {
						// A slow line hits the deadline; what arrived still counts.
						n, err = io.Copy(io.Discard, res.Body)
					}
				}
			}
			mu.Lock()
			defer mu.Unlock()
			total += n
			if err != nil {
				fail = err
			}
		})
	}
	wg.Wait()
	if total == 0 {
		return 0, fmt.Errorf("speed test failed: %w", fail)
	}
	return float64(total) * 8 / 1e6 / time.Since(start).Seconds(), nil
}
