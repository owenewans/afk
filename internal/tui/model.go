// Package tui is the afk terminal client. It holds no agent logic: it shows
// what afkd reports and sends what the user types.
package tui

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"github.com/owenewans/afk/internal/agent"
	"github.com/owenewans/afk/internal/client"
	"github.com/owenewans/afk/internal/config"
	"github.com/owenewans/afk/internal/proto"
	"github.com/owenewans/afk/internal/rpc"
)

type Options struct {
	Paths  config.Paths
	Config config.Config
}

type screen int

const (
	scChat screen = iota
	scMenu
)

type connState int

const (
	disconnected connState = iota
	connecting
	connected
)

const (
	inputMin   = 1 // the field grows with the text up to inputMax, then scrolls
	inputMax   = 8
	tickEvery  = 40 * time.Millisecond
	namingMax  = 1500 // ticks (~60s) before a naming spinner gives up
	toastLife  = 90   // ticks (~3.6s) a notification stays
	toastSlide = 6    // ticks a notification takes to slide in or out
	revealAll  = 1 << 30
	freshTicks = 9 // ticks a sent message takes to appear
)

// animate is off in tests, which look at final frames.
var animate = true

// messages
type (
	tickMsg time.Time
	connMsg struct {
		cl  *rpc.Client
		err error
	}
	notifMsg struct {
		cl   *rpc.Client
		list []rpc.Msg
	}
	closedMsg   struct{ cl *rpc.Client }
	sessionsMsg []proto.SessionInfo
	modelsMsg   []proto.ProviderModels
	usageMsg    struct {
		list []proto.UsageInfo
		err  error
	}
	authMsg  []proto.AuthProvider
	oauthMsg struct {
		login string
		res   proto.OAuthStartResult
		err   error
	}
	attachedMsg struct {
		res proto.AttachResult
		err error
	}
	sentMsg struct {
		info   *proto.SessionInfo
		attach *proto.AttachResult
		err    error
	}
	noteMsg struct {
		text  string
		isErr bool
	}
)

type menuState struct {
	kind  string // login | model | thinking | theme | sessions | usage
	cmd   string // the command that opened it: the input reads "cmd filter"
	items []menuItem
	cur   int // -1 when nothing matches the filter
	top   int // first shown line of a long list
	// login sub-flow
	stage   string // "" | apikey | confirm | oauth
	url     string // oauth: where to sign in
	code    string // oauth: device code to enter there
	target  string
	confirm int
}

type toast struct {
	text string
	bad  bool
	age  int // ticks
}

type Model struct {
	paths config.Paths
	cfg   config.Config
	th    Theme
	st    styles

	w, h int
	ta   textarea.Model

	pasted []string // uploaded pictures; [image n] in the text is pasted[n-1]

	items  []item
	expand bool // show what the agent does instead of just "working"
	reveal int  // work lines shown per turn: grows to revealAll when expanding, shrinks to 0
	off    int  // lines scrolled up from the bottom

	scr    screen
	menu   menuState
	pal    int      // palette cursor
	panelH int      // panel lines on screen; follows the content, animated
	ghost  []string // the last panel content, shown while it slides away
	toasts []toast

	// daemon connection
	conn     connState
	connWait int
	cl       *rpc.Client
	ticking  bool
	spin     int

	// the session on screen
	sid     string
	early   []proto.EventNote
	info    proto.SessionInfo
	pick    struct{ provider, model string } // chosen before a session exists
	running bool
	workIdx int
	mtr     agent.Meter
	mtrAt   time.Time

	sessions []proto.SessionInfo
	efforts  map[string][]string // "provider/model" -> thinking levels

	pics         map[string]picture // see images.go
	picRev       int
	rc           *renderCache
	focused      bool
	cellW, cellH int // a cell in pixels, once the terminal told
	freshIdx     int // the message that is appearing
	fresh        int // ticks it still takes
}

func New(o Options) Model {
	ta := textarea.New()
	ta.Prompt = ""
	ta.ShowLineNumbers = false
	ta.SetVirtualCursor(true)
	ta.SetHeight(inputMin)
	ta.Focus()
	s := textarea.DefaultStyles(true)
	s.Focused.CursorLine = s.Focused.Base
	s.Focused.Text = s.Focused.Base
	s.Blurred = s.Focused
	ta.SetStyles(s)

	th := themeByName(o.Config.Theme)
	m := Model{
		paths: o.Paths, cfg: o.Config, th: th, st: newStyles(th), ta: ta,
		workIdx: -1, efforts: map[string][]string{}, pics: map[string]picture{},
		rc: newRenderCache(), focused: true,
	}
	if o.Config.AutoAttach {
		m.conn = connecting
	}
	return m
}

func (m Model) Init() tea.Cmd {
	if m.conn == connecting {
		return tea.Batch(textarea.Blink, tea.RequestImageSupport, m.connectCmd())
	}
	return tea.Batch(textarea.Blink, tea.RequestImageSupport)
}

// remember stores a choice in config.toml so the next launch starts with it.
func (m Model) remember(key, value string) tea.Cmd {
	paths := m.paths
	return func() tea.Msg { _ = config.Set(paths, key, value); return nil }
}

