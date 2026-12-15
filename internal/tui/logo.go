package tui

import "strings"

// The logo is the pixel word "AFK" plus a cursor. Every pixel is a square of
// two block characters. It types itself in once, column by column, and the
// cursor then blinks while the screen has no connection (loop).

var glyphs = map[rune][5]string{
	'A': {".#.", "#.#", "###", "#.#", "#.#"},
	'F': {"###", "#..", "##.", "#..", "#.."},
	'K': {"#.#", "#.#", "##.", "#.#", "#.#"},
}

const (
	logoStart  = 4  // ticks before the first letter
	logoLetter = 9  // ticks between letters
	logoColumn = 3  // ticks per pixel column inside a letter
	logoFade   = 10 // ticks a fresh pixel takes to settle into the accent
	logoCursor = 36 // tick at which the cursor appears
	logoBlink  = 12 // ticks per blink phase
	introTicks = 52 // after this the chat header is static
)

// logoLines renders the logo at animation tick `frame`. With loop the cursor
// blinks; without it the cursor stays on once it has appeared.
func (m Model) logoLines(frame int, loop bool) []string {
	const rows, cols = 5, 15
	var shown [rows][cols]float64
	for i, ch := range "AFK" {
		for y, line := range glyphs[ch] {
			for x, c := range line {
				if c != '#' {
					continue
				}
				at := logoStart + i*logoLetter + x*logoColumn
				if frame >= at {
					shown[y][i*4+x] = min(1, float64(frame-at+1)/logoFade)
				}
			}
		}
	}
	if frame >= logoCursor && (!loop || ((frame-logoCursor)/logoBlink)%2 == 0) {
		for x := 12; x < 15; x++ {
			shown[rows-1][x] = 1
		}
	}

	out := make([]string, rows)
	for y := range out {
		var b strings.Builder
		for x := 0; x < cols; x++ {
			if t := shown[y][x]; t > 0 {
				b.WriteString(fgc(mix(m.th.Fg, m.th.Accent, t)).Render("██"))
			} else {
				b.WriteString("  ")
			}
		}
		out[y] = strings.TrimRight(b.String(), " ")
	}
	return out
}
