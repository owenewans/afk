package tui

import (
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

// The logo is a small pixel star, two pixel rows per text line. While
// something is going on it bubbles: each pixel breathes between dim and
// accent with its own phase.
var star = []string{
	"...#...",
	"...#...",
	"..###..",
	"#######",
	"..###..",
	"...#...",
	"...#...",
}

// logoLines renders the logo; with alive it bubbles at tick frame.
func (m Model) logoLines(frame int, alive bool) []string {
	on := func(y, x int) bool { return y < len(star) && star[y][x] == '#' }
	colour := func(y, x int) string {
		if !alive {
			return m.th.Accent
		}
		ph := float64((x*7+y*13)%11) / 11 * 2 * math.Pi // neighbours never move together
		t := 0.5 + 0.5*math.Sin(float64(frame)*0.16+ph)
		return mix(m.th.Dim, m.th.Accent, 0.25+0.75*t*t)
	}
	out := make([]string, (len(star)+1)/2)
	for r := range out {
		var b strings.Builder
		for x := range len(star[0]) {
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
