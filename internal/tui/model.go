// Package tui is the afk terminal client. It holds no agent logic: it shows
// what afkd reports and sends what the user types.
package tui

import (
	"context"
	"encoding/json"
	"fmt"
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
	inputMin  = 3 // the field scrolls once the text outgrows inputMax
	inputMax  = 8
	tickEvery = 40 * time.Millisecond
	namingMax = 1500 // ticks (~60s) before a naming spinner gives up
)

// messages
type (
	tickMsg time.Time
	connMsg struct {
		cl  *rpc.Client
		err error
	}
	notifMsg struct {
		cl *rpc.Client
		m  rpc.Msg
	}
	closedMsg   struct{ cl *rpc.Client }
	sessionsMsg []proto.SessionInfo
	modelsMsg   []proto.ProviderModels
	authMsg     []proto.AuthProvider
	oauthMsg    struct {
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
	kind  string // login | model | thinking | theme | sessions
	title string
	items []menuItem
	cur   int
	cw    int // cell width
	// login sub-flow
	stage   string // "" | apikey | confirm | oauth
	url     string // oauth: where to sign in
	code    string // oauth: device code to enter there
	target  string
	confirm int
	note    string
}

type Model struct {
	paths config.Paths
	cfg   config.Config
	th    Theme
	st    styles

	w, h int
	ta   textarea.Model

	items  []item
	expand bool // show what the agent does instead of just "working"
	off    int  // lines scrolled up from the bottom

	scr  screen
	menu menuState
	pal  int // palette cursor

	// daemon connection
	conn     connState
	connWait int
	cl       *rpc.Client
	ticking  bool
	spin     int

	// the session on screen
	sid     string
	info    proto.SessionInfo
	pick    struct{ provider, model string } // chosen before a session exists
	running bool
	workIdx int
	mtr     agent.Meter
	mtrAt   time.Time

	sessions []proto.SessionInfo
	efforts  map[string][]string // "provider/model" -> thinking levels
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
		workIdx: -1, efforts: map[string][]string{},
	}
	if o.Config.AutoAttach {
		m.conn = connecting
	}
	return m
}

func (m Model) Init() tea.Cmd {
	if m.conn == connecting {
		return tea.Batch(textarea.Blink, m.connectCmd())
	}
	return textarea.Blink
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
		select {
		case n := <-cl.Notifications():
			return notifMsg{cl, n}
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

func (m Model) sendCmd(text string) tea.Cmd {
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
		out.err = cl.Call(ctx, proto.MSend, proto.SendParams{ID: id, Text: text}, nil)
		return out
	}
}

// ---- update ----------------------------------------------------------------

func (m Model) needsTick() bool {
	if m.ticking {
		return false
	}
	if m.conn != connected || m.running || m.spin <= introTicks {
		return true // the logo types itself in, then blinks while there is no connection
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

	case tickMsg:
		m.ticking = false
		m.spin++
		if m.conn == connecting {
			m.connWait++
		}
		m = m.tickBusy()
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
		m = m.onNotification(msg.m)
		return m, listen(msg.cl)

	case sessionsMsg:
		m.sessions = msg
		m.menu = menuState{kind: "sessions", title: "sessions", items: m.sessionItems(), cw: 30}
		m.scr = scMenu
		return m, nil

	case modelsMsg:
		m = m.openModelMenu(msg)
		return m, nil

	case authMsg:
		m = m.openLoginMenu(msg)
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
			m.items, m.workIdx = itemsFromMessages(msg.attach.Messages), -1
			m.mtr, m.mtrAt = msg.info.Meter, time.Now()
		}
		return m, nil

	case oauthMsg:
		if m.menu.stage != "oauth" || strings.TrimPrefix(m.menu.target, "acc:") != msg.login {
			return m, nil // cancelled meanwhile
		}
		if msg.err != nil {
			m.menu.stage, m.menu.note = "", msg.err.Error()
			return m, nil
		}
		m.menu.url, m.menu.code = msg.res.URL, msg.res.Code
		return m, copyCmd(msg.res.URL) // nobody can click a wrapped link: it is already on the clipboard

	case noteMsg:
		k := kNotice
		if msg.isErr {
			k = kError
		}
		m.items = append(m.items, item{kind: k, text: msg.text})
		return m, nil

	case tea.KeyPressMsg:
		return m.onKey(msg)
	}

	var cmd tea.Cmd
	m.ta, cmd = m.ta.Update(msg)
	return m, cmd
}

