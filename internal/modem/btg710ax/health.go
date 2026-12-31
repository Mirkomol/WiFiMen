package btg710ax

import (
	"context"
	"errors"
	"regexp"
	"strconv"

	"github.com/Mirkomol/WiFiMen/internal/source"
)

var (
	// The page shows CPU first, then memory.
	gauge  = regexp.MustCompile(`aria-valuenow="(\d+)"`)
	uptime = regexp.MustCompile(`<td[^>]*>(?:<font[^>]*>)?\s*(?:(\d+) days?\s*,\s*)?(\d+) H (\d+) min`)
)

var _ source.HealthReporter = (*Client)(nil)

func parseHealth(page string) (source.Health, error) {
	g := gauge.FindAllStringSubmatch(page, 2)
	up := uptime.FindStringSubmatch(page)
	if len(g) < 2 || up == nil {
		return source.Health{}, errors.New("unexpected status page")
	}
	n := func(s string) int { v, _ := strconv.Atoi(s); return v }
	return source.Health{
		CPU: n(g[0][1]), Memory: n(g[1][1]),
		UptimeSeconds: n(up[1])*86400 + n(up[2])*3600 + n(up[3])*60,
	}, nil
}

// Health returns the modem's load and uptime.
func (c *Client) Health(ctx context.Context) (h source.Health, err error) {
	err = c.session(ctx, func() error {
		body, err := c.page(ctx, "/admin/status.asp")
		if err != nil {
			return err
		}
		h, err = parseHealth(body)
		return err
	})
	return h, err
}
