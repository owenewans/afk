package tui

import (
	"net/http"
	"net/http/httptest"
	"net/url"

	"context"
	"encoding/json"
	"github.com/owenewans/afk/internal/oauth"
	"iter"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/owenewans/afk/internal/auth"
	"github.com/owenewans/afk/internal/catalog"
	"github.com/owenewans/afk/internal/config"
	"github.com/owenewans/afk/internal/daemon"
	"github.com/owenewans/afk/internal/llm"
	"github.com/owenewans/afk/internal/rpc"
)

// fakeModel names sessions when asked, and otherwise runs one bash command
// and then answers.
type fakeModel struct{}

func (fakeModel) Stream(ctx context.Context, m llm.Model, a llm.Auth, r llm.Request) iter.Seq[llm.Event] {
	return func(yield func(llm.Event) bool) {
		msg := llm.Message{Role: llm.Assistant, Origin: m.Origin(), Stop: llm.StopEnd, Usage: llm.Usage{Input: 100, Output: 5}}
		switch {
		case strings.HasPrefix(r.System, "You name coding-agent sessions"):
			msg.Parts = []llm.Part{{Kind: llm.Text, Text: `{"name": "fix the parser", "icon": "bug"}`}}
		case len(r.Messages) == 1:
			msg.Stop = llm.StopTool
			msg.Parts = []llm.Part{
				{Kind: llm.Thinking, Text: "let me look first", Signature: "s"},
				{Kind: llm.Text, Text: "Checking."},
				{Kind: llm.ToolCall, ID: "c1", Name: "bash", Args: json.RawMessage(`{"command":"echo from-bash"}`)},
			}
		default:
			msg.Parts = []llm.Part{{Kind: llm.Text, Text: "all done"}}
		}
		yield(llm.Event{Type: llm.EvDone, Message: &msg})
	}
}

type rig struct {
	t     *testing.T
	m     Model
	msgs  chan tea.Msg
	paths config.Paths
	d     *daemon.Daemon
	ln    net.Listener
}

func init() { localTool = false }

func newRig(t *testing.T, mutate func(*config.Config)) *rig {
	t.Helper()
	dir, err := os.MkdirTemp("", "afkt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	paths := config.Paths{Home: dir}

	user := filepath.Join(dir, "models.json")
	os.WriteFile(user, []byte(`[{"id":"test","name":"Test","env":["TEST_KEY"],"models":[
		{"id":"m1","name":"M1","window":100000,"reasoning":true,"efforts":["low","high"],"endpoints":[{"api":"fake","base_url":"http://x"}],"rec":"fake"},
		{"id":"m2","name":"M2","window":200000,"endpoints":[{"api":"fake","base_url":"http://x"}],"rec":"fake"}]}]`), 0o600)
	cat, err := catalog.LoadWith(user, "")
	if err != nil {
		t.Fatal(err)
	}
	store := auth.NewStore(paths.Auth())
	store.Set("test", auth.Credential{Type: "api_key", Key: "k"})

	cfg := config.Default()
	cfg.Model = "test/m1"
	cfg.Icons = false
	if mutate != nil {
		mutate(&cfg)
	}
	d := daemon.New(paths, cfg, cat, store, map[string]llm.Driver{"fake": fakeModel{}, "anthropic-messages": fakeModel{}, "openai-completions": fakeModel{}})
	ln, err := net.Listen("unix", paths.Socket())
	if err != nil {
		t.Fatal(err)
	}
	go rpc.Serve(ln, d.Handle, d.OnClose)
	t.Cleanup(func() { ln.Close() })

	r := &rig{t: t, msgs: make(chan tea.Msg, 4096), paths: paths, d: d, ln: ln}
	r.m = New(Options{Paths: paths, Config: cfg})
	r.send(tea.WindowSizeMsg{Width: 110, Height: 30})
	r.run(r.m.Init())
	return r
}

func (r *rig) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		msg := cmd()
		switch v := msg.(type) {
		case nil:
		case tea.BatchMsg:
			for _, c := range v {
				r.run(c)
			}
		default:
			r.msgs <- msg
		}
	}()
}

