package btg710ax

import "testing"

func TestParseHealth(t *testing.T) {
	h, err := parseHealth(`<td width=60%><font size=2>1 day , 10 H 58 min</td>
		<div aria-valuenow="6"></div><div aria-valuenow="55"></div>`)
	if err != nil || h.CPU != 6 || h.Memory != 55 || h.UptimeSeconds != 86400+10*3600+58*60 {
		t.Errorf("%+v, %v", h, err)
	}
	if h, err := parseHealth(`<td>0 H 5 min</td><i aria-valuenow="1"></i><i aria-valuenow="2"></i>`); err != nil || h.UptimeSeconds != 300 {
		t.Errorf("%+v, %v", h, err)
	}
}
