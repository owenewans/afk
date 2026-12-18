package tui

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/owenewans/afk/internal/proto"
)

func (m Model) View() tea.View {
	if m.w == 0 {
		return tea.NewView("")
	}
	if m.conn != connected {
		return m.connView()
	}

	rule := m.st.accent.Render(strings.Repeat("─", m.w))
	pv := m.panelView()
	iv := m.inputView()
	n := max(1, m.h-(1+1+len(pv)+1+lipgloss.Height(iv)+1+1))
	rows := viewWindow(m.chatLines(n+m.off), n, m.off)
	pictures := m.placePictures(rows)
	if len(pictures) > 0 {
		pinRows(rows, m.w)
	}
	rows = append(rows, "", m.meterLine())
	rows = append(rows, pv...)
	rows = append(rows, rule, iv, rule, m.footerLine())

	v := tea.NewView(strings.Join(m.overlayToasts(rows), "\n"))
	v.Images = pictures
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion // the wheel scrolls the chat
	v.ReportFocus = true
	v.WindowTitle = "afk"
	return v
}

// chatHeight is how many chat lines fit above the meter: the rest is gap,
// meter, panel, rule, input, rule and footer.
func (m Model) chatHeight() int {
	return max(1, m.h-(1+1+len(m.panelView())+1+max(1, m.ta.Height())+1+1))
}

// connView is the centred "no connection" screen. At first launch it is
// always shown; reconnecting (or auto-attach, see Config) leads to the chat.
func (m Model) connView() tea.View {
	st := m.st

	action := lipgloss.NewStyle().Bold(true).Padding(0, 3).
		Foreground(lipgloss.Color("#0a0a0a")).Background(lipgloss.Color(m.th.Accent)).Render("Reconnect")
	if m.conn == connecting {
		action = m.shimmer("Connecting")
	}
	block := lipgloss.JoinVertical(lipgloss.Center, st.bold.Render("No connection"), "", action)

	v := tea.NewView(lipgloss.Place(m.w, m.h, lipgloss.Center, lipgloss.Center, block))
	v.AltScreen = true
	v.WindowTitle = "afk"
	return v
}

// viewWindow returns exactly n lines: the last n of lines, shifted up by off.
// Short content sticks to the top.
func viewWindow(lines []string, n, off int) []string {
	if len(lines) <= n {
		return append(lines, make([]string, n-len(lines))...)
	}
	off = min(off, len(lines)-n)
	end := len(lines) - off
	return lines[end-n : end]
}

// ---- colour helpers --------------------------------------------------------

// mix blends two #rrggbb colours; t=0 gives a, t=1 gives b.
func mix(a, b string, t float64) string {
	ch := func(c string, i int) float64 {
		v, _ := strconv.ParseUint(c[1+2*i:3+2*i], 16, 8)
		return float64(v)
	}
	out := "#"
	for i := 0; i < 3; i++ {
		out += fmt.Sprintf("%02x", int(math.Round(ch(a, i)+(ch(b, i)-ch(a, i))*t)))
	}
	return out
}

func fgc(c string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(c)) }

// shimmer renders s with a soft light running through it.
func (m Model) shimmer(s string) string {
	var b strings.Builder
	for i, c := range []rune(s) {
		t := 0.5 + 0.5*math.Sin(float64(m.spin)*0.22-float64(i)*0.6)
		b.WriteString(fgc(mix(m.th.Dim, m.th.Accent, t*t)).Render(string(c)))
	}
	return b.String()
}

// ---- meter, footer, input --------------------------------------------------