func tick() tea.Cmd {
	return tea.Tick(tickEvery, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// ---- commands (anything that talks to afkd runs here, off the UI loop) ---------

func (m Model) connectCmd() tea.Cmd {
	paths, auto := m.paths, m.cfg.AutoAttach
	return func() tea.Msg {
		cl, err := client.Connect(paths, auto)
		return connMsg{cl, err}
	}
}

func listen(cl *rpc.Client) tea.Cmd {
	return func() tea.Msg {
		ch := cl.Notifications()
		select {
		case first := <-ch:
			list := []rpc.Msg{first}
			for len(list) < 128 {
				select {
				case n := <-ch:
					list = append(list, n)
				default:
					return notifMsg{cl: cl, list: list}
				}
			}
			return notifMsg{cl: cl, list: list}
		case <-cl.Closed():
			return closedMsg{cl}
		}
	}
}

func call[T any](cl *rpc.Client, method string, params any, wrap func(T) tea.Msg) tea.Cmd {
	return func() tea.Msg {
		var out T
		if err := cl.Call(context.Background(), method, params, &out); err != nil {
			return noteMsg{err.Error(), true}
		}
		return wrap(out)
	}
}

func fire(cl *rpc.Client, method string, params any) tea.Cmd {
	return func() tea.Msg {
		if err := cl.Call(context.Background(), method, params, nil); err != nil {
			return noteMsg{err.Error(), true}
		}
		return nil
	}
}

func (m Model) sendCmd(text string, files ...string) tea.Cmd {
	cl, sid, pick, think := m.cl, m.sid, m.pick, m.cfg.Thinking
	if pick.model == "" { // nothing chosen in this run: use the remembered model
		pick.provider, pick.model, _ = strings.Cut(m.cfg.Model, "/")
	}
	return func() tea.Msg {
		ctx := context.Background()
		var out sentMsg
		id := sid
		if id == "" { // the first message creates the session
			var info proto.SessionInfo
			if err := cl.Call(ctx, proto.MSessionNew, proto.NewParams{Provider: pick.provider, Model: pick.model}, &info); err != nil {
				out.err = err
				return out
			}
			var res proto.AttachResult
			if err := cl.Call(ctx, proto.MSessionAttach, proto.IDParams{ID: info.ID}, &res); err != nil {
				out.err = err
				return out
			}
			out.info, out.attach, id = &info, &res, info.ID
			if think != "" && think != info.Thinking {
				if cl.Call(ctx, proto.MSetThinking, proto.ThinkingParams{ID: id, Level: think}, nil) == nil {
					info.Thinking = think
				}
			}
		}
		out.err = cl.Call(ctx, proto.MSend, proto.SendParams{ID: id, Text: text, Files: files}, nil)
		return out
	}
}

// ---- update ----------------------------------------------------------------

func (m Model) needsTick() bool {
	if m.ticking {
		return false
	}
	if m.conn != connected || m.running || len(m.toasts) > 0 {
		return true // "Connecting" and "working" shimmer
	}
	if levelRank[m.thinkingNow()] > levelRank["high"] || m.scr == scMenu && m.menu.kind == "thinking" {
		return true // the model name shines
	}
	if animate {
		if m.panelH != len(m.panelLines()) || m.revealing() || m.fresh > 0 {
			return true
		}
	}
	if m.scr == scMenu {
		for _, it := range m.menu.items {
			if it.busy > 0 {
				return true
			}
		}
	}
	return false
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m, cmd := m.update(msg)
	switch msg.(type) {
	case attachedMsg, sentMsg:
		var load tea.Cmd
		m, load = m.loadPictures(true)
		cmd = tea.Batch(cmd, load)
	case notifMsg:
		var load tea.Cmd
		m, load = m.loadPictures(!m.running)
		cmd = tea.Batch(cmd, load)
	}
	if m.focused && m.cl != nil && m.sid != "" && !m.running && m.info.Unseen {
		m.info.Unseen = false
		m.sessions = slices.Clone(m.sessions)
		for i := range m.sessions {
			if m.sessions[i].ID == m.sid {
				m.sessions[i].Unseen = false
			}
		}
		cmd = tea.Batch(cmd, fire(m.cl, proto.MSeen, proto.IDParams{ID: m.sid}))
	}
	if lines := m.panelLines(); len(lines) > 0 {
		m.ghost = lines
	}
	if m.needsTick() {
		m.ticking = true
		cmd = tea.Batch(cmd, tick())
	}
	return m, cmd
}

func (m Model) update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		m.ta.SetWidth(max(10, m.w-2))
		return m, nil

	case tea.FocusMsg:
		m.focused = true
		return m, nil

	case tea.BlurMsg:
		m.focused = false
		return m, nil

	case tickMsg:
		m.ticking = false
		m.spin++
		if m.conn == connecting {
			m.connWait++
		}
		m = m.tickBusy().tickPanel().tickReveal().tickToasts()
		m.fresh = max(0, m.fresh-1)
		return m, nil

	case tea.ImageSupportMsg:
		m.cellW, m.cellH = msg.CellWidth, msg.CellHeight
		return m, nil

	case pictureMsg:
		m.pics[msg.key] = picture{img: msg.img, failed: msg.img == nil}
		m.picRev++
		return m, nil

	case connMsg:
		if msg.err != nil || msg.cl == nil {
			m.conn = disconnected
			return m, nil
		}
		m.cl, m.conn = msg.cl, connected
		cmds := []tea.Cmd{listen(msg.cl)}
		if m.sid != "" { // reconnecting: pick the session up again
			cmds = append(cmds, call(msg.cl, proto.MSessionAttach, proto.IDParams{ID: m.sid},
				func(r proto.AttachResult) tea.Msg { return attachedMsg{res: r} }))
		}
		return m, tea.Batch(cmds...)

	case closedMsg:
		if msg.cl == m.cl {
			m.conn, m.cl, m.running = disconnected, nil, false
		}
		return m, nil

	case notifMsg:
		if msg.cl != m.cl {
			return m, nil
		}
		for _, n := range msg.list {
			m = m.onNotification(n)
		}
		return m, listen(msg.cl)

	case sessionsMsg:
		m.sessions = msg
		if m.waiting("/sessions") {
			m = m.openMenu("sessions", "/sessions", m.sessionItems(), m.sid)
		}
		return m, nil

	case modelsMsg:
		if m.waiting("/model") {
			m = m.openModelMenu(msg)
		}
		return m, nil

	case authMsg:
		if m.waiting("/login") {
			m = m.openLoginMenu(msg)
		}
		return m, nil

	case usageMsg:
		if m.scr != scMenu || m.menu.kind != "usage" {
			return m, nil
		}
		if msg.err != nil {
			m.ta.Reset()
			m.fitInput()
			m.notify(msg.err.Error(), true)
			return m.closeMenu()
		}
		m.menu.items, m.menu.top = m.usageItems(msg.list), 0
		return m, nil

	case attachedMsg:
		if msg.err == nil {
			m = m.loadSession(msg.res)
		}
		return m, nil

	case sentMsg:
		if msg.err != nil {
			text := msg.err.Error()
			if strings.Contains(text, "no model chosen") {
				text += " (/login, then /model)"
			}
			m.items = append(m.items, item{kind: kError, text: text})
			return m, nil
		}
		if msg.info != nil {
			m.sid, m.info = msg.info.ID, *msg.info
			m.items = itemsFromMessages(msg.attach.Messages)
			m.workIdx = lastWork(m.items)
			m.mtr, m.mtrAt = msg.info.Meter, time.Now()
			early := m.early
			m.early = nil
			for _, en := range early {
				if en.Session == m.sid && en.Event.Type != "resync" {
					m = m.applyEvent(en.Event)
				}
			}
		}
		return m, nil

	case oauthMsg:
		if m.scr != scMenu || m.menu.stage != "oauth" || strings.TrimPrefix(m.menu.target, "acc:") != msg.login {
			return m, nil // cancelled meanwhile
		}
		if msg.err != nil {
			m.menu.stage = ""
			m.ta.SetValue(m.menu.cmd + " ")
			m.notify(msg.err.Error(), true)
			return m, nil
		}
		m.menu.url, m.menu.code = msg.res.URL, msg.res.Code
		return m, copyCmd(msg.res.URL) // nobody can click a wrapped link: it is already on the clipboard

	case noteMsg:
		m.notify(msg.text, msg.isErr)
		return m, nil

	case pastedMsg:
		m.pasted = append(m.pasted, msg.path)
		m.ta.InsertString(imageTag(len(m.pasted)) + " ")
		m.fitInput()
		return m, nil

	case tea.KeyPressMsg:
		m.focused = true
		return m.onKey(msg)

	case tea.MouseWheelMsg:
		if m.conn != connected {
			return m, nil
		}
		d := 3
		if msg.Button == tea.MouseWheelDown {
			d = -3
		}
		if m.scr == scMenu { // over a list the wheel moves through it
			return m.move(-d / 3).previewTheme(), nil
		}
		return m.scroll(d), nil
	}

	var cmd tea.Cmd
	m.ta, cmd = m.ta.Update(msg)
	return m, cmd
}