func (r *rig) send(msg tea.Msg) {
	next, cmd := r.m.Update(msg)
	r.m = next.(Model)
	r.run(cmd)
}

// until feeds messages into the model until cond holds.
func (r *rig) until(what string, cond func(Model) bool) {
	r.t.Helper()
	timeout := time.After(15 * time.Second)
	for !cond(r.m) {
		select {
		case msg := <-r.msgs:
			r.send(msg)
		case <-timeout:
			r.t.Fatalf("timed out waiting for %s\n%s", what, r.screen())
		}
	}
}

func (r *rig) screen() string { return ansi.Strip(r.m.View().Content) }

func (r *rig) key(keys ...string) {
	for _, k := range keys {
		var kp tea.KeyPressMsg
		switch k {
		case "enter":
			kp = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			kp = tea.KeyPressMsg{Code: tea.KeyEscape}
		case "down":
			kp = tea.KeyPressMsg{Code: tea.KeyDown}
		case "up":
			kp = tea.KeyPressMsg{Code: tea.KeyUp}
		case "left":
			kp = tea.KeyPressMsg{Code: tea.KeyLeft}
		case "right":
			kp = tea.KeyPressMsg{Code: tea.KeyRight}
		case "space":
			kp = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
		case "ctrl+o":
			kp = tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl}
		case "ctrl+enter":
			kp = tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModCtrl}
		case "alt+enter":
			kp = tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt}
		default:
			kp = tea.KeyPressMsg{Code: rune(k[0]), Text: k}
		}
		r.send(kp)
	}
}

func (r *rig) typed(s string) {
	for _, c := range s {
		r.key(string(c))
	}
}

// moveTo walks the menu cursor until it is on id; it never loops forever.
func (r *rig) moveTo(id string, dir string) {
	r.t.Helper()
	for i := 0; i < 200; i++ {
		if r.m.menu.items[r.m.menu.cur].id == id {
			return
		}
		r.key(dir)
	}
	r.t.Fatalf("cursor never reached %s\n%s", id, r.screen())
}

func (r *rig) settle() { r.until("connection", func(m Model) bool { return m.conn == connected }) }

func TestAutoAttachConnectsAndShowsAnEmptySession(t *testing.T) {
	r := newRig(t, nil)
	r.settle()
	s := r.screen()
	if !strings.Contains(s, "new session") || !strings.Contains(s, "m1") && !strings.Contains(s, "no model") {
		t.Fatalf("screen:\n%s", s)
	}
}

func TestConversationFlowsFromTheDaemon(t *testing.T) {
	r := newRig(t, nil)
	r.settle()
	r.typed("please fix the parser")
	r.key("enter")
	r.until("the answer", func(m Model) bool {
		return !m.running && len(m.items) > 0 && m.items[len(m.items)-1].kind == kAssistant && m.items[len(m.items)-1].text == "all done"
	})

	// user, work (thinking + narration + bash), answer
	if r.m.items[0].kind != kUser || r.m.items[1].kind != kWork || len(r.m.items[1].kids) != 3 {
		t.Fatalf("items = %+v", r.m.items)
	}
	kinds := []kind{r.m.items[1].kids[0].kind, r.m.items[1].kids[1].kind, r.m.items[1].kids[2].kind}
	if kinds[0] != kThinking || kinds[1] != kNarr || kinds[2] != kBash {
		t.Fatalf("kids = %v (narration before a tool call belongs to the work, not the answer)", kinds)
	}
	if got := strings.Join(r.m.items[1].kids[2].out, "\n"); !strings.Contains(got, "from-bash") || strings.Contains(got, "[afk]") {
		t.Fatalf("bash output = %q", got)
	}

	s := r.screen()
	t.Log("\n" + s)
	if !strings.Contains(s, "worked") || !strings.Contains(s, "all done") || strings.Contains(s, "echo from-bash") || strings.Contains(s, "Checking.") {
		t.Fatalf("collapsed view must show 'worked' and the answer only:\n%s", s)
	}
	r.key("ctrl+o")
	if s := r.screen(); !strings.Contains(s, "$ echo from-bash") || !strings.Contains(s, "Checking.") {
		t.Fatalf("ctrl+o must reveal the work:\n%s", s)
	}

	// the meter on top is real
	if m := r.m.mtr; m.Turn != 2 || m.Window != 100000 {
		t.Fatalf("meter = %+v", m)
	}

	// the session names itself and the footer shows it
	r.until("a name", func(m Model) bool { return m.info.Name != "" })
	if !strings.Contains(r.screen(), "fix the parser") {
		t.Fatalf("footer should carry the session name:\n%s", r.screen())
	}
}