func (m Model) meterLine() string {
	st := m.st
	mt, ok := m.shownMeter()
	if !ok {
		return ""
	}
	pctStyle := st.dim
	switch pct := mt.Pct(); {
	case pct >= m.cfg.Context.StopPct:
		pctStyle = st.danger
	case pct >= m.cfg.Context.NudgePct:
		pctStyle = st.warn
	}
	secs := mt.Secs
	if m.running && m.scr == scChat {
		secs += time.Since(m.mtrAt).Seconds()
	}
	d := st.dim.Render
	parts := []string{
		d(fmt.Sprintf("turn %d", mt.Turn)),
		pctStyle.Render(fmt.Sprintf("%d%%", mt.Pct())) + d(fmt.Sprintf(" %s/%s", tok(mt.Ctx), tok(mt.Window))),
		d(fmt.Sprintf("cache %d%%", mt.CachePct)),
		d(fmt.Sprintf("in %s  out %s", tok(mt.In), tok(mt.Out))),
		d(fmt.Sprintf("$%.2f", mt.Cost)),
		d(fmt.Sprintf("%.1fm", secs/60)),
	}
	return " " + ansi.Truncate(strings.Join(parts, d("  ")), m.w-1, "…")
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

// footerLine is the session name on the left and the model on the right,
// coloured by its thinking level.
func (m Model) footerLine() string {
	var left, right string
	if m.info.Name != "" {
		left = m.st.dim.Render(m.info.Name)
	}
	_, name, _ := strings.Cut(m.modelKey(), "/")
	if name == "" {
		right = m.st.dim.Render("no model")
	} else {
		right = m.levelText(m.thinkingNow(), name)
	}
	gap := max(1, m.w-2-lipgloss.Width(left)-lipgloss.Width(right))
	return " " + left + strings.Repeat(" ", gap) + right
}

var levelRank = map[string]int{"off": 0, "minimal": 1, "low": 2, "medium": 3, "high": 4, "xhigh": 5, "max": 6}

// levelText colours s by a thinking level: from dim (off) to accent (high).
// Above high a light runs through it.
func (m Model) levelText(level, s string) string { return m.levelTextFaded(level, s, 0, false) }

// levelTextFaded is levelText pulled towards the background by fade.
func (m Model) levelTextFaded(level, s string, fade float64, bold bool) string {
	paint := func(c, s string) string {
		return lipgloss.NewStyle().Foreground(lipgloss.Color(mix(c, m.th.Bg, fade))).Bold(bold).Render(s)
	}
	r, ok := levelRank[level]
	if !ok {
		return paint(m.th.Fg, s)
	}
	if r <= levelRank["high"] {
		return paint(mix(m.th.Dim, m.th.Accent, []float64{0, .3, .55, .78, 1}[r]), s)
	}
	glow, speed, gap := m.th.Fg, 0.35, 10.0
	if r > levelRank["xhigh"] {
		glow, speed, gap = mix(m.th.Fg, m.th.Warn, .45), 0.55, 4
	}
	rs := []rune(s)
	pos := math.Mod(float64(m.spin)*speed, float64(len(rs))+gap) - gap/2
	var b strings.Builder
	for i, c := range rs {
		d := float64(i) - pos
		b.WriteString(paint(mix(m.th.Accent, glow, math.Exp(-d*d/4)), string(c)))
	}
	return b.String()
}

func (m Model) inputView() string {
	lines := strings.Split(m.ta.View(), "\n")
	for i := range lines {
		lines[i] = " " + lines[i]
	}
	return strings.Join(lines, "\n")
}

// ---- chat ------------------------------------------------------------------

func (m Model) wrap(s string, indent int) []string {
	w := max(10, m.w-2-indent)
	pad := strings.Repeat(" ", indent+1)
	var out []string
	for _, para := range strings.Split(s, "\n") {
		for _, l := range strings.Split(ansi.Wrap(para, w, ""), "\n") {
			out = append(out, pad+l)
		}
	}
	return out
}

func styleAll(lines []string, s lipgloss.Style) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = s.Render(l)
	}
	return out
}

// chatLines renders the chat from the newest item back until it has need
// lines (or the whole chat): long sessions cost no more than a screenful.
func (m Model) chatLines(need int) []string {
	if need <= 0 {
		return nil
	}
	var parts [][]string
	total := 0
	for i := len(m.items) - 1; i >= 0 && total < need; i-- {
		l := m.itemLinesRef(i)
		if rem := need - total; len(l) > rem {
			l = l[len(l)-rem:]
		}
		parts = append(parts, l)
		total += len(l)
	}
	lines := make([]string, 0, total)
	for i := len(parts) - 1; i >= 0; i-- {
		lines = append(lines, parts[i]...)
	}
	return lines
}

func (m Model) itemLines(i int) []string {
	return cloneLines(m.itemLinesRef(i))
}

