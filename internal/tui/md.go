package tui

import (
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// A small Markdown renderer for model answers: headings, emphasis, inline and
// fenced code, lists, quotes, tables, links and rules. It works on partial
// text too, so a streaming answer is rendered as it arrives. Each source line
// stays a line (chat answers use single newlines on purpose).

type seg struct {
	t string
	s lipgloss.Style
}

type mdLine []seg

var (
	reHeading = regexp.MustCompile(`^\s{0,3}(#{1,6})\s+(.*?)\s*#*\s*$`)
	reRule    = regexp.MustCompile(`^\s{0,3}([-*_])(\s*([-*_])){2,}\s*$`)
	reQuote   = regexp.MustCompile(`^\s{0,3}>\s?(.*)$`)
	reItem    = regexp.MustCompile(`^(\s*)([-*+]|\d{1,9}[.)])\s+(.*)$`)
	reFence   = regexp.MustCompile("^\\s{0,3}(```+|~~~+)\\s*([^`\\s]*)")
	reTSep    = regexp.MustCompile(`^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$`)
)

func (m Model) codeStyle() lipgloss.Style { return fgc(mix(m.th.Fg, m.th.Accent, 0.55)) }

// markdown renders src into lines no wider than width (plus the 1-cell pad).
func (m Model) markdown(src string, width int) []mdLine {
	st := m.st
	width = max(10, width)
	var out []mdLine
	lines := strings.Split(src, "\n")
	fence := ""
	var pics []string // shown after the line that names them
	flushPics := func() {
		for _, p := range pics {
			out = append(out, m.pictureLines(p)...)
		}
		pics = nil
	}
	for i := 0; i < len(lines); i++ {
		flushPics()
		l := lines[i]

		if fence != "" { // inside a fenced block: verbatim
			if strings.HasPrefix(strings.TrimSpace(l), fence) {
				fence = ""
				continue
			}
			code := strings.ReplaceAll(l, "\t", "    ")
			for _, w := range strings.Split(ansi.Hardwrap(code, width-2, true), "\n") {
				out = append(out, mdLine{{"  ", st.fg}, {w, m.codeStyle()}})
			}
			continue
		}
		if f := reFence.FindStringSubmatch(l); f != nil {
			fence = f[1][:3]
			continue
		}
		if pics = imagePaths(l); len(pics) > 0 && strings.TrimSpace(reImage.ReplaceAllString(l, "")) == "" {
			loaded := true
			for _, p := range pics {
				loaded = loaded && m.pics[m.picKey(p)].img != nil
			}
			if loaded { // nothing but pictures, all here: they replace the line
				continue
			}
		}

		switch {
		case strings.TrimSpace(l) == "":
			if len(out) > 0 && len(out[len(out)-1]) > 0 {
				out = append(out, mdLine{})
			}

		case reRule.MatchString(l):
			out = append(out, mdLine{{strings.Repeat("─", min(width, 40)), st.dim}})

		case reHeading.MatchString(l):
			h := reHeading.FindStringSubmatch(l)
			out = append(out, m.wrapSegs(m.inline(h[2], st.accent.Bold(true)), width, nil, nil)...)

		case reQuote.MatchString(l):
			q := reQuote.FindStringSubmatch(l)[1]
			bar := []seg{{"│ ", st.dim}}
			out = append(out, m.wrapSegs(m.inline(q, st.dim.Italic(true)), width, bar, bar)...)

		case reItem.MatchString(l):
			it := reItem.FindStringSubmatch(l)
			ind := strings.Repeat(" ", len(strings.ReplaceAll(it[1], "\t", "  "))/2*2)
			mark := it[2]
			if mark == "*" || mark == "+" {
				mark = "-"
			}
			text := it[3]
			if strings.HasPrefix(text, "[ ] ") || strings.HasPrefix(text, "[x] ") || strings.HasPrefix(text, "[X] ") {
				mark, text = mark+" "+text[:3], text[4:]
			}
			first := []seg{{ind, st.fg}, {mark + " ", st.dim}}
			hang := []seg{{ind + strings.Repeat(" ", ansi.StringWidth(mark)+1), st.fg}}
			out = append(out, m.wrapSegs(m.inline(text, st.fg), width, first, hang)...)

		case strings.Contains(l, "|") && i+1 < len(lines) && reTSep.MatchString(lines[i+1]):
			j := i + 2
			for j < len(lines) && strings.Contains(lines[j], "|") && strings.TrimSpace(lines[j]) != "" {
				j++
			}
			out = append(out, m.table(lines[i], lines[i+2:j], width)...)
			i = j - 1

		default:
			out = append(out, m.wrapSegs(m.inline(l, st.fg), width, nil, nil)...)
		}
	}
	flushPics()
	for len(out) > 0 && len(out[len(out)-1]) == 0 {
		out = out[:len(out)-1]
	}
	return out
}

// table lays the cells out in aligned columns; a table wider than the screen
// falls back to plain lines.
func (m Model) table(head string, body []string, width int) []mdLine {
	split := func(l string) []string {
		l = strings.TrimSpace(l)
		l = strings.TrimPrefix(strings.TrimSuffix(l, "|"), "|")
		cells := strings.Split(l, "|")
		for k := range cells {
			cells[k] = strings.TrimSpace(cells[k])
		}
		return cells
	}
	rows := [][]string{split(head)}
	for _, b := range body {
		rows = append(rows, split(b))
	}
	cols := 0
	for _, r := range rows {
		cols = max(cols, len(r))
	}
	ws := make([]int, cols)
	cells := make([][][]seg, len(rows))
	for ri, r := range rows {
		base := m.st.fg
		if ri == 0 {
			base = m.st.bold
		}
		cells[ri] = make([][]seg, cols)
		for c := 0; c < cols; c++ {
			txt := ""
			if c < len(r) {
				txt = r[c]
			}
			cells[ri][c] = m.inline(txt, base)
			ws[c] = max(ws[c], segsWidth(cells[ri][c]))
		}
	}
	total := 0
	for _, w := range ws {
		total += w + 2
	}
	if total-2 > width {
		var out []mdLine
		for _, r := range append([]string{head}, body...) {
			out = append(out, m.wrapSegs(m.inline(r, m.st.fg), width, nil, nil)...)
		}
		return out
	}
	var out []mdLine
	for ri := range cells {
		var line mdLine
		for c, cell := range cells[ri] {
			line = append(line, cell...)
			if c < cols-1 {
				line = append(line, seg{strings.Repeat(" ", ws[c]-segsWidth(cell)+2), m.st.fg})
			}
		}
		out = append(out, line)
		if ri == 0 {
			out = append(out, mdLine{{strings.Repeat("─", total-2), m.st.dim}})
		}
	}
	return out
}

func segsWidth(ss []seg) int {
	n := 0
	for _, s := range ss {
		n += ansi.StringWidth(s.t)
	}
	return n
}

// inline parses emphasis, code spans and links. Openers count only when the
// matching closer is on the same line, so a lone "*" stays an asterisk.
func (m Model) inline(s string, base lipgloss.Style) []seg {
	var out []seg
	var buf strings.Builder
	var bold, ital, strike bool
	style := func() lipgloss.Style {
		st := base
		if bold {
			st = st.Bold(true)
		}
		if ital {
			st = st.Italic(true)
		}
		if strike {
			st = st.Strikethrough(true)
		}
		return st
	}
	flush := func() {
		if buf.Len() > 0 {
			out = append(out, seg{buf.String(), style()})
			buf.Reset()
		}
	}
	r := []rune(s)
	at := func(i int, d string) bool { return strings.HasPrefix(string(r[i:]), d) }
	space := func(i int) bool { return i < 0 || i >= len(r) || r[i] == ' ' || r[i] == '\t' }
	closes := func(from int, d string) bool { // a closer after from, preceded by a non-space
		rest := string(r[from:])
		for k := strings.Index(rest, d); k >= 0; {
			pos := from + len([]rune(rest[:k]))
			if pos > from && !space(pos-1) {
				return true
			}
			n := strings.Index(rest[k+len(d):], d)
			if n < 0 {
				return false
			}
			k += len(d) + n
		}
		return false
	}
	toggle := func(i int, d string, on *bool) (int, bool) {
		n := len([]rune(d))
		if *on {
			if !space(i - 1) {
				flush()
				*on = false
				return i + n, true
			}
			return i, false
		}
		if !space(i+n) && closes(i+n, d) {
			if d[0] == '_' && i > 0 && !space(i-1) { // snake_case stays as is
				return i, false
			}
			flush()
			*on = true
			return i + n, true
		}
		return i, false
	}

	for i := 0; i < len(r); {
		c := r[i]
		switch {
		case c == '\\' && i+1 < len(r) && strings.ContainsRune("\\`*_~[]()#>-|!", r[i+1]):
			buf.WriteRune(r[i+1])
			i += 2
			continue
		case c == '`':
			n := 1
			for i+n < len(r) && r[i+n] == '`' {
				n++
			}
			ticks := strings.Repeat("`", n)
			if end := strings.Index(string(r[i+n:]), ticks); end >= 0 {
				flush()
				code := string(r[i+n:])[:end]
				out = append(out, seg{strings.TrimSpace(code), m.codeStyle()})
				i += n + len([]rune(code)) + n
				continue
			}
		case c == '!' && i+1 < len(r) && r[i+1] == '[':
			if mm := reLink.FindStringSubmatch(string(r[i+1:])); mm != nil {
				i++ // an image reads as its link
				continue
			}
		case c == '[':
			if mm := reLink.FindStringSubmatch(string(r[i:])); mm != nil {
				flush()
				out = append(out, seg{mm[1], style().Foreground(lipgloss.Color(m.th.Accent)).Underline(true).Hyperlink(mm[2])})
				i += len([]rune(mm[0]))
				continue
			}
		case at(i, "**"):
			if j, ok := toggle(i, "**", &bold); ok {
				i = j
				continue
			}
		case at(i, "__"):
			if j, ok := toggle(i, "__", &bold); ok {
				i = j
				continue
			}
		case at(i, "~~"):
			if j, ok := toggle(i, "~~", &strike); ok {
				i = j
				continue
			}
		case c == '*' || c == '_':
			if j, ok := toggle(i, string(c), &ital); ok {
				i = j
				continue
			}
		}
		buf.WriteRune(c)
		i++
	}
	flush()
	return out
}

var reLink = regexp.MustCompile(`^\[([^\]]+)\]\(([^)\s]+)\)`)

// wrapSegs breaks styled text into lines of at most width cells; first and
// hang prefix the first and the following lines.
func (m Model) wrapSegs(ss []seg, width int, first, hang []seg) []mdLine {
	type word struct {
		parts []seg
		w     int
		space bool
	}
	var words []word
	cur := word{}
	push := func() {
		if len(cur.parts) > 0 {
			words = append(words, cur)
		}
		cur = word{}
	}
	for _, s := range ss {
		for _, ch := range s.t {
			isSpace := ch == ' '
			if isSpace != cur.space && len(cur.parts) > 0 {
				push()
			}
			cur.space = isSpace
			if n := len(cur.parts); n > 0 && sameStyle(cur.parts[n-1].s, s.s) {
				cur.parts[n-1].t += string(ch)
			} else {
				cur.parts = append(cur.parts, seg{string(ch), s.s})
			}
			cur.w += ansi.StringWidth(string(ch))
		}
	}
	push()

	var out []mdLine
	line := mdLine(append([]seg(nil), first...))
	pw := segsWidth(first)
	lw, empty := pw, true
	newLine := func() {
		out = append(out, line)
		line = mdLine(append([]seg(nil), hang...))
		pw = segsWidth(hang)
		lw, empty = pw, true
	}
	for _, w := range words {
		if w.space {
			if !empty {
				line = append(line, w.parts...)
				lw += w.w
			}
			continue
		}
		if !empty && lw+w.w > width {
			// drop trailing spaces before breaking
			for len(line) > 0 && strings.TrimRight(line[len(line)-1].t, " ") == "" && len(line) > len(first) {
				lw -= ansi.StringWidth(line[len(line)-1].t)
				line = line[:len(line)-1]
			}
			newLine()
		}
		if w.w > width-pw { // a word longer than a line is cut
			for _, p := range w.parts {
				for _, ch := range p.t {
					cw := ansi.StringWidth(string(ch))
					if lw+cw > width && !empty {
						newLine()
					}
					line = append(line, seg{string(ch), p.s})
					lw += cw
					empty = false
				}
			}
			continue
		}
		line = append(line, w.parts...)
		lw += w.w
		empty = false
	}
	if !empty || len(out) == 0 {
		out = append(out, line)
	}
	return out
}

func sameStyle(a, b lipgloss.Style) bool { return a.Render("x") == b.Render("x") }

// renderMD turns lines into strings with the chat's 1-cell left pad. When
// fade > 0 the last fade cells fade in, for a streaming answer.
func (m Model) renderMD(lines []mdLine, fade int) []string {
	if fade > 0 {
		seen := 0
		for i := len(lines) - 1; i >= 0 && seen < fade; i-- {
			if isPictureLine(lines[i]) {
				continue
			}
			var rebuilt []seg
			for j := len(lines[i]) - 1; j >= 0; j-- {
				s := lines[i][j]
				rs := []rune(s.t)
				for k := len(rs) - 1; k >= 0; k-- {
					if seen < fade && rs[k] != ' ' {
						t := float64(seen) / float64(fade)
						rebuilt = append(rebuilt, seg{string(rs[k]), s.s.Foreground(lipgloss.Color(mix(m.th.Dim, m.th.Fg, t)))})
						seen++
					} else {
						rebuilt = append(rebuilt, seg{string(rs[k]), s.s})
					}
				}
			}
			for a, b := 0, len(rebuilt)-1; a < b; a, b = a+1, b-1 {
				rebuilt[a], rebuilt[b] = rebuilt[b], rebuilt[a]
			}
			lines[i] = rebuilt
		}
	}
	out := make([]string, len(lines))
	for i, l := range lines {
		if isPictureLine(l) {
			out[i] = l[0].t
			continue
		}
		var b strings.Builder
		b.WriteString(" ")
		for _, s := range l {
			b.WriteString(s.s.Render(s.t))
		}
		out[i] = b.String()
	}
	return out
}
