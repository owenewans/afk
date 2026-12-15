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
)

func (m Model) View() tea.View {
	if m.w == 0 {
		return tea.NewView("")
	}
	if m.conn != connected {
		return m.connView()
	}
	// lists take the whole screen: no input, rules or footer. Only the
	// sessions grid keeps the meter, which shows the hovered session.
	if m.scr == scMenu && m.menu.stage != "apikey" {
		area := m.h
		var tail []string
		if m.menu.kind == "sessions" {
			tail = []string{"", m.meterLine()}
			area -= len(tail)
		}
		block, cur := m.menuBlock()
		lines := strings.Split(padBlock(block), "\n")
		if len(lines) > area { // a long list scrolls with the cursor
			start := min(max(cur-area/2, 0), len(lines)-area)
			lines = lines[start : start+area]
		}
		rows := strings.Split(lipgloss.Place(m.w, area, lipgloss.Center, lipgloss.Center, strings.Join(lines, "\n")), "\n")
		v := tea.NewView(strings.Join(append(rows, tail...), "\n"))
		v.AltScreen = true
		v.WindowTitle = "afk"
		return v
	}

	rule := m.st.accent.Render(strings.Repeat("─", m.w))
	input := m.inputView()
	pal := m.paletteLines()

	// gap, meter, rule, input, rule, footer
	area := max(1, m.h-(1+1+1+lipgloss.Height(input)+1+1+len(pal)))

	var rows []string
	if m.scr == scMenu {
		block, cur := m.menuBlock()
		lines := strings.Split(padBlock(block), "\n")
		if len(lines) > area { // a long list scrolls with the cursor
			start := min(max(cur-area/2, 0), len(lines)-area)
			lines = lines[start : start+area]
		}
		rows = strings.Split(lipgloss.Place(m.w, area, lipgloss.Center, lipgloss.Center, strings.Join(lines, "\n")), "\n")
	} else {
		head := m.header() // pinned: the logo stays on top however far you scroll
		rows = append(head, viewWindow(m.chatLines(), max(1, area-len(head)), m.off)...)
	}
	rows = append(rows, pal...)
	rows = append(rows, "", m.meterLine(), rule, input, rule, m.footerLine())

	v := tea.NewView(strings.Join(rows, "\n"))
	v.AltScreen = true
	v.WindowTitle = "afk"
	return v
}

