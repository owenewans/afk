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
	t   string
	s   lipgloss.Style
	tag uint16
}

const (
	tagNone uint16 = iota
	tagFg
	tagDim
	tagCode
	tagBold
	tagQuoteBase
	tagHeadBase
)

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

func stringWidthFast(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] >= 0x7f {
			return ansi.StringWidth(s)
		}
	}
	return len(s)
}

func hardwrapLineFast(s string, limit int) []string {
	pureASCII := true
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] >= 0x7f {
			pureASCII = false
			break
		}
	}
	if pureASCII {
		if len(s) <= limit {
			return []string{s}
		}
		out := make([]string, 0, (len(s)+limit-1)/limit)
		for len(s) > limit {
			out = append(out, s[:limit])
			s = s[limit:]
		}
		if len(s) > 0 {
			out = append(out, s)
		}
		return out
	}
	return strings.Split(ansi.Hardwrap(s, limit, true), "\n")
}

// markdown renders src into lines no wider than width (plus the 1-cell pad).
func (m Model) markdown(src string, width int) []mdLine {
	st := m.st
	width = max(10, width)
	codeSt := m.codeStyle()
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
			code := l
			if strings.IndexByte(code, '\t') >= 0 {
				code = strings.ReplaceAll(code, "\t", "    ")
			}
			for _, w := range hardwrapLineFast(code, max(1, width-2)) {
				out = append(out, mdLine{{t: "  ", s: st.fg, tag: tagFg}, {t: w, s: codeSt, tag: tagCode}})
			}
			continue
		}

		trimmed := strings.TrimLeft(l, " \t")
		if trimmed == "" {
			if len(out) > 0 && len(out[len(out)-1]) > 0 {
				out = append(out, mdLine{})
			}
			continue
		}

		if (strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")) && len(l)-len(trimmed) <= 3 {
			if f := reFence.FindStringSubmatch(l); f != nil {
				fence = f[1][:3]
				continue
			}
		}
		if strings.Contains(l, "![") {
			if pics = imagePaths(l); len(pics) > 0 && strings.TrimSpace(reImage.ReplaceAllString(l, "")) == "" {
				loaded := true
				for _, p := range pics {
					loaded = loaded && m.pics[m.picKey(p)].img != nil
				}
				if loaded { // nothing but pictures, all here: they replace the line
					continue
				}
			}
		}

		c0 := trimmed[0]
		if len(trimmed) >= 3 && (c0 == '-' || c0 == '*' || c0 == '_') && reRule.MatchString(l) {
			out = append(out, mdLine{{t: strings.Repeat("─", min(width, 40)), s: st.dim, tag: tagDim}})
			continue
		}
		if c0 == '#' {
			if h := reHeading.FindStringSubmatch(l); h != nil {
				out = append(out, m.wrapSegs(m.inlineTagged(h[2], st.accent.Bold(true), tagHeadBase), width, nil, nil)...)
				continue
			}
		}
		if c0 == '>' {
			if q := reQuote.FindStringSubmatch(l); q != nil {
				bar := []seg{{t: "│ ", s: st.dim, tag: tagDim}}
				out = append(out, m.wrapSegs(m.inlineTagged(q[1], st.dim.Italic(true), tagQuoteBase), width, bar, bar)...)
				continue
			}
		}
		if c0 == '-' || c0 == '*' || c0 == '+' || (c0 >= '0' && c0 <= '9') {
			if it := reItem.FindStringSubmatch(l); it != nil {
				ind := strings.Repeat(" ", len(strings.ReplaceAll(it[1], "\t", "  "))/2*2)
				mark := it[2]
				if mark == "*" || mark == "+" {
					mark = "-"
				}
				text := it[3]
				if strings.HasPrefix(text, "[ ] ") || strings.HasPrefix(text, "[x] ") || strings.HasPrefix(text, "[X] ") {
					mark, text = mark+" "+text[:3], text[4:]
				}
				first := []seg{{t: ind, s: st.fg, tag: tagFg}, {t: mark + " ", s: st.dim, tag: tagDim}}
				hang := []seg{{t: ind + strings.Repeat(" ", stringWidthFast(mark)+1), s: st.fg, tag: tagFg}}
				out = append(out, m.wrapSegs(m.inlineTagged(text, st.fg, tagFg), width, first, hang)...)
				continue
			}
		}
		if strings.IndexByte(l, '|') >= 0 && i+1 < len(lines) && strings.IndexByte(lines[i+1], '-') >= 0 && reTSep.MatchString(lines[i+1]) {
			j := i + 2
			for j < len(lines) && strings.IndexByte(lines[j], '|') >= 0 && strings.TrimSpace(lines[j]) != "" {
				j++
			}
			out = append(out, m.table(lines[i], lines[i+2:j], width)...)
			i = j - 1
			continue
		}

		out = append(out, m.wrapSegs(m.inlineTagged(l, st.fg, tagFg), width, nil, nil)...)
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
			baseTag := tagFg
			if ri == 0 {
				baseTag = tagBold
			}
			cells[ri][c] = m.inlineTagged(txt, base, baseTag)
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
			out = append(out, m.wrapSegs(m.inlineTagged(r, m.st.fg, tagFg), width, nil, nil)...)
		}
		return out
	}
	var out []mdLine
	for ri := range cells {
		var line mdLine
		for c, cell := range cells[ri] {
			line = append(line, cell...)
			if c < cols-1 {
				line = append(line, seg{t: strings.Repeat(" ", ws[c]-segsWidth(cell)+2), s: m.st.fg, tag: tagFg})
			}
		}
		out = append(out, line)
		if ri == 0 {
			out = append(out, mdLine{{t: strings.Repeat("─", total-2), s: m.st.dim, tag: tagDim}})
		}
	}
	return out
}