func (m Model) onNotification(n rpc.Msg) Model {
	switch n.Method {
	case proto.NEvent:
		var en proto.EventNote
		if json.Unmarshal(n.Params, &en) != nil {
			return m
		}
		if m.sid == "" {
			if len(m.early) < 256 {
				m.early = append(m.early, en)
			}
			return m
		}
		if en.Session != m.sid {
			return m
		}
		if en.Event.Type == "resync" && m.cl != nil {
			return m // the next attach reloads; a resync only happens after a drop
		}
		return m.applyEvent(en.Event)

	case proto.NOAuth:
		var d proto.OAuthDone
		if json.Unmarshal(n.Params, &d) != nil || m.scr != scMenu || m.menu.stage != "oauth" || strings.TrimPrefix(m.menu.target, "acc:") != d.Provider {
			return m
		}
		name := m.menuLabel(m.menu.target)
		m.ta.Reset()
		m.fitInput()
		m, _ = m.closeMenu()
		if d.Error != "" {
			m.notify("Sign-in to "+name+" failed: "+d.Error, true)
		} else {
			m.notify("Signed in to "+name, false)
		}
		return m

	case proto.NChanged:
		var si proto.SessionInfo
		if json.Unmarshal(n.Params, &si) != nil {
			return m
		}
		if si.ID == m.sid {
			m.info.Name, m.info.Icon, m.info.Pinned, m.info.Unseen = si.Name, si.Icon, si.Pinned, si.Unseen
		}
		known := false
		for i := range m.sessions {
			if m.sessions[i].ID == si.ID {
				m.sessions[i], known = si, true
			}
		}
		if !known {
			m.sessions = append(slices.Clone(m.sessions), si)
		}
		proto.SortSessions(m.sessions)
		if m.scr == scMenu && m.menu.kind == "sessions" {
			m = m.refreshSessionMenu()
		}
	}
	return m
}