func TestMidTurnEventsStreamLive(t *testing.T) {
	r := newRig(t, nil)
	r.settle()
	r.typed("go")
	r.key("enter")
	r.until("working", func(m Model) bool { return m.running })
	if s := r.screen(); !strings.Contains(s, "working") {
		t.Fatalf("a running turn shows 'working':\n%s", s)
	}
	r.until("idle", func(m Model) bool { return !m.running && len(m.items) >= 3 })
}

func TestNoModelGivesAHint(t *testing.T) {
	r := newRig(t, func(c *config.Config) { c.Model = "" })
	r.settle()
	r.typed("hello")
	r.key("enter")
	r.until("an error", func(m Model) bool { return len(m.items) > 0 && m.items[len(m.items)-1].kind == kError })
	if !strings.Contains(r.screen(), "/login, then /model") {
		t.Fatalf("screen:\n%s", r.screen())
	}
}

func TestModelPickerAndThinkingLevels(t *testing.T) {
	r := newRig(t, func(c *config.Config) { c.Model = "" })
	r.settle()
	r.typed("/model")
	r.key("enter")
	r.until("the model menu", func(m Model) bool { return m.scr == scMenu })
	if s := r.screen(); !strings.Contains(s, "m1") || !strings.Contains(s, "m2") || !strings.Contains(s, "200k ctx") {
		t.Fatalf("screen:\n%s", r.screen())
	}
	r.key("enter") // first model
	if r.m.scr != scChat || r.m.pick.model != "m1" {
		t.Fatalf("pick = %+v", r.m.pick)
	}
	r.typed("/thinking")
	r.key("enter")
	if s := r.screen(); !strings.Contains(s, "high") || strings.Contains(s, "xhigh") {
		t.Fatalf("thinking levels must follow the model's efforts:\n%s", s)
	}
	r.key("esc")

	// a session created now uses the picked model
	r.typed("hi")
	r.key("enter")
	r.until("a session", func(m Model) bool { return m.sid != "" })
	if r.m.info.Model != "m1" {
		t.Fatalf("info = %+v", r.m.info)
	}
}

func TestSessionsGridHoverRenameAndSwitch(t *testing.T) {
	r := newRig(t, nil)
	r.settle()
	r.typed("go")
	r.key("enter")
	r.until("done and named", func(m Model) bool { return !m.running && m.info.Name != "" })
	first := r.m.sid

	r.typed("/sessions")
	r.key("enter")
	r.until("the sessions menu", func(m Model) bool { return m.scr == scMenu })
	t.Log("\n" + r.screen())
	s := r.screen()
	if !strings.Contains(s, "new session") || !strings.Contains(s, "fix the parser") || !strings.Contains(s, "idle") {
		t.Fatalf("screen:\n%s", s)
	}
	r.key("right")
	if r.m.menu.items[r.m.menu.cur].id != first || r.m.shownMeter().Turn != 2 {
		t.Fatalf("hovering the session must show its meter, got %+v", r.m.shownMeter())
	}
	r.key("r")
	if r.m.menu.items[r.m.menu.cur].busy == 0 {
		t.Fatal("r starts a regeneration")
	}
	r.until("the name to come back", func(m Model) bool { return m.menu.items[m.menu.cur].busy == 0 || m.scr != scMenu })

	// leave for a fresh session, then come back to the first one
	r.key("left", "enter")
	if r.m.sid != "" || len(r.m.items) != 0 {
		t.Fatalf("new session should clear the screen: sid=%q items=%d", r.m.sid, len(r.m.items))
	}
	r.typed("/sessions")
	r.key("enter")
	r.until("menu", func(m Model) bool { return m.scr == scMenu })
	r.key("right", "enter")
	r.until("the old session", func(m Model) bool { return m.sid == first && len(m.items) >= 3 })
	if !strings.Contains(r.screen(), "all done") {
		t.Fatalf("history must be restored:\n%s", r.screen())
	}
}

