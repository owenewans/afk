package agent

import (
	"fmt"
	"time"
)

// Meter is the live state shown to the user and, as one line, to the model.
type Meter struct {
	Turn     int     `json:"turn"`
	Ctx      int     `json:"ctx"`
	Window   int     `json:"window"`
	CachePct int     `json:"cache_pct"`
	In       int     `json:"in"`
	Out      int     `json:"out"`
	Cost     float64 `json:"cost"`
	Secs     float64 `json:"secs"`
}

func (m Meter) Pct() int {
	if m.Window <= 0 {
		return 0
	}
	return m.Ctx * 100 / m.Window
}

func tok(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1000:
		return fmt.Sprintf("%dk", n/1000)
	}
	return fmt.Sprint(n)
}

// Line is what the model sees after a tool result.
func (m Meter) Line(nudge bool) string {
	s := fmt.Sprintf("[afk] turn %d | context %s/%s %d%% | cache %d%% | in %s out %s | $%.2f | %.1f min",
		m.Turn, tok(m.Ctx), tok(m.Window), m.Pct(), m.CachePct, tok(m.In), tok(m.Out), m.Cost,
		(time.Duration(m.Secs * float64(time.Second))).Minutes())
	if nudge {
		s += " | context is getting full: compact it (afk compact)"
	}
	return s
}