func (m Model) loadSession(res proto.AttachResult) Model {
	clear(m.pics)
	m.picRev++
	m.fresh = 0
	m.early = nil
	m.sid, m.info = res.Info.ID, res.Info
	m.items = itemsFromMessages(res.Messages)
	m.workIdx = lastWork(m.items)
	m.running = res.Info.Running
	m.mtr, m.mtrAt = res.Info.Meter, time.Now()
	m.off = 0
	return m
}

// tickBusy advances shimmering menu rows and gives up on stale ones.
func (m Model) tickBusy() Model {
	if m.scr != scMenu {
		return m
	}
	items := slices.Clone(m.menu.items)
	for i := range items {
		if items[i].busy > 0 {
			items[i].busy--
		}
	}
	m.menu.items = items
	return m
}

// tickPanel moves the panel height a step towards its content: it slides up
// when a list opens and back down when it closes.
func (m Model) tickPanel() Model {
	if m.panelH = approach(m.panelH, len(m.panelLines())); m.panelH == 0 {
		m.ghost = nil
	}
	return m
}

// approach eases cur towards target: big steps first, then small ones.
func approach(cur, target int) int {
	d := target - cur
	step := int(math.Ceil(math.Abs(float64(d)) * 0.3))
	if d < 0 {
		return cur - step
	}
	return cur + step
}

func (m Model) revealing() bool {
	return m.expand && m.reveal != revealAll || !m.expand && m.reveal > 0
}

// tickReveal unrolls (or rolls up) the work lines of every turn.
func (m Model) tickReveal() Model {
	if !m.revealing() {
		return m
	}
	full := m.kidLineMax()
	step := max(1, full/7)
	if m.expand {
		if m.reveal += step; m.reveal >= full {
			m.reveal = revealAll
		}
	} else {
		m.reveal = max(0, min(m.reveal, full)-step)
	}
	return m
}

func (m Model) toggleExpand() Model {
	m.expand = !m.expand
	if !animate {
		m.reveal = 0
		if m.expand {
			m.reveal = revealAll
		}
	}
	return m
}

func (m Model) tickToasts() Model {
	var keep []toast
	for _, t := range m.toasts {
		if t.age++; t.age < toastLife {
			keep = append(keep, t)
		}
	}
	m.toasts = keep
	return m
}

// notify shows a short notification in the top right corner.
func (m *Model) notify(text string, bad bool) {
	m.toasts = append(m.toasts, toast{text: text, bad: bad})
	if len(m.toasts) > 3 {
		m.toasts = m.toasts[len(m.toasts)-3:]
	}
}

// ---- keys ------------------------------------------------------------------

func (m Model) onKey(k tea.KeyPressMsg) (Model, tea.Cmd) {
	key := k.String()

	if m.conn != connected {
		switch key {
		case "enter", "space":
			if m.conn == disconnected {
				m.conn, m.connWait = connecting, 0
				return m, m.connectCmd()
			}
		case "ctrl+c", "ctrl+d":
			return m, tea.Quit
		}
		return m, nil
	}

	switch key {
	case "ctrl+d":
		if m.ta.Value() == "" {
			return m, tea.Quit
		}
	case "ctrl+c":
		if m.ta.Value() != "" {
			m.ta.Reset()
			m.pasted = nil
			m.fitInput()
			if m.scr == scMenu {
				return m.closeMenu()
			}
			return m, nil
		}
		return m, tea.Quit // the session lives in afkd, so leaving is harmless
	}

	if m.scr == scMenu {
		return m.onMenuKey(key, k)
	}

	// palette is open while the input is a bare "/word"
	if matches := m.paletteMatches(); len(matches) > 0 {
		switch key {
		case "up":
			m.pal = (m.pal - 1 + len(matches)) % len(matches)
			return m, nil
		case "down":
			m.pal = (m.pal + 1) % len(matches)
			return m, nil
		case "tab":
			m.ta.SetValue(matches[m.pal].name)
			return m, nil
		case "enter":
			return m.runCommand(matches[m.pal].name, "")
		case "esc":
			m.ta.Reset()
			return m, nil
		}
	}

	switch key {
	case "enter":
		text := strings.TrimSpace(m.ta.Value())
		if strings.HasPrefix(text, "/") {
			name, arg, _ := strings.Cut(text, " ")
			return m.runCommand(name, strings.TrimSpace(arg))
		}
		if text == "" || m.running {
			return m, nil
		}
		m.ta.Reset()
		m.fitInput()
		return m.submit(text)
	case "ctrl+enter", "alt+enter", "shift+enter", "ctrl+j":
		m.ta.InsertString("\n")
		m.fitInput()
		return m, nil
	case "ctrl+v":
		return m, pasteCmd(m.cl)
	case "tab":
		return m.toggleExpand(), nil
	case "esc":
		if m.running && m.sid != "" {
			return m, fire(m.cl, proto.MInterrupt, proto.IDParams{ID: m.sid})
		}
		return m, nil
	case "pgup":
		return m.scroll(max(1, m.h/2)), nil
	case "pgdown":
		return m.scroll(-max(1, m.h/2)), nil
	}

	var cmd tea.Cmd
	m.ta, cmd = m.ta.Update(k)
	m.fitInput()
	m.pal = 0
	return m, cmd
}