func (m Model) onNotification(n rpc.Msg) Model {
	switch n.Method {
	case proto.NEvent:
		var en proto.EventNote
		if json.Unmarshal(n.Params, &en) != nil || en.Session != m.sid {
			return m
		}
		if en.Event.Type == "resync" && m.cl != nil {
			return m // the next attach reloads; a resync only happens after a drop
		}
		return m.applyEvent(en.Event)

	case proto.NOAuth:
		var d proto.OAuthDone
		if json.Unmarshal(n.Params, &d) != nil || m.menu.stage != "oauth" || strings.TrimPrefix(m.menu.target, "acc:") != d.Provider {
			return m
		}
		m.menu.stage, m.menu.url, m.menu.code = "", "", ""
		m.scr = scChat
		m.menu.items = nil
		if d.Error != "" {
			m.items = append(m.items, item{kind: kError, text: "sign-in failed: " + d.Error})
		} else {
			m.items = append(m.items, item{kind: kNotice, text: "signed in to " + d.Provider})
		}
		return m

	case proto.NChanged:
		var si proto.SessionInfo
		if json.Unmarshal(n.Params, &si) != nil {
			return m
		}
		if si.ID == m.sid {
			m.info.Name, m.info.Icon = si.Name, si.Icon
		}
		for i := range m.sessions {
			if m.sessions[i].ID == si.ID {
				m.sessions[i] = si
			}
		}
		if m.scr == scMenu && m.menu.kind == "sessions" {
			m = m.refreshSessionMenu()
		}
	}
	return m
}

func (m Model) loadSession(res proto.AttachResult) Model {
	m.sid, m.info = res.Info.ID, res.Info
	m.items = itemsFromMessages(res.Messages)
	m.workIdx = lastWork(m.items)
	m.running = res.Info.Running
	m.mtr, m.mtrAt = res.Info.Meter, time.Now()
	m.off = 0
	return m
}

// tickBusy advances naming spinners and gives up on stale ones.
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
		if m.scr == scChat && m.ta.Value() == "" {
			return m, tea.Quit
		}
	case "ctrl+c":
		if m.ta.Value() != "" {
			m.ta.Reset()
			m.fitInput()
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
			m.ta.Reset()
			m.fitInput()
			return m.runCommand(matches[m.pal].name)
		case "esc":
			m.ta.Reset()
			return m, nil
		}
	}

	switch key {
	case "enter":
		text := strings.TrimSpace(m.ta.Value())
		if text == "" || m.running {
			return m, nil
		}
		m.ta.Reset()
		m.fitInput()
		if strings.HasPrefix(text, "/") {
			return m.runCommand(strings.Fields(text)[0])
		}
		return m.submit(text)
	case "ctrl+enter", "alt+enter", "shift+enter", "ctrl+j":
		m.ta.InsertString("\n")
		m.fitInput()
		return m, nil
	case "esc":
		if m.running && m.sid != "" {
			return m, fire(m.cl, proto.MInterrupt, proto.IDParams{ID: m.sid})
		}
		return m, nil
	case "ctrl+o":
		m.expand = !m.expand
		return m, nil
	case "pgup":
		m.off += max(1, m.h/2)
		return m, nil
	case "pgdown":
		m.off = max(0, m.off-max(1, m.h/2))
		return m, nil
	}

	var cmd tea.Cmd
	m.ta, cmd = m.ta.Update(k)
	m.fitInput()
	m.pal = 0
	return m, cmd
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
	return m, m.sendCmd(text)
}