func TestLostConnectionShowsTheScreenAndReconnectResumes(t *testing.T) {
	r := newRig(t, nil)
	r.settle()
	r.typed("go")
	r.key("enter")
	r.until("done", func(m Model) bool { return !m.running && len(m.items) >= 3 })
	sid := r.m.sid

	r.m.cl.Close()
	r.until("disconnect", func(m Model) bool { return m.conn == disconnected })
	s := r.screen()
	t.Log("\n" + s)
	if !strings.Contains(s, "No connection") || !strings.Contains(s, "Reconnect") || strings.Contains(s, "afkd") {
		t.Fatalf("screen:\n%s", s)
	}
	r.key("space")
	r.until("reconnect", func(m Model) bool { return m.conn == connected && m.sid == sid && len(m.items) >= 3 })
	if !strings.Contains(r.screen(), "all done") {
		t.Fatalf("session must be restored after reconnecting:\n%s", r.screen())
	}
}

func TestStartsDisconnectedWithoutAutoAttachAndNeverDialsOnItsOwn(t *testing.T) {
	r := newRig(t, func(c *config.Config) { c.AutoAttach = false })
	if r.m.conn != disconnected || !strings.Contains(r.screen(), "No connection") {
		t.Fatalf("screen:\n%s", r.screen())
	}
	r.key("enter")
	r.until("connection", func(m Model) bool { return m.conn == connected })
}

func TestApiKeyLoginFlowAndThreeConfirmations(t *testing.T) {
	r := newRig(t, nil)
	r.settle()
	r.typed("/login")
	r.key("enter")
	r.until("the login menu", func(m Model) bool { return m.scr == scMenu })
	s := r.screen()
	if !strings.Contains(s, "API") || !strings.Contains(s, "ACCOUNT") || !strings.Contains(s, "Anthropic") {
		t.Fatalf("screen:\n%s", s)
	}

	// pick Anthropic (first API cell) and paste a key
	r.moveTo("api:anthropic", "right")
	r.key("enter")
	r.typed("sk-test-123")
	r.key("enter")
	r.until("saved", func(m Model) bool {
		return len(m.items) > 0 && strings.Contains(m.items[len(m.items)-1].text, "saved API key")
	})
	if c, ok := r.d.Store.Get("anthropic"); !ok || c.Key != "sk-test-123" {
		t.Fatalf("stored = %+v %v", c, ok)
	}

	// an account needs YES, SURE, 100% in that order
	tok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(`{"access_token":"CA","refresh_token":"CR","expires_in":3600}`))
	}))
	defer tok.Close()
	oauth.CodexTokenURL, oauth.CodexPort = tok.URL, 0
	r.typed("/login")
	r.key("enter")
	r.until("menu", func(m Model) bool { return m.scr == scMenu })
	r.moveTo("acc:openai", "down")
	r.key("enter")
	r.typed("yes")
	r.key("enter")
	if r.m.menu.note == "" || r.m.menu.stage != "" {
		t.Fatal("a wrong word must cancel")
	}
	r.key("enter")
	for _, w := range []string{"YES", "SURE", "100%"} {
		r.typed(w)
		r.key("enter")
	}
	r.until("the sign-in link", func(m Model) bool { return m.menu.stage == "oauth" && m.menu.url != "" })
	if !strings.Contains(r.screen(), "Link copied") {
		t.Fatalf("screen:\n%s", r.screen())
	}
	// the browser comes back with the code
	u, _ := url.Parse(r.m.menu.url)
	cb, _ := url.Parse(u.Query().Get("redirect_uri"))
	cb.RawQuery = url.Values{"code": {"c"}, "state": {u.Query().Get("state")}}.Encode()
	resp, err := http.Get(cb.String())
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	r.until("signed in", func(m Model) bool {
		return m.scr == scChat && len(m.items) > 0 && strings.Contains(m.items[len(m.items)-1].text, "signed in to openai")
	})
	if c, ok := r.d.Store.Get("openai-codex"); !ok || c.Access != "CA" || c.Type != "oauth" {
		t.Fatalf("stored = %+v %v", c, ok)
	}
}