func segsWidth(ss []seg) int {
	n := 0
	for _, s := range ss {
		n += stringWidthFast(s.t)
	}
	return n
}

func parseInlineLink(r []rune, start int) (label, url string, consumed int, ok bool) {
	if start >= len(r) || r[start] != '[' {
		return "", "", 0, false
	}
	closeBr := -1
	for k := start + 1; k < len(r); k++ {
		if r[k] == ']' {
			closeBr = k
			break
		}
		if r[k] == '[' {
			return "", "", 0, false
		}
	}
	if closeBr <= start+1 || closeBr+2 >= len(r) || r[closeBr+1] != '(' {
		return "", "", 0, false
	}
	closePar := -1
	for k := closeBr + 2; k < len(r); k++ {
		if r[k] == ')' {
			closePar = k
			break
		}
		if r[k] == ' ' || r[k] == '\t' || r[k] == '\n' {
			return "", "", 0, false
		}
	}
	if closePar <= closeBr+2 {
		return "", "", 0, false
	}
	return string(r[start+1 : closeBr]), string(r[closeBr+2 : closePar]), closePar - start + 1, true
}

// inline parses emphasis, code spans and links. Openers count only when the
// matching closer is on the same line, so a lone "*" stays an asterisk.
func (m Model) inline(s string, base lipgloss.Style) []seg {
	return m.inlineTagged(s, base, tagNone)
}

