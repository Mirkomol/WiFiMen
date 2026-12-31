package btg710ax

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/Mirkomol/WiFiMen/internal/source"
)

var (
	// Labels depend on the modem's language, so only the order is used.
	numberCell = regexp.MustCompile(`<td[^>]*>\s*(\d+)\s*</td>`)
	clientRow  = regexp.MustCompile(`(?i)<tr>\s*<td>\s*((?:[0-9a-f]{2}:){5}[0-9a-f]{2})\s*</td>\s*<td>\s*(\d+)\s*</td>\s*<td>\s*(\d+)\s*</td>\s*<td>\s*([\d.]+)\s*</td>\s*<td>\s*(\w+)\s*</td>`)
	wlanIndex  = regexp.MustCompile(`name="wlan_idx"\s+value="?(\d)`)
	saveButton = regexp.MustCompile(`id="loginBtn"[^>]*value="([^"]*)"`)
)

func parseTraffic(page string) (source.Traffic, error) {
	m := numberCell.FindAllStringSubmatch(page, 2)
	if len(m) < 2 {
		return source.Traffic{}, errors.New("unexpected statistics page")
	}
	up, err1 := strconv.ParseUint(m[0][1], 10, 64)
	down, err2 := strconv.ParseUint(m[1][1], 10, 64)
	return source.Traffic{UpBytes: up, DownBytes: down}, errors.Join(err1, err2)
}

func parseClients(page string, band source.Band) []source.Client {
	var out []source.Client
	for _, m := range clientRow.FindAllStringSubmatch(page, -1) {
		tx, _ := strconv.ParseUint(m[2], 10, 64)
		rx, _ := strconv.ParseUint(m[3], 10, 64)
		mbps, _ := strconv.ParseFloat(m[4], 64)
		out = append(out, source.Client{
			MAC: strings.ToLower(m[1]), Band: band,
			TxPackets: tx, RxPackets: rx, LinkMbps: mbps,
			PowerSaving: m[5] == "yes",
		})
	}
	return out
}