// scroll moves the chat by d lines (up when positive), no further than its
// first line.
func (m Model) scroll(d int) Model {
	n := m.chatHeight()
	top := max(0, len(m.chatLines(m.off+d+n))-n)
	m.off = min(max(m.off+d, 0), top)
	return m
}

func (m *Model) fitInput() {
	m.ta.SetHeight(min(inputMax, max(inputMin, m.ta.LineCount())))
}

func (m Model) paletteMatches() []command {
	v := m.ta.Value()
	if !strings.HasPrefix(v, "/") || strings.ContainsAny(v, " \n") {
		return nil
	}
	var out []command
	for _, c := range commands {
		if strings.HasPrefix(c.name, v) {
			out = append(out, c)
		}
	}
	return out
}

func (m Model) submit(text string) (Model, tea.Cmd) {
	m.off = 0
	var files []string
	for i, path := range m.pasted {
		if strings.Contains(text, imageTag(i+1)) {
			files = append(files, path)
		}
	}
	m.pasted = nil
	return m, m.sendCmd(text, files...)
}

// runCommand runs a slash command. A command with a list keeps "/name " in the
// input: what is typed after it filters the list.
func (m Model) runCommand(name, arg string) (Model, tea.Cmd) {
	m.ta.Reset()
	keep := func() {
		m.ta.SetValue(name + " " + arg)
		m.fitInput()
	}
	m.fitInput()
	switch name {
	case "/login":
		keep()
		return m, call(m.cl, proto.MAuthList, nil, func(v []proto.AuthProvider) tea.Msg { return authMsg(v) })
	case "/model":
		keep()
		return m, call(m.cl, proto.MModels, nil, func(v []proto.ProviderModels) tea.Msg { return modelsMsg(v) })
	case "/sessions":
		keep()
		return m, call(m.cl, proto.MSessionList, nil, func(v []proto.SessionInfo) tea.Msg { return sessionsMsg(v) })
	case "/usage":
		keep()
		m = m.openMenu("usage", name, []menuItem{{label: "fetching", busy: namingMax}}, "")
		cl := m.cl
		return m, func() tea.Msg {
			var out usageMsg
			out.err = cl.Call(context.Background(), proto.MUsage, nil, &out.list)
			return out
		}
	case "/theme":
		keep()
		m = m.openMenu("theme", name, themeMenu(), m.th.Name)
	case "/thinking":
		keep()
		m = m.openMenu("thinking", name, m.thinkingItems(), m.thinkingNow())
	case "/compact":
		if m.sid == "" || m.running {
			return m, nil
		}
		return m, m.sendCmd(compactAsk)
	case "/clear":
		m.items, m.workIdx = nil, -1
	default:
		m.notify("Unknown command "+name, true)
	}
	return m, nil
}

// waiting is true while the input still asks for the list a command fetches.
func (m Model) waiting(cmd string) bool {
	return m.scr != scMenu && strings.HasPrefix(m.ta.Value(), cmd+" ")
}

func (m Model) thinkingNow() string {
	if m.info.Thinking != "" {
		return m.info.Thinking
	}
	return m.cfg.Thinking
}

func (m Model) modelKey() string {
	if m.info.Provider != "" {
		return m.info.Provider + "/" + m.info.Model
	}
	if m.pick.model != "" {
		return m.pick.provider + "/" + m.pick.model
	}
	return m.cfg.Model
}

func (m Model) thinkingItems() []menuItem {
	levels := defaultLevels
	if e, ok := m.efforts[m.modelKey()]; ok && len(e) > 0 {
		levels = append([]string{"off"}, e...)
	}
	return plainMenu(levels...)
}

// ---- menus -----------------------------------------------------------------