func (m Model) inlineTagged(s string, base lipgloss.Style, baseTag uint16) []seg {
	if !strings.ContainsAny(s, "\\`*_~[!") {
		if s == "" {
			return nil
		}
		return []seg{{t: s, s: base, tag: baseTag}}
	}

	var out []seg
	var buf strings.Builder
	var bold, ital, strike bool
	codeSt := m.codeStyle()
	style := func() (lipgloss.Style, uint16) {
		st := base
		var bits uint16
		if bold {
			st = st.Bold(true)
			bits |= 1
		}
		if ital {
			st = st.Italic(true)
			bits |= 2
		}
		if strike {
			st = st.Strikethrough(true)
			bits |= 4
		}
		var tg uint16
		if baseTag != 0 {
			tg = (baseTag << 4) | bits
		}
		return st, tg
	}
	flush := func() {
		if buf.Len() > 0 {
			st, tg := style()
			out = append(out, seg{t: buf.String(), s: st, tag: tg})
			buf.Reset()
		}
	}
	r := []rune(s)
	at2 := func(i int, a, b rune) bool { return i+1 < len(r) && r[i] == a && r[i+1] == b }
	space := func(i int) bool { return i < 0 || i >= len(r) || r[i] == ' ' || r[i] == '\t' }
	closes1 := func(from int, d rune) bool {
		for k := from; k < len(r); k++ {
			if r[k] == d && k > from && !space(k-1) {
				return true
			}
		}
		return false
	}
	closes2 := func(from int, d0, d1 rune) bool {
		for k := from; k+1 < len(r); k++ {
			if r[k] == d0 && r[k+1] == d1 && k > from && !space(k-1) {
				return true
			}
		}
		return false
	}
	toggle1 := func(i int, d rune, on *bool) (int, bool) {
		if *on {
			if !space(i - 1) {
				flush()
				*on = false
				return i + 1, true
			}
			return i, false
		}
		if !space(i+1) && closes1(i+1, d) {
			if d == '_' && i > 0 && !space(i-1) { // snake_case stays as is
				return i, false
			}
			flush()
			*on = true
			return i + 1, true
		}
		return i, false
	}
	toggle2 := func(i int, d0, d1 rune, on *bool) (int, bool) {
		if *on {
			if !space(i - 1) {
				flush()
				*on = false
				return i + 2, true
			}
			return i, false
		}
		if !space(i+2) && closes2(i+2, d0, d1) {
			if d0 == '_' && i > 0 && !space(i-1) {
				return i, false
			}
			flush()
			*on = true
			return i + 2, true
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
			end := -1
			run := 0
			for k := i + n; k < len(r); k++ {
				if r[k] == '`' {
					run++
					if run == n {
						end = k - n + 1
						break
					}
				} else {
					run = 0
				}
			}
			if end >= 0 {
				flush()
				code := string(r[i+n : end])
				out = append(out, seg{t: strings.TrimSpace(code), s: codeSt, tag: tagCode})
				i = end + n
				continue
			}
		case c == '!' && i+1 < len(r) && r[i+1] == '[':
			if _, _, _, ok := parseInlineLink(r, i+1); ok {
				i++ // an image reads as its link
				continue
			}
		case c == '[':
			if label, url, consumed, ok := parseInlineLink(r, i); ok {
				flush()
				st, _ := style()
				out = append(out, seg{t: label, s: st.Foreground(lipgloss.Color(m.th.Accent)).Underline(true).Hyperlink(url)})
				i += consumed
				continue
			}
		case at2(i, '*', '*'):
			if j, ok := toggle2(i, '*', '*', &bold); ok {
				i = j
				continue
			}
		case at2(i, '_', '_'):
			if j, ok := toggle2(i, '_', '_', &bold); ok {
				i = j
				continue
			}
		case at2(i, '~', '~'):
			if j, ok := toggle2(i, '~', '~', &strike); ok {
				i = j
				continue
			}
		case c == '*' || c == '_':
			if j, ok := toggle1(i, c, &ital); ok {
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

// wrapSegs breaks styled text into lines of at most width cells; first and
// hang prefix the first and the following lines.
func (m Model) wrapSegs(ss []seg, width int, first, hang []seg) []mdLine {
	type word struct {
		parts []seg
		w     int
		space bool
	}
	words := make([]word, 0, len(ss)*4+1)
	cur := word{}
	push := func() {
		if len(cur.parts) > 0 {
			words = append(words, cur)
		}
		cur = word{}
	}
	for _, s := range ss {
		rem := s.t
		for len(rem) > 0 {
			isSpace := rem[0] == ' '
			var chunk string
			if isSpace {
				j := 1
				for j < len(rem) && rem[j] == ' ' {
					j++
				}
				chunk, rem = rem[:j], rem[j:]
			} else if j := strings.IndexByte(rem, ' '); j >= 0 {
				chunk, rem = rem[:j], rem[j:]
			} else {
				chunk, rem = rem, ""
			}
			if isSpace != cur.space && len(cur.parts) > 0 {
				push()
			}
			cur.space = isSpace
			cur.parts = append(cur.parts, seg{t: chunk, s: s.s, tag: s.tag})
			if isSpace {
				cur.w += len(chunk)
			} else {
				cur.w += stringWidthFast(chunk)
			}
		}
	}
	push()

	var out []mdLine
	line := mdLine(append([]seg(nil), first...))
	pw := segsWidth(first)
	minSegs := len(first)
	lw, empty := pw, true
	newLine := func() {
		out = append(out, line)
		line = mdLine(append([]seg(nil), hang...))
		pw = segsWidth(hang)
		minSegs = len(hang)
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
			for len(line) > minSegs && strings.TrimRight(line[len(line)-1].t, " ") == "" {
				lw -= len(line[len(line)-1].t)
				line = line[:len(line)-1]
			}
			newLine()
		}
		if w.w > width-pw { // a word longer than a line is cut
			for _, p := range w.parts {
				var chunk strings.Builder
				for _, ch := range p.t {
					cs := string(ch)
					cw := stringWidthFast(cs)
					if lw+cw > width && !empty {
						if chunk.Len() > 0 {
							line = append(line, seg{t: chunk.String(), s: p.s, tag: p.tag})
							chunk.Reset()
						}
						newLine()
					}
					chunk.WriteRune(ch)
					lw += cw
					empty = false
				}
				if chunk.Len() > 0 {
					line = append(line, seg{t: chunk.String(), s: p.s, tag: p.tag})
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
						rebuilt = append(rebuilt, seg{t: string(rs[k]), s: s.s.Foreground(lipgloss.Color(mix(m.th.Dim, m.th.Fg, t)))})
						seen++
					} else {
						rebuilt = append(rebuilt, seg{t: string(rs[k]), s: s.s, tag: s.tag})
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
		b.WriteByte(' ')
		for j := 0; j < len(l); {
			k := j + 1
			if l[j].tag != 0 {
				for k < len(l) && l[k].tag == l[j].tag {
					k++
				}
			}
			if k == j+1 {
				b.WriteString(l[j].s.Render(l[j].t))
			} else {
				var run strings.Builder
				for p := j; p < k; p++ {
					run.WriteString(l[p].t)
				}
				b.WriteString(l[j].s.Render(run.String()))
			}
			j = k
		}
		out[i] = b.String()
	}
	return out
}