func (m Model) runCommand(name string) (Model, tea.Cmd) {
	switch name {
	case "/login":
		return m, call(m.cl, proto.MAuthList, nil, func(v []proto.AuthProvider) tea.Msg { return authMsg(v) })
	case "/model":
		return m, call(m.cl, proto.MModels, nil, func(v []proto.ProviderModels) tea.Msg { return modelsMsg(v) })
	case "/sessions":
		return m, call(m.cl, proto.MSessionList, nil, func(v []proto.SessionInfo) tea.Msg { return sessionsMsg(v) })
	case "/theme":
		m.menu = menuState{kind: "theme", title: "theme", items: themeMenu(), cw: 28}
		m = m.preselect(m.th.Name)
		m.scr = scMenu
	case "/thinking":
		m.menu = menuState{kind: "thinking", title: "thinking", items: m.thinkingItems(), cw: 28}
		m = m.preselect(m.thinkingNow())
		m.scr = scMenu
	case "/compact":
		if m.sid == "" || m.running {
			return m, nil
		}
		return m, m.sendCmd(compactAsk)
	case "/clear":
		m.items, m.workIdx = nil, -1
	default:
		m.items = append(m.items, item{kind: kNotice, text: "unknown command " + name})
	}
	return m, nil
}

func (m Model) preselect(id string) Model {
	for i, it := range m.menu.items {
		if it.id == id {
			m.menu.cur = i
		}
	}
	return m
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
	return m.pick.provider + "/" + m.pick.model
}

func (m Model) thinkingItems() []menuItem {
	levels := defaultLevels
	if e, ok := m.efforts[m.modelKey()]; ok && len(e) > 0 {
		levels = append([]string{"off"}, e...)
	}
	return plainMenu(levels...)
}

// ---- menus -----------------------------------------------------------------

func (m Model) sessionItems() []menuItem {
	items := []menuItem{{id: "new", label: "new session", icon: m.glyph("cog")}}
	for _, s := range m.sessions {
		mt := s.Meter
		it := menuItem{id: s.ID, label: s.Name, icon: m.glyph(s.Icon), meter: &mt}
		if s.Name == "" {
			it.label = "unnamed"
		}
		if s.Naming {
			it.busy = namingMax
		}
		if s.Running {
			it.hint = "running"
		} else {
			it.hint = "idle " + ago(s.Updated)
		}
		items = append(items, it)
	}
	return items
}

// refreshSessionMenu keeps the open session list in step with daemon news
// (a name arrived, naming started or ended) without moving the cursor.
func (m Model) refreshSessionMenu() Model {
	m.menu.items = m.sessionItems()
	return m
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
	longest := 0
	for _, p := range ps {
		items = append(items, menuItem{label: p.Name, header: true})
		for _, mi := range p.Models {
			key := p.ID + "/" + mi.ID
			if mi.Reasoning {
				m.efforts[key] = mi.Efforts
			}
			items = append(items, menuItem{id: key, label: mi.ID, hint: humanTokens(mi.Window) + " ctx"})
			longest = max(longest, len([]rune(mi.ID)))
		}
	}
	if len(items) == 0 {
		m.items = append(m.items, item{kind: kNotice, text: "no models yet: /login first"})
		return m
	}
	m.menu = menuState{kind: "model", title: "model", items: items, cw: min(44, max(26, longest+6))}
	m = m.preselect(m.modelKey())
	if m.menu.items[m.menu.cur].header {
		m.menu.cur = 1
	}
	m.scr = scMenu
	return m
}