// openMenu shows a list in the panel, with the cursor on sel when it is there.
func (m Model) openMenu(kind, cmd string, items []menuItem, sel string) Model {
	m.menu = menuState{kind: kind, cmd: cmd, items: items, cur: -1}
	m.scr = scMenu
	vis := m.selectable()
	if len(vis) > 0 {
		m.menu.cur = vis[0]
	}
	for _, i := range vis {
		if items[i].id == sel && sel != "" {
			m.menu.cur = i
		}
	}
	return m.keepInView()
}

// closeMenu hides the panel; its ghost slides away on the next ticks.
func (m Model) closeMenu() (Model, tea.Cmd) {
	var cmd tea.Cmd
	if m.menu.kind == "theme" { // leaving a theme preview restores nothing: the preview is the choice
		m.cfg.Theme = m.th.Name
		cmd = m.remember("theme", m.th.Name)
	}
	m.scr, m.menu = scChat, menuState{}
	return m, cmd
}

func (m Model) filter() []string {
	return strings.Fields(strings.ToLower(strings.TrimPrefix(m.ta.Value(), m.menu.cmd)))
}

// visible lists the rows the filter lets through; a header shows when any row
// under it does.
func (m Model) visible() []int {
	words := m.filter()
	var out []int
	hdr, shown := -1, false
	for i, it := range m.menu.items {
		if it.header {
			hdr, shown = i, false
			continue
		}
		hay := strings.ToLower(it.label + " " + it.id)
		if hdr >= 0 {
			hay += " " + strings.ToLower(m.menu.items[hdr].label)
		}
		ok := it.raw != "" || m.menu.stage != ""
		if !ok {
			ok = true
			for _, w := range words {
				ok = ok && strings.Contains(hay, w)
			}
		}
		if !ok {
			continue
		}
		if hdr >= 0 && !shown {
			out, shown = append(out, hdr), true
		}
		out = append(out, i)
	}
	return out
}

// selectable are the visible rows the cursor can stand on.
func (m Model) selectable() []int {
	if m.menu.kind == "usage" {
		return nil
	}
	var out []int
	for _, i := range m.visible() {
		if it := m.menu.items[i]; !it.header && it.raw == "" {
			out = append(out, i)
		}
	}
	return out
}

func (m Model) panelMax() int { return max(3, min(14, m.h/2-3)) }

// keepInView scrolls a long list so the cursor (and its header) is shown.
func (m Model) keepInView() Model {
	vis, n := m.visible(), m.panelMax()
	t := m.menu.top
	if pos := slices.Index(vis, m.menu.cur); pos >= 0 {
		if pos > 0 && m.menu.items[vis[pos-1]].header {
			pos-- // the header comes along
		}
		t = min(t, pos)
		if end := slices.Index(vis, m.menu.cur); end >= t+n {
			t = end - n + 1
		}
	}
	m.menu.top = min(max(t, 0), max(0, len(vis)-n))
	return m
}

func (m Model) move(d int) Model {
	if m.menu.kind == "usage" { // nothing to pick: the arrows scroll
		m.menu.top = min(max(m.menu.top+d, 0), max(0, len(m.visible())-m.panelMax()))
		return m
	}
	sel := m.selectable()
	if len(sel) == 0 {
		return m
	}
	i := slices.Index(sel, m.menu.cur)
	if i < 0 {
		i = 0
	} else {
		i = (i + d + len(sel)) % len(sel)
	}
	m.menu.cur = sel[i]
	return m.keepInView()
}

// refilter keeps the cursor on a row the new filter still shows.
func (m Model) refilter() Model {
	if sel := m.selectable(); !slices.Contains(sel, m.menu.cur) {
		m.menu.cur = -1
		if len(sel) > 0 {
			m.menu.cur = sel[0]
		}
	}
	m.menu.top = 0
	return m.keepInView()
}

func (m Model) menuLabel(id string) string {
	for _, it := range m.menu.items {
		if it.id == id {
			return it.label
		}
	}
	return strings.TrimPrefix(strings.TrimPrefix(id, "api:"), "acc:")
}

func (m Model) sessionItems() []menuItem {
	items := []menuItem{{id: "new", label: "new", icon: m.glyph("cog")}}
	for _, s := range m.sessions {
		mt := s.Meter
		it := menuItem{id: s.ID, label: s.Name, icon: m.glyph(s.Icon), meter: &mt, unseen: s.Unseen && !s.Running}
		if s.Name == "" {
			it.label = "unnamed"
		}
		if s.Naming {
			it.busy = namingMax
		}
		switch {
		case s.Running:
			it.hint = "running"
		case s.Unseen && s.Pinned:
			it.hint = "done  pinned  " + ago(s.Updated)
		case s.Unseen:
			it.hint = "done  " + ago(s.Updated)
		case s.Pinned:
			it.hint = "pinned  " + ago(s.Updated)
		default:
			it.hint = ago(s.Updated)
		}
		items = append(items, it)
	}
	return items
}