func TestEscapeCancelsPendingSignIn(t *testing.T) {
	oauth.ClaudePort = 0
	r := newRig(t, nil)
	r.settle()
	r.typed("/login")
	r.key("enter")
	r.until("menu", func(m Model) bool { return m.scr == scMenu })
	r.moveTo("acc:openai", "down")
	r.moveTo("acc:anthropic", "right")
	r.key("enter")
	for _, w := range []string{"YES", "SURE", "100%"} {
		r.typed(w)
		r.key("enter")
	}
	r.until("link", func(m Model) bool { return m.menu.stage == "oauth" && m.menu.url != "" })
	r.key("esc")
	if r.m.menu.stage != "" || r.m.menu.url != "" {
		t.Fatal("esc must leave the sign-in")
	}
}

func TestCtrlEnterInsertsNewlineAndInputGrows(t *testing.T) {
	r := newRig(t, nil)
	r.settle()
	r.typed("a")
	r.key("ctrl+enter")
	r.typed("b")
	if r.m.ta.Value() != "a\nb" {
		t.Fatalf("value = %q", r.m.ta.Value())
	}
	for i := 0; i < 12; i++ {
		r.key("alt+enter")
	}
	if r.m.ta.Height() != inputMax {
		t.Fatalf("height = %d", r.m.ta.Height())
	}
}

func TestThemeGrid(t *testing.T) {
	r := newRig(t, nil)
	r.settle()
	r.typed("/theme")
	r.key("enter")
	t.Log("\n" + r.screen())
	r.key("right")
	if r.m.th.Name != "light" && r.m.menu.items[r.m.menu.cur].id != "light" {
		t.Fatal("right should move to the next theme")
	}
	r.key("enter")
	if r.m.th.Name != "light" || r.m.scr != scChat {
		t.Fatalf("theme = %s", r.m.th.Name)
	}
	// the choice is remembered in config.toml
	deadline := time.Now().Add(5 * time.Second)
	for {
		if c, _ := config.Load(r.paths); c.Theme == "light" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("theme was not written to config.toml")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestItemsFromMessages(t *testing.T) {
	at := time.Now()
	msgs := []llm.Message{
		{Role: llm.User, At: at, Parts: []llm.Part{{Kind: llm.Text, Text: "[afk] The earlier conversation was compacted. Your summary of it:\n\nx"}}},
		{Role: llm.Assistant, At: at, Parts: []llm.Part{{Kind: llm.ToolCall, ID: "a", Name: "bash", Args: json.RawMessage(`{"command":"ls"}`)}}},
		llm.ToolResult("a", "file\n\n[afk] turn 3 | context 1k/2k 50%", false),
		{Role: llm.Assistant, At: at.Add(3 * time.Second), Parts: []llm.Part{{Kind: llm.Text, Text: "done"}}},
		{Role: llm.User, At: at.Add(4 * time.Second), Parts: []llm.Part{{Kind: llm.Text, Text: "next"}}},
	}
	items := itemsFromMessages(msgs)
	var kinds []kind
	for _, it := range items {
		kinds = append(kinds, it.kind)
	}
	want := []kind{kNotice, kWork, kAssistant, kUser, kWork}
	if len(kinds) != len(want) {
		t.Fatalf("kinds = %v", kinds)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("kinds = %v, want %v", kinds, want)
		}
	}
	if k := items[1].kids[0]; k.text != "ls" || strings.Join(k.out, "|") != "file" {
		t.Fatalf("bash item = %+v", k)
	}
}
