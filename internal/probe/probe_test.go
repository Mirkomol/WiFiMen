package probe

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParsePing(t *testing.T) {
	p := parsePing("64 bytes: time=30.0 ms\n64 bytes: time=10.0 ms\n64 bytes: time=20.0 ms\n64 bytes: time=20.1 ms (DUP!)\n", 4)
	if p.Ms != 20 || p.Loss != 25 {
		t.Errorf("%+v", p)
	}
	if p := parsePing("Request timeout", 4); p.Loss != 100 {
		t.Errorf("%+v", p)
	}
}

func TestResolveNeedsOnlyOneName(t *testing.T) {
	lookup := func(_ context.Context, name string) ([]string, error) {
		if name == "good" {
			return []string{"192.0.2.1"}, nil
		}
		return nil, errors.New("no answer")
	}
	if _, err := resolve(context.Background(), []string{"blocked", "good"}, lookup); err != nil {
		t.Error(err)
	}
	if _, err := resolve(context.Background(), []string{"blocked"}, lookup); err == nil {
		t.Error("failure not reported")
	}
}

func TestParseAirport(t *testing.T) {
	w := parseAirport([]byte(`{"SPAirPortDataType":[{"spairport_airport_interfaces":[{
		"spairport_current_network_information":{"spairport_network_channel":"6 (2GHz, 20MHz)",
			"spairport_network_rate":115,"spairport_signal_noise":"-53 dBm / -90 dBm"},
		"spairport_airport_other_local_wireless_networks":[
			{"spairport_network_channel":"6 (2GHz, 20MHz)"},{"spairport_network_channel":"10 (2GHz, 20MHz)"}]}]}]}`))
	if w == nil || *w != (WiFi{RSSI: -53, Channel: 6, Rate: 115, Neighbors: 1}) {
		t.Errorf("%+v", w)
	}
	if parseAirport([]byte(`{}`)) != nil {
		t.Error("empty input gave a link")
	}
}

func TestSpeed(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write(make([]byte, 1<<20))
	}))
	defer s.Close()
	if v, err := speed(context.Background(), s.URL); err != nil || v <= 0 {
		t.Errorf("speed = %v, %v", v, err)
	}
	bad := httptest.NewServer(http.NotFoundHandler())
	defer bad.Close()
	if _, err := speed(context.Background(), bad.URL); err == nil {
		t.Error("error status accepted")
	}
}