func (m Model) renderItemLinesUncached(i int) []string {
	st, it := m.st, m.items[i]
	lines := []string{""}
	switch it.kind {
	case kUser:
		// a message just sent slides in from the left and lights up
		t := 1.0
		if i == m.freshIdx && m.fresh > 0 {
			t = 1 - float64(m.fresh)/freshTicks
			t = 1 - (1-t)*(1-t)
		}
		lead := strings.Repeat(" ", int(math.Round((1-t)*4)))
		bar := fgc(mix(m.th.Bg, m.th.Accent, 0.55*t)).Render("▌")
		text := st.bold.Foreground(lipgloss.Color(mix(m.th.Bg, m.th.Fg, t)))
		for _, l := range m.wrap(it.text, 6) {
			lines = append(lines, " "+lead+bar+" "+text.Render(strings.TrimLeft(l, " ")))
		}

	case kWork:
		if m.running && i == m.workIdx {
			lines = append(lines, " "+m.shimmer("working"))
		} else {
			lines = append(lines, " "+st.dim.Render("worked "+dur(it.secs)))
		}
		if m.reveal > 0 {
			lines = append(lines, m.workLines(it, m.reveal)...)
		}

	case kAssistant:
		md := m.markdown(it.text, m.w-2)
		if m.running && i == len(m.items)-1 {
			lines = append(lines, m.renderMD(md, 12)...)
		} else {
			lines = append(lines, m.renderMD(md, 0)...)
		}

	case kNotice:
		lines = append(lines, " "+st.dim.Render(it.text))

	case kError:
		lines = append(lines, styleAll(m.wrap(it.text, 0), st.danger)...)

	default:
		return nil
	}
	return lines
}

func dur(s float64) string {
	if s < 60 {
		return fmt.Sprintf("%.0fs", s)
	}
	return fmt.Sprintf("%dm%02ds", int(s)/60, int(s)%60)
}

// workLines is what the agent did in a turn, at most n lines of it.
func (m Model) workLines(it item, n int) []string {
	var out []string
	for _, k := range it.kids {
		if len(out) >= n {
			break
		}
		out = append(out, m.kidLines(k)...)
	}
	return out[:min(n, len(out))]
}

// kidLineMax is the length of the longest expanded turn.
func (m Model) kidLineMax() int {
	return m.cachedKidLineMax()
}

func (m Model) bashCmdLines(cmd string) []string {
	st := m.st
	wrapped := m.hardwrap(strings.Split(cmd, "\n"), 8)
	out := make([]string, len(wrapped))
	for i, l := range wrapped {
		lead := "     "
		if i == 0 {
			lead = "   " + st.accent.Render("$") + " "
		}
		out[i] = lead + st.fg.Render(l)
	}
	return out
}

// kidLines is one thing the agent did, shown when the work is expanded.
func (m Model) kidLines(k item) []string {
	st := m.st
	switch k.kind {
	case kThinking:
		return styleAll(m.wrap(k.text, 3), st.dim.Italic(true))
	case kNarr:
		return styleAll(m.wrap(k.text, 3), st.dim)
	case kBash: // all of it: the command and its whole output, long lines wrapped
		cmdLines := m.bashCmdLines(k.text)
		if k.out == nil {
			out := make([]string, len(cmdLines)+1)
			copy(out, cmdLines)
			out[len(cmdLines)] = "     " + m.shimmer("running")
			return out
		}
		wrappedOut := m.hardwrap(k.out, 6)
		out := make([]string, len(cmdLines)+len(wrappedOut))
		copy(out, cmdLines)
		for i, l := range wrappedOut {
			out[len(cmdLines)+i] = "     " + st.dim.Render(l)
		}
		return out
	}
	return nil
}

// hardwrap breaks lines that do not fit the screen less margin.
func (m Model) hardwrap(lines []string, margin int) []string {
	limit := max(10, m.w-margin)
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		if strings.IndexByte(l, '\t') >= 0 {
			l = strings.ReplaceAll(l, "\t", "    ")
		}
		out = append(out, hardwrapLineFast(l, limit)...)
	}
	return out
}

// ---- panel: the palette and lists slide up above the input ----------------

// panelLines is what the panel holds: an open list or the command palette.
func (m Model) panelLines() []string {
	if m.scr == scMenu {
		return m.menuLines()
	}
	return m.paletteLines()
}