func (m Model) openLoginMenu(ps []proto.AuthProvider) Model {
	items := []menuItem{{label: "API", header: true}}
	for _, p := range ps {
		hint := "not set"
		if p.Has {
			hint = "ready"
			if !p.Stored {
				hint = "from " + p.Env[0]
			}
		}
		items = append(items, menuItem{id: "api:" + p.ID, label: p.Name, hint: hint})
	}
	items = append(items,
		menuItem{label: "ACCOUNT", header: true},
		menuItem{id: "acc:openai", label: "OpenAI", hint: "ChatGPT Plus/Pro"},
		menuItem{id: "acc:anthropic", label: "Anthropic", hint: "Claude Pro/Max"},
		menuItem{id: "acc:antigravity", label: "Google", hint: "Antigravity"},
		menuItem{id: "acc:copilot", label: "GitHub", hint: "Copilot"})
	m.menu = menuState{kind: "login", title: "login", items: items, cw: 30, cur: 1}
	m.scr = scMenu
	return m
}

func (m Model) onMenuKey(key string, k tea.KeyPressMsg) (Model, tea.Cmd) {
	mn := &m.menu

	// typed stages of the login flow
	if mn.stage != "" {
		switch key {
		case "esc":
			wasOAuth := mn.stage == "oauth"
			login := strings.TrimPrefix(mn.target, "acc:")
			mn.stage, mn.note, mn.url, mn.code = "", "", "", ""
			m.ta.Reset()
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
		switch key {
		case "enter":
			return m.submitStage(strings.TrimSpace(m.ta.Value()))
		}
		var cmd tea.Cmd
		m.ta, cmd = m.ta.Update(k)
		return m, cmd
	}

	switch key {
	case "esc":
		m.scr = scChat
		m.menu.items = nil
		if m.menu.kind == "theme" { // leaving a theme preview restores nothing: the preview is the choice
			m.cfg.Theme = m.th.Name
			return m, m.remember("theme", m.th.Name)
		}
	case "left":
		m.moveCursor(0, -1)
	case "right":
		m.moveCursor(0, 1)
	case "up":
		m.moveCursor(-1, 0)
		m = m.previewTheme()
	case "down":
		m.moveCursor(1, 0)
		m = m.previewTheme()
	case "r":
		if mn.kind == "sessions" && mn.cur < len(mn.items) && mn.items[mn.cur].id != "new" && mn.items[mn.cur].busy == 0 {
			mn.items = slices.Clone(mn.items)
			mn.items[mn.cur].busy = namingMax
			return m, fire(m.cl, proto.MRegen, proto.IDParams{ID: mn.items[mn.cur].id})
		}
	case "enter":
		return m.selectMenu(mn.items[mn.cur])
	}
	return m, nil
}

// previewTheme applies the highlighted theme live, like a real picker would.
func (m Model) previewTheme() Model {
	if m.menu.kind == "theme" {
		m.th = themeByName(m.menu.items[m.menu.cur].id)
		m.st = newStyles(m.th)
	}
	return m
}

func (m Model) selectMenu(it menuItem) (Model, tea.Cmd) {
	switch m.menu.kind {
	case "model":
		prov, mod, _ := strings.Cut(it.id, "/")
		m.pick.provider, m.pick.model = prov, mod
		m.info.Provider, m.info.Model = prov, mod
		m.cfg.Model = it.id
		m.scr = scChat
		save := m.remember("model", it.id)
		if m.sid != "" {
			return m, tea.Batch(save, fire(m.cl, proto.MSetModel, proto.ModelParams{ID: m.sid, Provider: prov, Model: mod}))
		}
		return m, save
	case "thinking":
		m.info.Thinking = it.id
		m.cfg.Thinking = it.id
		m.scr = scChat
		save := m.remember("thinking", it.id)
		if m.sid != "" {
			return m, tea.Batch(save, fire(m.cl, proto.MSetThinking, proto.ThinkingParams{ID: m.sid, Level: it.id}))
		}
		return m, save
	case "theme":
		m.th = themeByName(it.id)
		m.st = newStyles(m.th)
		m.cfg.Theme = it.id
		m.scr = scChat
		return m, m.remember("theme", it.id)
	case "sessions":
		m.scr = scChat
		if it.id == "new" {
			cmd := tea.Cmd(nil)
			if m.sid != "" {
				cmd = fire(m.cl, proto.MSessionDetach, nil)
			}
			m.sid, m.info, m.items, m.workIdx, m.running, m.mtr = "", proto.SessionInfo{}, nil, -1, false, agent.Meter{}
			return m, cmd
		}
		return m, call(m.cl, proto.MSessionAttach, proto.IDParams{ID: it.id},
			func(r proto.AttachResult) tea.Msg { return attachedMsg{res: r} })
	case "login":
		m.menu.target, m.menu.confirm, m.menu.note = it.id, 0, ""
		m.ta.Reset()
		if strings.HasPrefix(it.id, "api:") {
			m.menu.stage = "apikey"
		} else {
			m.menu.stage = "confirm"
		}
	}
	return m, nil
}

var confirmWords = []string{"YES", "SURE", "100%"}

func (m Model) submitStage(v string) (Model, tea.Cmd) {
	mn := &m.menu
	m.ta.Reset()
	switch mn.stage {
	case "apikey":
		if v == "" {
			return m, nil
		}
		prov := strings.TrimPrefix(mn.target, "api:")
		mn.stage = ""
		m.scr = scChat
		return m, func() tea.Msg {
			err := m.cl.Call(context.Background(), proto.MAuthSet, proto.AuthSetParams{Provider: prov, Key: v}, nil)
			if err != nil {
				return noteMsg{err.Error(), true}
			}
			return noteMsg{"saved API key for " + prov, false}
		}
	case "confirm":
		if v != confirmWords[mn.confirm] {
			mn.stage, mn.note = "", "cancelled: confirmation did not match"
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

// ---- grid navigation -------------------------------------------------------

type gridRow struct {
	header string
	cells  []int // indexes into menu.items
}

func (m Model) cellW() int { return max(20, m.menu.cw) }

func (m Model) cols() int { return max(1, min(4, (m.w-4)/m.cellW())) }

func (m Model) gridRows() []gridRow {
	var rows []gridRow
	cols, fresh := m.cols(), true
	for i, it := range m.menu.items {
		if it.header {
			rows = append(rows, gridRow{header: it.label})
			fresh = true
			continue
		}
		if fresh || len(rows[len(rows)-1].cells) >= cols {
			rows = append(rows, gridRow{})
		}
		fresh = false
		last := &rows[len(rows)-1]
		last.cells = append(last.cells, i)
	}
	return rows
}

// moveCursor moves the selection by whole cells.
func (m *Model) moveCursor(dr, dc int) {
	rows := m.gridRows()
	r, c := 0, 0
	for ri, row := range rows {
		for ci, idx := range row.cells {
			if idx == m.menu.cur {
				r, c = ri, ci
			}
		}
	}
	if len(rows) == 0 || len(rows[r].cells) == 0 {
		return
	}
	if dc != 0 {
		c = min(max(c+dc, 0), len(rows[r].cells)-1)
		m.menu.cur = rows[r].cells[c]
		return
	}
	for nr := r + dr; nr >= 0 && nr < len(rows); nr += dr {
		if len(rows[nr].cells) > 0 {
			m.menu.cur = rows[nr].cells[min(c, len(rows[nr].cells)-1)]
			return
		}
	}
}

// shownMeter is what the top line displays: the hovered session's numbers
// while the session list is open, otherwise this session's.
func (m Model) shownMeter() agent.Meter {
	if m.scr == scMenu && m.menu.kind == "sessions" && m.menu.cur < len(m.menu.items) {
		if mt := m.menu.items[m.menu.cur].meter; mt != nil {
			return *mt
		}
	}
	return m.mtr
}
