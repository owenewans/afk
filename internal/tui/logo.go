package tui

import (
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

// The logo is a pixel crescent moon (away from keyboard), two pixel rows per
// text line. A half block is a little taller than wide (cells are about
// 1:2.3), so the moon is drawn wider than tall to look round on screen.
// While something is going on the pixels bubble: each one breathes between
// dim and accent with its own phase.

var moon = []string{
	"...#......",
	".###......",
	"###.......",
	"###.......",
	"###.......",
	"####......",
	"#####.....",
	"##########",
	".########.",
	"...####...",
}

var logoW = len(moon[0])

// logoLines renders the logo; with alive the pixels bubble at tick frame.
func (m Model) logoLines(frame int, alive bool) []string {
	on := func(y, x int) bool { return y < len(moon) && moon[y][x] == '#' }
	colour := func(y, x int) string {
		if !alive {
			return m.th.Accent
		}
		ph := float64((x*7+y*13)%11) / 11 * 2 * math.Pi // neighbours never move together
		t := 0.5 + 0.5*math.Sin(float64(frame)*0.16+ph)
		return mix(m.th.Dim, m.th.Accent, 0.25+0.75*t*t)
	}

	out := make([]string, (len(moon)+1)/2)
	for r := range out {
		var b strings.Builder
		for x := 0; x < logoW; x++ {
			top, bot := on(r*2, x), on(r*2+1, x)
			switch {
			case top && bot:
				b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(colour(r*2, x))).
					Background(lipgloss.Color(colour(r*2+1, x))).Render("▀"))
			case top:
				b.WriteString(fgc(colour(r*2, x)).Render("▀"))
			case bot:
				b.WriteString(fgc(colour(r*2+1, x)).Render("▄"))
			default:
				b.WriteString(" ")
			}
		}
		out[r] = b.String()
	}
	return out
}