// refreshSessionMenu keeps the open session list in step with daemon news
// (a name arrived, naming started or ended) without moving the cursor.
func (m Model) refreshSessionMenu() Model {
	cur := ""
	if m.menu.cur >= 0 && m.menu.cur < len(m.menu.items) {
		cur = m.menu.items[m.menu.cur].id
	}
	m.menu.items = m.sessionItems()
	for i, it := range m.menu.items { // the list can reorder: the cursor stays on its session
		if it.id == cur {
			m.menu.cur = i
		}
	}
	return m.keepInView()
}

// togglePin pins the session under the cursor, or lets it go.
func (m Model) togglePin() (Model, tea.Cmd) {
	mn := m.menu
	if mn.cur <= 0 || mn.items[mn.cur].id == "new" {
		return m, nil
	}
	id := mn.items[mn.cur].id
	m.sessions = slices.Clone(m.sessions)
	for i := range m.sessions {
		if m.sessions[i].ID == id {
			m.sessions[i].Pinned = !m.sessions[i].Pinned
			pinned := m.sessions[i].Pinned
			proto.SortSessions(m.sessions)
			return m.refreshSessionMenu(), fire(m.cl, proto.MPin, proto.PinParams{ID: id, Pinned: pinned})
		}
	}
	return m, nil
}

func (m Model) glyph(key string) string {
	if !m.cfg.Icons {
		return ""
	}
	return iconGlyphs[key]
}