// connView is the centred "no connection" screen. At first launch it is
// always shown; reconnecting (or auto-attach, see Config) leads to the chat.
func (m Model) connView() tea.View {
	st := m.st
	logo := strings.Join(m.logoLines(m.spin, true), "\n")

	action := lipgloss.NewStyle().Bold(true).Padding(0, 3).
		Foreground(lipgloss.Color("#0a0a0a")).Background(lipgloss.Color(m.th.Accent)).Render("Reconnect")
	if m.conn == connecting {
		action = m.shimmer("Connecting")
	}
	block := lipgloss.JoinVertical(lipgloss.Center, logo, "", st.bold.Render("No connection"), "", action)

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
	mt := m.shownMeter()
	if m.sid == "" && !(m.scr == scMenu && m.menu.kind == "sessions") {
		return " " + st.dim.Render("new session")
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

func (m Model) footerLine() string {
	name := m.info.Model
	if name == "" {
		name = m.pick.model
	}
	if name == "" {
		name = "no model"
	}
	left := m.st.dim.Render("~")
	if m.info.Name != "" {
		left = m.st.dim.Render(m.info.Name)
	}
	right := m.st.dim.Render(name + "  " + m.thinkingNow())
	gap := max(1, m.w-2-lipgloss.Width(left)-lipgloss.Width(right))
	return " " + left + strings.Repeat(" ", gap) + right
}

func (m Model) inputView() string {
	if m.scr == scMenu && m.menu.stage == "" {
		return strings.TrimSuffix(strings.Repeat(" \n", inputMin), "\n")
	}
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

func (m Model) header() []string {
	var out []string
	for _, l := range m.logoLines(m.spin, m.running) {
		out = append(out, " "+l)
	}
	return append(out, "")
}

func (m Model) chatLines() []string {
	st := m.st
	var lines []string
	for i, it := range m.items {
		switch it.kind {
		case kUser:
			lines = append(lines, "")
			w := m.wrap(it.text, 2)
			w[0] = " " + st.accent.Render("›") + " " + st.bold.Render(strings.TrimLeft(w[0], " "))
			for j := 1; j < len(w); j++ {
				w[j] = st.bold.Render(w[j])
			}
			lines = append(lines, w...)

		case kWork:
			lines = append(lines, "")
			if m.running && i == m.workIdx {
				lines = append(lines, " "+m.shimmer("working"))
			} else {
				lines = append(lines, " "+st.dim.Render("worked "+dur(it.secs)))
			}
			if m.expand {
				for _, k := range it.kids {
					lines = append(lines, m.kidLines(k)...)
				}
			}

		case kAssistant:
			lines = append(lines, "")
			md := m.markdown(it.text, m.w-2)
			if m.running && i == len(m.items)-1 {
				lines = append(lines, m.renderMD(md, 12)...)
			} else {
				lines = append(lines, m.renderMD(md, 0)...)
			}

		case kNotice:
			lines = append(lines, "", " "+st.dim.Render(it.text))

		case kError:
			lines = append(lines, "")
			lines = append(lines, styleAll(m.wrap(it.text, 0), st.danger)...)
		}
	}
	return lines
}

func dur(s float64) string {
	if s < 60 {
		return fmt.Sprintf("%.0fs", s)
	}
	return fmt.Sprintf("%dm%02ds", int(s)/60, int(s)%60)
}

// kidLines is one thing the agent did, shown when the work is expanded.
func (m Model) kidLines(k item) []string {
	st := m.st
	switch k.kind {
	case kThinking:
		return styleAll(m.wrap(k.text, 3), st.dim.Italic(true))
	case kNarr:
		return styleAll(m.wrap(k.text, 3), st.dim)
	case kBash:
		out := []string{"   " + st.accent.Render("$") + " " + st.fg.Render(ansi.Truncate(strings.ReplaceAll(k.text, "\n", " "), m.w-8, "…"))}
		const maxOut = 6
		if k.out == nil {
			out = append(out, "     "+m.shimmer("running"))
		}
		for j, l := range k.out {
			if j == maxOut {
				out = append(out, "     "+st.dim.Render(fmt.Sprintf("… %d more", len(k.out)-maxOut)))
				break
			}
			out = append(out, "     "+st.dim.Render(ansi.Truncate(l, m.w-6, "…")))
		}
		return out
	}
	return nil
}

// ---- palette and menus -----------------------------------------------------

func (m Model) paletteLines() []string {
	matches := m.paletteMatches()
	if len(matches) == 0 || m.scr != scChat {
		return nil
	}
	var out []string
	for i, c := range matches {
		name := fmt.Sprintf("%-11s", c.name)
		if i == m.pal {
			out = append(out, " "+m.st.accent.Render("› "+name)+m.st.fg.Render(c.hint))
		} else {
			out = append(out, "   "+m.st.dim.Render(name+c.hint))
		}
	}
	return out
}

// menuBlock is the content of a picker (View centres it) and the line the
// cursor is on, so a long list can scroll.
func (m Model) menuBlock() (string, int) {
	mn, st := m.menu, m.st
	title := st.dim.Render(mn.title)

	switch mn.stage {
	case "apikey":
		return lipgloss.JoinVertical(lipgloss.Left, title, "",
			st.fg.Render("Paste your "+strings.TrimPrefix(mn.target, "api:")+" API key")), 0

	case "oauth":
		w := min(70, m.w-4)
		if mn.url == "" {
			return lipgloss.JoinVertical(lipgloss.Left, title, "", st.dim.Render("starting")), 0
		}
		parts := []string{title, "", st.fg.Render("Link copied, paste it in your browser"), "", lipgloss.NewStyle().Width(w).Render(st.accent.Render(mn.url))}
		if mn.code != "" {
			parts = append(parts, "", st.fg.Render("and enter "), st.accent.Bold(true).Render(mn.code))
		}
		return lipgloss.JoinVertical(lipgloss.Left, parts...), 0

	case "confirm":
		name := strings.TrimPrefix(mn.target, "acc:")
		text := "Signing in to " + name + " with a subscription uses that vendor's own client identity. " +
			"This may violate the provider's terms of service and the account can be suspended."
		prompts := []string{"Type YES to continue", "Type SURE", "Type 100% to sign in"}
		return lipgloss.JoinVertical(lipgloss.Left, title, "",
			lipgloss.NewStyle().Width(min(60, m.w-4)).Render(text), "", st.warn.Render(prompts[mn.confirm])), 0
	}

	lines := []string{title}
	curLine := 0
	for _, row := range m.gridRows() {
		if row.header != "" {
			lines = append(lines, "", st.dim.Render(row.header))
			continue
		}
		lines = append(lines, "")
		var top, bottom []string
		for _, idx := range row.cells {
			if idx == mn.cur {
				curLine = len(lines)
			}
			t, b := m.cell(mn.items[idx], idx == mn.cur)
			top, bottom = append(top, t), append(bottom, b)
		}
		lines = append(lines, strings.Join(top, ""), strings.Join(bottom, ""))
	}
	if mn.note != "" {
		lines = append(lines, "", st.warn.Render(mn.note))
	}
	return strings.Join(lines, "\n"), curLine
}

// cell draws one grid cell: two lines, a thin accent bar marks the selection.
func (m Model) cell(it menuItem, sel bool) (string, string) {
	st := m.st
	bar := " "
	if sel {
		bar = st.accent.Render("▎")
	}
	icon := ""
	if it.icon != "" {
		icon = it.icon + " "
	}
	var name string
	switch {
	case it.busy > 0:
		name = m.shimmer("naming")
	case sel:
		name = st.accent.Bold(true).Render(ansi.Truncate(icon+it.label, m.cellW()-3, "…"))
	default:
		name = st.fg.Render(ansi.Truncate(icon+it.label, m.cellW()-3, "…"))
	}
	indent := ""
	if it.icon != "" {
		indent = "  "
	}
	sub := st.dim.Render(indent + it.hint)
	if m.menu.kind == "theme" {
		t := themeByName(it.id)
		sub = fgc(t.Accent).Render("▆▆ ") + fgc(t.Ok).Render("▆▆ ") + fgc(t.Warn).Render("▆▆ ") + fgc(t.Danger).Render("▆▆")
	}
	pad := func(s string) string {
		return bar + " " + s + strings.Repeat(" ", max(0, m.cellW()-2-lipgloss.Width(s)))
	}
	return pad(name), pad(sub)
}

// padBlock right-pads every line to the widest one, so a block centred as a
// whole keeps its left edge straight.
func padBlock(s string) string {
	lines := strings.Split(s, "\n")
	w := 0
	for _, l := range lines {
		w = max(w, lipgloss.Width(l))
	}
	for i, l := range lines {
		lines[i] = l + strings.Repeat(" ", w-lipgloss.Width(l))
	}
	return strings.Join(lines, "\n")
}
