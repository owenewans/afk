package tui

import (
	"math"
	"strings"
)

// The logo is a small braille star. While something is going on it
// bubbles: each cell breathes between dim and accent with its own phase.
var star = []string{
	"⢀⣴⣄ ",
	"⠙⢿⠟⠁",
}

// logoLines renders the logo; with alive it bubbles at tick frame.
func (m Model) logoLines(frame int, alive bool) []string {
	out := make([]string, len(star))
	for y, row := range star {
		var b strings.Builder
		for x, r := range []rune(row) {
			if r == ' ' {
				b.WriteRune(r)
				continue
			}
			c := m.th.Accent
			if alive {
				ph := float64((x*7+y*13)%11) / 11 * 2 * math.Pi // neighbours never move together
				t := 0.5 + 0.5*math.Sin(float64(frame)*0.16+ph)
				c = mix(m.th.Dim, m.th.Accent, 0.25+0.75*t*t)
			}
			b.WriteString(fgc(c).Render(string(r)))
		}
		out[y] = b.String()
	}
	return out
}