func ago(unix int64) string {
	d := time.Since(time.Unix(unix, 0))
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// until is the time left to a unix moment: "45m", "3h20m", "4d".
func until(unix int64) string {
	d := time.Until(time.Unix(unix, 0))
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

func humanTokens(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1000:
		return fmt.Sprintf("%dk", n/1000)
	}
	return fmt.Sprint(n)
}

func (m Model) openModelMenu(ps []proto.ProviderModels) Model {
	var items []menuItem
	for _, p := range ps {
		items = append(items, menuItem{label: p.Name, header: true})
		for _, mi := range p.Models {
			key := p.ID + "/" + mi.ID
			if mi.Reasoning {
				m.efforts[key] = mi.Efforts
			}
			items = append(items, menuItem{id: key, label: mi.ID, hint: humanTokens(mi.Window)})
		}
	}
	if len(items) == 0 {
		m.ta.Reset()
		m.fitInput()
		m.notify("No models: /login first", true)
		return m
	}
	return m.openMenu("model", "/model", items, m.modelKey())
}

// openLoginMenu lists API keys and subscription accounts. What is set up is
// lit; a key that only comes from the environment names its variable.
func (m Model) openLoginMenu(ps []proto.AuthProvider) Model {
	items := []menuItem{{label: "API", header: true}}
	var acc []menuItem
	for _, p := range ps {
		if p.Account {
			acc = append(acc, menuItem{id: "acc:" + p.ID, label: p.Name, active: p.Has})
			continue
		}
		it := menuItem{id: "api:" + p.ID, label: p.Name, active: p.Has}
		if p.Has && !p.Stored && len(p.Env) > 0 {
			it.hint = "$" + p.Env[0]
		}
		items = append(items, it)
	}
	if len(acc) > 0 {
		items = append(append(items, menuItem{label: "ACCOUNT", header: true}), acc...)
	}
	return m.openMenu("login", "/login", items, "")
}

func (m Model) onMenuKey(key string, k tea.KeyPressMsg) (Model, tea.Cmd) {
	mn := &m.menu

	// typed stages of the login flow
	if mn.stage != "" {
		switch key {
		case "esc":
			wasOAuth := mn.stage == "oauth"
			login := strings.TrimPrefix(mn.target, "acc:")
			mn.stage, mn.url, mn.code = "", "", ""
			m.ta.SetValue(mn.cmd + " ") // back to the list
			m.fitInput()
			if wasOAuth && m.cl != nil {
				cl := m.cl
				return m, func() tea.Msg {
					cl.Call(context.Background(), proto.MOAuthCancel, proto.ProviderParams{Provider: login}, nil)
					return nil
				}
			}
			return m, nil
		}
		if mn.stage == "oauth" {
			return m, nil // waiting for the browser
		}
		if key == "enter" {
			return m.submitStage(strings.TrimSpace(m.ta.Value()))
		}
		var cmd tea.Cmd
		m.ta, cmd = m.ta.Update(k)
		return m, cmd
	}

	switch key {
	case "esc":
		m.ta.Reset()
		m.fitInput()
		return m.closeMenu()
	case "up":
		return m.move(-1).previewTheme(), nil
	case "down":
		return m.move(1).previewTheme(), nil
	case "tab":
		return m, nil
	case "r": // renames the session; once a filter is typed, r is just a letter
		if mn.kind == "sessions" && len(m.filter()) == 0 {
			if mn.cur > 0 && mn.items[mn.cur].id != "new" && mn.items[mn.cur].busy == 0 {
				mn.items = slices.Clone(mn.items)
				mn.items[mn.cur].busy = namingMax
				return m, fire(m.cl, proto.MRegen, proto.IDParams{ID: mn.items[mn.cur].id})
			}
			return m, nil
		}
	case "p": // pins the session; once a filter is typed, p is just a letter
		if mn.kind == "sessions" && len(m.filter()) == 0 {
			return m.togglePin()
		}
	case "enter":
		if mn.kind == "usage" {
			m.ta.Reset()
			m.fitInput()
			return m.closeMenu()
		}
		if mn.cur >= 0 {
			return m.selectMenu(mn.items[mn.cur])
		}
		return m, nil
	}

	// anything else is typed: it filters, and erasing the command closes the list
	var cmd tea.Cmd
	m.ta, cmd = m.ta.Update(k)
	m.fitInput()
	if !strings.HasPrefix(m.ta.Value(), m.menu.cmd+" ") {
		m.pal = 0
		var closed tea.Cmd
		m, closed = m.closeMenu()
		return m, tea.Batch(cmd, closed)
	}
	return m.refilter().previewTheme(), cmd
}

// previewTheme applies the highlighted theme live, like a real picker would.
func (m Model) previewTheme() Model {
	if m.menu.kind == "theme" && m.menu.cur >= 0 {
		m.th = themeByName(m.menu.items[m.menu.cur].id)
		m.st = newStyles(m.th)
	}
	return m
}

func (m Model) selectMenu(it menuItem) (Model, tea.Cmd) {
	if m.menu.kind == "login" {
		m.menu.target, m.menu.confirm = it.id, 0
		m.ta.Reset()
		m.fitInput()
		if strings.HasPrefix(it.id, "api:") {
			m.menu.stage = "apikey"
		} else {
			m.menu.stage = "confirm"
		}
		return m, nil
	}

	m.ta.Reset()
	m.fitInput()
	kind := m.menu.kind
	m, closed := m.closeMenu()

	switch kind {
	case "model":
		prov, mod, _ := strings.Cut(it.id, "/")
		m.pick.provider, m.pick.model = prov, mod
		m.info.Provider, m.info.Model = prov, mod
		m.cfg.Model = it.id
		save := m.remember("model", it.id)
		if m.sid != "" {
			return m, tea.Batch(save, fire(m.cl, proto.MSetModel, proto.ModelParams{ID: m.sid, Provider: prov, Model: mod}))
		}
		return m, save
	case "thinking":
		m.info.Thinking = it.id
		m.cfg.Thinking = it.id
		save := m.remember("thinking", it.id)
		if m.sid != "" {
			return m, tea.Batch(save, fire(m.cl, proto.MSetThinking, proto.ThinkingParams{ID: m.sid, Level: it.id}))
		}
		return m, save
	case "theme": // the highlighted theme is already applied
		return m, closed
	case "sessions":
		if it.id == "new" {
			cmd := tea.Cmd(nil)
			if m.sid != "" {
				cmd = fire(m.cl, proto.MSessionDetach, nil)
			}
			m.sid, m.early, m.info, m.items, m.workIdx, m.running, m.mtr, m.off = "", nil, proto.SessionInfo{}, nil, -1, false, agent.Meter{}, 0
			return m, cmd
		}
		return m, call(m.cl, proto.MSessionAttach, proto.IDParams{ID: it.id},
			func(r proto.AttachResult) tea.Msg { return attachedMsg{res: r} })
	}
	return m, nil
}

var confirmWords = []string{"YES", "SURE", "100%"}

func (m Model) submitStage(v string) (Model, tea.Cmd) {
	mn := &m.menu
	m.ta.Reset()
	m.fitInput()
	switch mn.stage {
	case "apikey":
		if v == "" {
			return m, nil
		}
		prov, name, cl := strings.TrimPrefix(mn.target, "api:"), m.menuLabel(mn.target), m.cl
		m, _ = m.closeMenu()
		return m, func() tea.Msg {
			if err := cl.Call(context.Background(), proto.MAuthSet, proto.AuthSetParams{Provider: prov, Key: v}, nil); err != nil {
				return noteMsg{err.Error(), true}
			}
			return noteMsg{name + " key saved", false}
		}
	case "confirm":
		if v != confirmWords[mn.confirm] {
			mn.stage = ""
			m.ta.SetValue(mn.cmd + " ")
			m.notify("Sign-in cancelled", true)
			return m, nil
		}
		mn.confirm++
		if mn.confirm == len(confirmWords) {
			mn.stage = "oauth"
			mn.url, mn.code = "", ""
			login, cl := strings.TrimPrefix(mn.target, "acc:"), m.cl
			return m, func() tea.Msg {
				var res proto.OAuthStartResult
				err := cl.Call(context.Background(), proto.MOAuthStart, proto.ProviderParams{Provider: login}, &res)
				return oauthMsg{login, res, err}
			}
		}
	}
	return m, nil
}

// shownMeter is what the meter line displays: the hovered session's numbers
// while the session list is open, otherwise this session's. ok is false
// when there is nothing to show.
func (m Model) shownMeter() (agent.Meter, bool) {
	if m.scr == scMenu && m.menu.kind == "sessions" && m.menu.cur >= 0 {
		if mt := m.menu.items[m.menu.cur].meter; mt != nil {
			return *mt, true
		}
		return agent.Meter{}, false
	}
	return m.mtr, m.sid != ""
}
