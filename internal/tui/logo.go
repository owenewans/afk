package tui

import (
	"math"
	"strings"

	"charm.land/lipgloss/v2"
)

// The logo is "AFK" in 3x4 square pixels, two pixel rows per text line, so it
// is only two lines tall (like pi's). While something is going on the pixels
// bubble: each one breathes between dim and accent with its own phase.

var glyphs = [3][4]string{
	{".#.", "#.#", "###", "#.#"}, // A
	{"###", "#..", "##.", "#.."}, // F
	{"#.#", "##.", "#.#", "#.#"}, // K
}

const logoW = 11 // 3 letters of 3 pixels with 1 pixel between them

// logoLines renders the logo; with alive the pixels bubble at tick frame.
func (m Model) logoLines(frame int, alive bool) []string {
	var on [4][logoW]bool
	for i, g := range glyphs {
		for y, row := range g {
			for x, c := range row {
				on[y][i*4+x] = c == '#'
			}
		}
	}
	colour := func(y, x int) string {
		if !alive {
			return m.th.Accent
		}
		// a cheap per-pixel phase so neighbours never move together
		ph := float64((x*7+y*13)%11) / 11 * 2 * math.Pi
		t := 0.5 + 0.5*math.Sin(float64(frame)*0.16+ph)
		return mix(m.th.Dim, m.th.Accent, 0.25+0.75*t*t)
	}

	out := make([]string, 2)
	for r := range out {
		var b strings.Builder
		for x := 0; x < logoW; x++ {
			top, bot := on[r*2][x], on[r*2+1][x]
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
