package probe

import "testing"

func TestParseScan(t *testing.T) {
	c, err := parseScan([]byte(`{"SPAirPortDataType":[{"spairport_airport_interfaces":[{
		"spairport_current_network_information":{"spairport_network_channel":"6 (2GHz, 20MHz)"},
		"spairport_airport_other_local_wireless_networks":[
			{"spairport_network_channel":"6 (2GHz, 20MHz)","spairport_signal_noise":"-50 dBm / -92 dBm"},
			{"spairport_network_channel":"3 (2GHz, 40MHz)","spairport_security_mode":"spairport_security_mode_none"},
			{"spairport_network_channel":"36 (5GHz, 80MHz)"}]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Current != 6 || len(c.Networks) != 3 || !c.Networks[1].Open || !c.Networks[1].Wide || !c.Networks[2].GHz5 {
		t.Fatalf("%+v", c)
	}
	// Both nearby networks sit near 1 and 6, so 11 is the quiet one.
	if c.Best != 11 {
		t.Errorf("best = %d, %+v", c.Best, c.Choices)
	}
}

func TestMonitorKeepsTheNewest(t *testing.T) {
	var m Monitor
	for i := range keepFor + 5 {
		m.add(Sample{At: int64(i)})
	}
	if s := m.Samples(); len(s) != keepFor || s[0].At != 5 {
		t.Errorf("%d samples from %d", len(s), s[0].At)
	}
}
