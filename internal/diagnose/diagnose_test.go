package diagnose

import (
	"testing"

	"github.com/Mirkomol/WiFiMen/internal/collector"
	"github.com/Mirkomol/WiFiMen/internal/probe"
	"github.com/Mirkomol/WiFiMen/internal/source"
)

func healthy() Input {
	return Input{
		Gateway: probe.Ping{Ms: 4}, Internet: probe.Ping{Ms: 60},
		WiFi:   &probe.WiFi{RSSI: -50, Channel: 36},
		Health: &source.Health{CPU: 5, Memory: 55, UptimeSeconds: 3600},
		Plan:   100, Down: 2, HaveDown: true,
		Devices: []collector.Device{{MAC: "a", Online: true, Band: source.Band5, LinkMbps: 400, Share: 1}},
	}
}

func TestVerdict(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*Input)
		want   string
	}{
		"healthy":     {func(*Input) {}, ""},
		"no internet": {func(in *Input) { in.Internet = probe.Ping{Loss: 100} }, "no_internet"},
		"lossy link is not the provider's fault": {func(in *Input) {
			in.Gateway.Loss, in.DNSFailed, in.Internet.Loss = 30, true, 30
		}, "unstable"},
		"dns":             {func(in *Input) { in.DNSFailed = true }, "dns"},
		"modem gone":      {func(in *Input) { in.Gateway = probe.Ping{Loss: 100} }, "unreachable"},
		"busy modem":      {func(in *Input) { in.Health.CPU = 99 }, "overloaded"},
		"weak signal":     {func(in *Input) { in.WiFi.RSSI = -80 }, "weak"},
		"downloading":     {func(in *Input) { in.Down = 90; in.Internet.Ms = 900 }, "saturated_by"},
		"below plan":      {func(in *Input) { in.Speed = 20 }, "below_plan"},
		"2.4 limits test": {func(in *Input) { in.Speed = 20; in.WiFi.Channel = 6 }, "this_on_24"},
		"crowded": {func(in *Input) {
			for range 6 {
				in.Devices = append(in.Devices, collector.Device{Online: true, Band: source.Band24, LinkMbps: 100})
			}
		}, "crowded"},
	} {
		in := healthy()
		c.change(&in)
		got := ""
		if v := Diagnose(in).Verdict; v != nil {
			got = v.Code
		}
		if got != c.want {
			t.Errorf("%s: verdict %q, want %q", name, got, c.want)
		}
	}
}

func TestEveryAreaJudged(t *testing.T) {
	if r := Diagnose(Input{}); len(r.Findings) != 5 {
		t.Errorf("findings = %+v", r.Findings)
	}
}