// panelView is the part of the panel on screen: its top lines while it slides
// up, and the last content while it slides back down.
func (m Model) panelView() []string {
	lines := m.panelLines()
	switch {
	case !animate:
		return lines
	case len(lines) == 0:
		lines = m.ghost
	}
	return lines[:min(m.panelH, len(lines))]
}

// row is one panel line: the label, then its hint. Rows under a header are
// indented below it.
func (m Model) row(label, hint string, indent bool, labelW int) string {
	lead := " "
	if indent {
		lead = "   "
	}
	pad := strings.Repeat(" ", max(0, labelW-lipgloss.Width(label)))
	return ansi.Truncate(lead+label+pad+"  "+hint, m.w, "")
}

func (m Model) paletteLines() []string {
	var out []string
	for i, c := range m.paletteMatches() {
		name := m.st.fg.Render(c.name)
		if i == m.pal {
			name = m.st.accent.Bold(true).Render(c.name)
		}
		out = append(out, m.row(name, m.st.dim.Render(c.hint), false, 10))
	}
	return out
}

// menuLines is the open list (the part around the cursor) or a sign-in step.
func (m Model) menuLines() []string {
	mn, st := m.menu, m.st
	w := max(20, m.w-4)
	text := func(s string, style lipgloss.Style) []string {
		var out []string
		for _, l := range strings.Split(ansi.Wrap(s, min(72, w), ""), "\n") {
			out = append(out, "   "+style.Render(l))
		}
		return out
	}

	switch mn.stage {
	case "apikey":
		return text("Paste your "+m.menuLabel(mn.target)+" API key", st.fg)
	case "oauth":
		if mn.url == "" {
			return []string{"   " + m.shimmer("starting")}
		}
		out := text("Link copied, paste it in your browser", st.fg)
		link := st.accent.Hyperlink(mn.url)
		for _, l := range strings.Split(ansi.Hardwrap(mn.url, w, false), "\n") {
			out = append(out, "   "+link.Render(l))
		}
		if mn.code != "" {
			out = append(out, "   "+st.fg.Render("and enter ")+st.accent.Bold(true).Render(mn.code))
		}
		return out
	case "confirm":
		out := text("Signing in to "+m.menuLabel(mn.target)+" with a subscription uses that vendor's own client identity. "+
			"This may violate the provider's terms of service and the account can be suspended.", st.fg)
		prompts := []string{"Type YES to continue", "Type SURE", "Type 100% to sign in"}
		return append(out, "   "+st.warn.Render(prompts[mn.confirm]))
	}

	vis := m.visible()
	labelW, indent := 0, false
	for _, it := range mn.items {
		indent = indent || it.header
		if !it.header && it.raw == "" {
			labelW = max(labelW, lipgloss.Width(m.itemLabel(it)))
		}
	}
	labelW = min(labelW, max(10, m.w/2))
	n := m.panelMax()
	top := min(mn.top, max(0, len(vis)-n))
	var out []string
	for _, i := range vis[top:min(len(vis), top+n)] {
		out = append(out, m.menuRow(mn.items[i], i == mn.cur, indent, labelW))
	}
	return out
}

func (m Model) itemLabel(it menuItem) string {
	if it.icon != "" {
		return it.icon + " " + it.label
	}
	return it.label
}

func (m Model) menuRow(it menuItem, sel, indent bool, labelW int) string {
	st := m.st
	switch {
	case it.raw != "":
		return it.raw
	case it.header:
		return " " + st.dim.Render(it.label)
	}
	label := ansi.Truncate(m.itemLabel(it), labelW, "…")
	switch {
	case it.busy > 0 && m.menu.kind == "sessions":
		label = m.shimmer("naming")
	case it.busy > 0:
		label = m.shimmer(label)
	case m.menu.kind == "thinking" && sel:
		label = m.levelTextFaded(it.id, label, 0, true)
	case m.menu.kind == "thinking":
		label = m.levelTextFaded(it.id, label, 0.5, false)
	case sel:
		label = st.accent.Bold(true).Render(label)
	case m.menu.kind == "sessions" && it.unseen:
		label = st.bold.Render(label)
	case m.menu.kind == "login" && !it.active:
		label = st.dim.Render(label)
	case m.menu.kind == "login":
		label = st.bold.Render(label)
	default:
		label = st.fg.Render(label)
	}
	hint := st.dim.Render(it.hint)
	if m.menu.kind == "sessions" && it.unseen {
		if rest, ok := strings.CutPrefix(it.hint, "done"); ok {
			hint = st.ok.Render("done") + st.dim.Render(rest)
		}
	}
	if m.menu.kind == "theme" {
		t := themeByName(it.id)
		hint = fgc(t.Accent).Render("▆▆ ") + fgc(t.Ok).Render("▆▆ ") + fgc(t.Warn).Render("▆▆ ") + fgc(t.Danger).Render("▆▆")
	}
	return m.row(label, hint, indent, labelW)
}

