package probe

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Network is a Wi-Fi network heard nearby. Names are not kept: macOS hides them.
type Network struct {
	Channel int  `json:"channel"`
	Wide    bool `json:"wide"`   // 40 MHz
	Signal  int  `json:"signal"` // dBm, 0 when unknown
	Open    bool `json:"open"`   // no password
	GHz5    bool `json:"ghz5"`
}

// Choice is how busy one of the 2.4 GHz channels worth using is.
type Choice struct {
	Channel int     `json:"channel"`
	Load    float64 `json:"load"` // roughly, networks heard at full strength
}

// Channels is the result of looking around.
type Channels struct {
	Current  int       `json:"current"` // this computer's channel, 0 if unknown
	Networks []Network `json:"networks"`
	Choices  []Choice  `json:"choices"`
	Best     int       `json:"best"`
}

// Scanner is a Prober that can also list nearby networks.
type Scanner interface {
	Scan(ctx context.Context) (Channels, error)
}

// Analyze rates channels 1, 6 and 11, the three that do not overlap. A network
// counts more the stronger it is and the closer its channel.
func Analyze(current int, nets []Network) Channels {
	c := Channels{Current: current, Networks: nets}
	for _, channel := range []int{1, 6, 11} {
		load := 0.0
		for _, n := range nets {
			if n.GHz5 {
				continue
			}
			reach := 5.0 // channels apart at which 20 MHz signals stop meeting
			if n.Wide {
				reach = 9
			}
			overlap := max(0, 1-math.Abs(float64(n.Channel-channel))/reach)
			strength := 0.5
			if n.Signal != 0 {
				strength = min(1, max(0.05, float64(n.Signal+95)/45))
			}
			load += overlap * strength
		}
		c.Choices = append(c.Choices, Choice{channel, math.Round(load*100) / 100})
		if c.Best == 0 || load < c.load(c.Best) {
			c.Best = channel
		}
	}
	return c
}

func (c Channels) load(channel int) float64 {
	for _, x := range c.Choices {
		if x.Channel == channel {
			return x.Load
		}
	}
	return math.Inf(1)
}

// Scan implements Scanner. Only macOS is supported.
func (System) Scan(ctx context.Context) (Channels, error) {
	if runtime.GOOS != "darwin" {
		return Channels{}, fmt.Errorf("scanning is not supported on %s", runtime.GOOS)
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "system_profiler", "SPAirPortDataType", "-json").Output()
	if err != nil {
		return Channels{}, err
	}
	return parseScan(out)
}

func parseScan(b []byte) (Channels, error) {
	type network struct {
		Channel  string `json:"spairport_network_channel"` // "6 (2GHz, 20MHz)"
		Signal   string `json:"spairport_signal_noise"`
		Security string `json:"spairport_security_mode"`
	}
	var doc struct {
		Data []struct {
			Interfaces []struct {
				Current *network  `json:"spairport_current_network_information"`
				Others  []network `json:"spairport_airport_other_local_wireless_networks"`
			} `json:"spairport_airport_interfaces"`
		} `json:"SPAirPortDataType"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return Channels{}, err
	}
	channel := func(s string) int {
		n, _ := strconv.Atoi(strings.SplitN(s, " ", 2)[0])
		return n
	}
	current, nets := 0, []Network{}
	for _, d := range doc.Data {
		for _, i := range d.Interfaces {
			if i.Current != nil && current == 0 {
				current = channel(i.Current.Channel)
			}
			for _, o := range i.Others {
				n := Network{
					Channel: channel(o.Channel),
					Wide:    strings.Contains(o.Channel, "40MHz"),
					Open:    strings.HasSuffix(o.Security, "_none"),
					GHz5:    strings.Contains(o.Channel, "5GHz"),
				}
				fmt.Sscanf(o.Signal, "%d dBm", &n.Signal)
				if n.Channel > 0 {
					nets = append(nets, n)
				}
			}
		}
	}
	if current == 0 && len(nets) == 0 {
		return Channels{}, fmt.Errorf("no Wi-Fi information")
	}
	return Analyze(current, nets), nil
}

// Scan implements Scanner with invented networks.
func (Demo) Scan(context.Context) (Channels, error) {
	return Analyze(6, []Network{
		{Channel: 6, Signal: -55}, {Channel: 6, Signal: -70}, {Channel: 3, Wide: true, Signal: -80, Open: true},
		{Channel: 11, Signal: -82}, {Channel: 36, GHz5: true, Signal: -68},
	}), nil
}
