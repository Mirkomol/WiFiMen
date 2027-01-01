package collector

import "slices"

// markRepeaters sets Via on devices behind a Wi-Fi repeater. A repeater
// replaces the first half of each address with its own locally administered
// prefix, and random private addresses practically never share one, so a
// shared prefix means a shared repeater. A repeater with a single device is
// only noticed when that device is this computer.
func markRepeaters(devices []Device) {
	count := map[string]int{}
	var host []string
	for _, d := range devices {
		if len(d.MAC) != 17 || !privateMAC(d.MAC) {
			continue
		}
		count[d.MAC[:8]]++
		if d.relayedHost {
			host = append(host, d.MAC[:8])
		}
	}
	for i := range devices {
		d := &devices[i]
		if len(d.MAC) != 17 {
			continue
		}
		prefix := d.MAC[:8]
		if count[prefix] > 1 || slices.Contains(host, prefix) {
			// The device's own address is hidden, so nothing is known about it.
			d.Via, d.Private = prefix, false
		}
	}
}