// usageItems turns provider limits into ready lines.
func (m Model) usageItems(us []proto.UsageInfo) []menuItem {
	st := m.st
	lw := 0
	for _, u := range us {
		for _, w := range u.Windows {
			lw = max(lw, lipgloss.Width(w.Label))
		}
	}
	var out []menuItem
	for _, u := range us {
		head := " " + st.fg.Render(u.Name)
		if u.Plan != "" {
			head += "  " + st.dim.Render(u.Plan)
		}
		out = append(out, menuItem{raw: head})
		if u.Error != "" {
			out = append(out, menuItem{raw: "   " + st.danger.Render(ansi.Truncate(u.Error, m.w-4, "…"))})
			continue
		}
		for _, w := range u.Windows {
			line := "   " + st.dim.Render(w.Label+strings.Repeat(" ", lw-lipgloss.Width(w.Label)))
			if w.UsedPct >= 0 {
				pct := st.fg
				switch {
				case w.UsedPct >= 90:
					pct = st.danger
				case w.UsedPct >= 70:
					pct = st.warn
				}
				line += "  " + pct.Render(fmt.Sprintf("%3.0f%%", w.UsedPct))
			}
			if w.Limit > 0 {
				used := amount(w.Used, "")
				if w.Unit == "$" {
					used = amount(w.Used, "$")
				}
				line += "  " + st.dim.Render(used+"/"+amount(w.Limit, w.Unit))
			} else if w.Used > 0 || w.UsedPct < 0 {
				line += "  " + st.dim.Render(amount(w.Used, w.Unit))
			}
			if w.Resets > 0 {
				line += "  " + st.dim.Render("resets "+until(w.Resets))
			}
			out = append(out, menuItem{raw: line})
		}
	}
	if len(out) == 0 {
		out = []menuItem{{raw: "   " + st.dim.Render("no subscription signed in")}}
	}
	return out
}

func amount(v float64, unit string) string {
	n := strconv.FormatFloat(v, 'f', -1, 64)
	if v != math.Trunc(v) {
		n = fmt.Sprintf("%.2f", v)
	}
	if unit == "$" {
		return "$" + n
	}
	if unit != "" {
		return n + " " + unit
	}
	return n
}

// ---- notifications ---------------------------------------------------------

// overlayToasts draws notifications over the top right corner; they slide in
// from the edge and slide back out.
func (m Model) overlayToasts(rows []string) []string {
	for i, t := range m.toasts {
		if i >= len(rows) {
			break
		}
		edge := m.st.ok
		if t.bad {
			edge = m.st.danger
		}
		tint := mix(m.th.Bg, m.th.Fg, 0.08)
		s := edge.Background(lipgloss.Color(tint)).Render("▌") +
			m.st.fg.Background(lipgloss.Color(tint)).Render(" "+ansi.Truncate(t.text, m.w-8, "…")+" ")
		vis := lipgloss.Width(s)
		if animate {
			if k := min(t.age, toastLife-1-t.age); k < toastSlide {
				x := float64(k+1) / toastSlide
				vis = int(math.Round(float64(vis) * (1 - (1-x)*(1-x))))
			}
		}
		s = ansi.Truncate(s, vis, "")
		col := max(0, m.w-1-vis)
		left := ansi.Truncate(rows[i], col, "")
		rows[i] = left + strings.Repeat(" ", max(0, col-lipgloss.Width(left))) + s
	}
	return rows
}
