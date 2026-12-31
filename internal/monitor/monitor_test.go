package monitor

import (
	"testing"
	"time"

	"github.com/Mirkomol/WiFiMen/internal/source"
)

func TestRate(t *testing.T) {
	if got := Rate(0, 1_250_000, time.Second); got != 10 {
		t.Errorf("Rate = %v, want 10", got)
	}
	if got := Rate(100, 50, time.Second); got != 0 {
		t.Errorf("counter reset: Rate = %v, want 0", got)
	}
}

func TestUsages(t *testing.T) {
	prev := []source.Client{{MAC: "a", TxPackets: 10}, {MAC: "b", TxPackets: 10}}
	cur := []source.Client{{MAC: "a", TxPackets: 20}, {MAC: "b", TxPackets: 40}, {MAC: "new", TxPackets: 999}}
	u := Usages(prev, cur)
	if u[0].MAC != "b" || u[0].Share != 0.75 || u[2].Packets != 0 {
		t.Errorf("unexpected usages: %+v", u)
	}
}
