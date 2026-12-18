package daemon

import (
	"context"
	"encoding/json"
	"iter"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/owenewans/afk/internal/agent"
	"github.com/owenewans/afk/internal/auth"
	"github.com/owenewans/afk/internal/catalog"
	"github.com/owenewans/afk/internal/config"
	"github.com/owenewans/afk/internal/llm"
	"github.com/owenewans/afk/internal/proto"
	"github.com/owenewans/afk/internal/rpc"
)

// fakeModel answers the namer with JSON and everything else with a bash call
// followed by a final answer.
type fakeModel struct{}

func (fakeModel) Stream(ctx context.Context, m llm.Model, a llm.Auth, r llm.Request) iter.Seq[llm.Event] {
	return func(yield func(llm.Event) bool) {
		msg := llm.Message{Role: llm.Assistant, Origin: m.Origin(), Stop: llm.StopEnd, Usage: llm.Usage{Input: 100, Output: 5}}
		switch {
		case strings.HasPrefix(r.System, "You name coding-agent sessions"):
			msg.Parts = []llm.Part{{Kind: llm.Text, Text: `sure: {"name": "Fix The Parser", "icon": "bug"}`}}
		case len(r.Messages) == 1:
			msg.Stop = llm.StopTool
			msg.Parts = []llm.Part{{Kind: llm.ToolCall, ID: "c1", Name: "bash", Args: json.RawMessage(`{"command":"echo from-bash"}`)}}
		default:
			msg.Parts = []llm.Part{{Kind: llm.Text, Text: "all done"}}
		}
		yield(llm.Event{Type: llm.EvDone, Message: &msg})
	}
}

type env struct {
	d      *Daemon
	client *rpc.Client
}

func setup(t *testing.T) env {
	t.Helper()
	dir, err := os.MkdirTemp("", "afkt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	paths := config.Paths{Home: dir}

	userModels := filepath.Join(dir, "models.json")
	os.WriteFile(userModels, []byte(`[{"id":"test","name":"Test","env":["TEST_KEY"],"models":[{"id":"m1","name":"M1","window":100000,
		"endpoints":[{"api":"fake","base_url":"http://x"}],"rec":"fake"}]}]`), 0o600)
	cat, err := catalog.LoadWith(userModels, "")
	if err != nil {
		t.Fatal(err)
	}
	store := auth.NewStore(paths.Auth())
	store.Set("test", auth.Credential{Type: "api_key", Key: "k"})

	cfg := config.Default()
	cfg.Model = "test/m1"
	d := New(paths, cfg, cat, store, map[string]llm.Driver{"fake": fakeModel{}, "anthropic-messages": fakeModel{}})

	l, err := net.Listen("unix", paths.Socket())
	if err != nil {
		t.Fatal(err)
	}
	go rpc.Serve(l, d.Handle, d.OnClose)
	t.Cleanup(func() { l.Close() })
	cl, err := rpc.Dial(paths.Socket())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cl.Close() })
	return env{d, cl}
}

func call[T any](t *testing.T, c *rpc.Client, method string, params any) T {
	t.Helper()
	var out T
	if err := c.Call(context.Background(), method, params, &out); err != nil {
		t.Fatalf("%s: %v", method, err)
	}
	return out
}

func waitFor(t *testing.T, c *rpc.Client, what string, ok func(rpc.Msg) bool) {
	t.Helper()
	timeout := time.After(15 * time.Second)
	for {
		select {
		case m := <-c.Notifications():
			if ok(m) {
				return
			}
		case <-timeout:
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func TestSessionLifecycleOverTheSocket(t *testing.T) {
	e := setup(t)
	if call[proto.PingResult](t, e.client, proto.MPing, nil).Busy {
		t.Fatal("ping")
	}

	info := call[proto.SessionInfo](t, e.client, proto.MSessionNew, proto.NewParams{Workdir: t.TempDir()})
	if info.Provider != "test" || info.Model != "m1" || info.Name != "" {
		t.Fatalf("new session = %+v", info)
	}

	call[proto.AttachResult](t, e.client, proto.MSessionAttach, proto.IDParams{ID: info.ID})
	call[any](t, e.client, proto.MSend, proto.SendParams{ID: info.ID, Text: "please fix the parser"})

	var sawTool bool
	waitFor(t, e.client, "idle", func(m rpc.Msg) bool {
		if m.Method != proto.NEvent {
			return false
		}
		var n proto.EventNote
		json.Unmarshal(m.Params, &n)
		if n.Event.Type == "tool_result" && strings.Contains(n.Event.Text, "from-bash") {
			sawTool = true
		}
		return n.Event.Type == "idle"
	})
	if !sawTool {
		t.Fatal("the bash result must stream to the attached client")
	}

	// the session names itself and every client hears about it
	var named proto.SessionInfo
	waitFor(t, e.client, "a name", func(m rpc.Msg) bool {
		if m.Method != proto.NChanged {
			return false
		}
		json.Unmarshal(m.Params, &named)
		return named.Name != ""
	})
	if named.Name != "fix the parser" || named.Icon != "bug" {
		t.Fatalf("named = %+v", named)
	}

	list := call[[]proto.SessionInfo](t, e.client, proto.MSessionList, nil)
	if len(list) != 1 || list[0].Name != "fix the parser" || list[0].Meter.Turn != 2 {
		t.Fatalf("list = %+v", list)
	}

	// detach, come back: the whole conversation is there
	call[any](t, e.client, proto.MSessionDetach, nil)
	res := call[proto.AttachResult](t, e.client, proto.MSessionAttach, proto.IDParams{ID: info.ID})
	if len(res.Messages) != 4 || res.Messages[3].Text() != "all done" {
		t.Fatalf("messages = %d", len(res.Messages))
	}

	// compaction from the CLI side of things
	if err := e.client.Call(context.Background(), proto.MCompact, proto.CompactParams{ID: info.ID, Summary: "fixed it", Keep: 1}, nil); err != nil {
		t.Fatal(err)
	}
	res = call[proto.AttachResult](t, e.client, proto.MSessionAttach, proto.IDParams{ID: info.ID})
	if len(res.Messages) != 2 || !strings.Contains(res.Messages[0].Text(), "fixed it") {
		t.Fatalf("after compact: %d messages", len(res.Messages))
	}
}

func TestSecondClientSeesSessionsAndSurvivesDisconnects(t *testing.T) {
	e := setup(t)
	info := call[proto.SessionInfo](t, e.client, proto.MSessionNew, proto.NewParams{Workdir: t.TempDir()})
	e.client.Close()

	c2, err := rpc.Dial(e.d.Paths.Socket())
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	list := call[[]proto.SessionInfo](t, c2, proto.MSessionList, nil)
	if len(list) != 1 || list[0].ID != info.ID {
		t.Fatalf("list = %+v", list)
	}
}

func TestErrorsAreReported(t *testing.T) {
	e := setup(t)
	for _, tc := range []struct {
		method string
		params any
	}{
		{proto.MSend, proto.SendParams{ID: "nope", Text: "x"}},
		{proto.MSessionNew, proto.NewParams{Provider: "test", Model: "missing"}},
		{"bogus", nil},
		{proto.MAuthSet, proto.AuthSetParams{Provider: "nope", Key: "k"}},
	} {
		if err := e.client.Call(context.Background(), tc.method, tc.params, nil); err == nil {
			t.Errorf("%s should fail", tc.method)
		}
	}
}

func TestAuthAndModelListing(t *testing.T) {
	e := setup(t)
	ms := call[[]proto.ProviderModels](t, e.client, proto.MModels, nil)
	found := false
	for _, p := range ms {
		if p.ID == "test" && len(p.Models) == 1 {
			found = true
		}
	}
	if !found {
		t.Fatalf("models = %+v", ms)
	}
	if err := e.client.Call(context.Background(), proto.MAuthSet, proto.AuthSetParams{Provider: "anthropic", Key: "sk-x"}, nil); err != nil {
		t.Fatal(err)
	}
	ap := call[[]proto.AuthProvider](t, e.client, proto.MAuthList, nil)
	var got, acc proto.AuthProvider
	for _, p := range ap {
		if p.ID == "anthropic" && !p.Account {
			got = p
		}
		if p.ID == "anthropic" && p.Account {
			acc = p
		}
	}
	if !got.Has || !got.Stored {
		t.Fatalf("anthropic = %+v", got)
	}
	if acc.Name != "Claude" || acc.Has { // an API key is not a Claude sign-in
		t.Fatalf("claude account = %+v", acc)
	}
	st, _ := os.Stat(e.d.Paths.Auth())
	if st.Mode().Perm() != 0o600 {
		t.Fatalf("auth.json mode = %v", st.Mode().Perm())
	}
}

func TestParseName(t *testing.T) {
	n, i, ok := ParseName("Here you go:\n```json\n{\"name\":\"  Catalog Sync \",\"icon\":\"DB\"}\n```")
	if !ok || n != "catalog sync" || i != "db" {
		t.Fatalf("%q %q %v", n, i, ok)
	}
	if _, i, _ := ParseName(`{"name":"x","icon":"unicorn"}`); i != "cog" {
		t.Fatalf("unknown icons fall back to cog, got %q", i)
	}
	if _, _, ok := ParseName("no json"); ok {
		t.Fatal("garbage must not parse")
	}
}

var _ = agent.Event{}

func TestSwitchingSessionsFastSendsNoResync(t *testing.T) {
	e := setup(t)
	a := call[proto.SessionInfo](t, e.client, proto.MSessionNew, proto.NewParams{Workdir: t.TempDir()})
	b := call[proto.SessionInfo](t, e.client, proto.MSessionNew, proto.NewParams{Workdir: t.TempDir()})
	for i := 0; i < 400; i++ {
		id := a.ID
		if i%3 == 1 {
			id = b.ID
		}
		call[proto.AttachResult](t, e.client, proto.MSessionAttach, proto.IDParams{ID: id})
	}
	quiet := time.After(500 * time.Millisecond)
	for {
		select {
		case m := <-e.client.Notifications():
			var n proto.EventNote
			json.Unmarshal(m.Params, &n)
			if m.Method == proto.NEvent && n.Event.Type == "resync" {
				t.Fatal("a session that was merely switched away from must not ask for a resync")
			}
		case <-quiet:
			return
		}
	}
}

func TestPinnedAndRunningSessionsComeFirst(t *testing.T) {
	e := setup(t)
	a := call[proto.SessionInfo](t, e.client, proto.MSessionNew, proto.NewParams{Workdir: t.TempDir()})
	time.Sleep(1100 * time.Millisecond) // Updated is in seconds
	b := call[proto.SessionInfo](t, e.client, proto.MSessionNew, proto.NewParams{Workdir: t.TempDir()})
	order := func() []string {
		var ids []string
		for _, s := range call[[]proto.SessionInfo](t, e.client, proto.MSessionList, nil) {
			ids = append(ids, s.ID)
		}
		return ids
	}
	if got := order(); len(got) != 2 || got[0] != b.ID {
		t.Fatalf("the latest comes first: %v", got)
	}

	// a session that is not loaded is pinned through its meta.json, and survives
	e.d.mu.Lock()
	delete(e.d.live, a.ID)
	e.d.mu.Unlock()
	call[any](t, e.client, proto.MPin, proto.PinParams{ID: a.ID, Pinned: true})
	waitFor(t, e.client, "the pin to be announced", func(m rpc.Msg) bool {
		var si proto.SessionInfo
		return m.Method == proto.NChanged && json.Unmarshal(m.Params, &si) == nil && si.ID == a.ID && si.Pinned
	})
	if got := order(); got[0] != a.ID {
		t.Fatalf("pinned comes first: %v", got)
	}
	if m, _ := e.d.readMeta(a.ID); !m.Pinned {
		t.Fatal("the pin is not saved")
	}

	// a session at work comes before a pinned one and is announced as running
	call[proto.AttachResult](t, e.client, proto.MSessionAttach, proto.IDParams{ID: b.ID})
	call[any](t, e.client, proto.MSend, proto.SendParams{ID: b.ID, Text: "go"})
	waitFor(t, e.client, "a running session to be announced", func(m rpc.Msg) bool {
		var si proto.SessionInfo
		return m.Method == proto.NChanged && json.Unmarshal(m.Params, &si) == nil && si.ID == b.ID && si.Running
	})

	sorted := []proto.SessionInfo{{ID: "old", Updated: 1}, {ID: "pin", Pinned: true, Updated: 2}, {ID: "run", Running: true, Updated: 0}, {ID: "new", Updated: 9}}
	proto.SortSessions(sorted)
	var ids []string
	for _, s := range sorted {
		ids = append(ids, s.ID)
	}
	if strings.Join(ids, " ") != "run pin new old" {
		t.Fatalf("order = %v", ids)
	}
}

type captureAuthDriver struct {
	got chan llm.Auth
}

func (c captureAuthDriver) Stream(ctx context.Context, m llm.Model, a llm.Auth, r llm.Request) iter.Seq[llm.Event] {
	return func(yield func(llm.Event) bool) {
		if !strings.HasPrefix(r.System, "You name coding-agent sessions") {
			select {
			case c.got <- a:
			default:
			}
		}
		msg := llm.Message{Role: llm.Assistant, Origin: m.Origin(), Stop: llm.StopEnd,
			Parts: []llm.Part{{Kind: llm.Text, Text: "ok"}}}
		yield(llm.Event{Type: llm.EvDone, Message: &msg})
	}
}

func TestSetModelUsesNewProviderAuth(t *testing.T) {
	e := setup(t)
	e.d.Store.Set("anthropic", auth.Credential{Type: "oauth", Access: "claude-tok"})
	capDrv := captureAuthDriver{got: make(chan llm.Auth, 4)}
	e.d.Drivers["anthropic-messages"] = capDrv

	s := call[proto.SessionInfo](t, e.client, proto.MSessionNew, proto.NewParams{Workdir: t.TempDir()})
	call[proto.AttachResult](t, e.client, proto.MSessionAttach, proto.IDParams{ID: s.ID})
	call[any](t, e.client, proto.MSetModel, proto.ModelParams{ID: s.ID, Provider: "anthropic", Model: "claude-sonnet-4-6"})
	call[any](t, e.client, proto.MSend, proto.SendParams{ID: s.ID, Text: "hi"})

	select {
	case got := <-capDrv.got:
		if got.Bearer != "claude-tok" || got.APIKey != "" {
			t.Fatalf("after switching provider, got auth %+v, want claude oauth token", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for switched provider call")
	}
}

func TestUnseenSyncsAcrossClients(t *testing.T) {
	e := setup(t)
	other, err := rpc.Dial(e.d.Paths.Socket())
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	// register other as a peer
	call[[]proto.SessionInfo](t, other, proto.MSessionList, nil)

	s := call[proto.SessionInfo](t, e.client, proto.MSessionNew, proto.NewParams{Workdir: t.TempDir()})
	call[any](t, e.client, proto.MSend, proto.SendParams{ID: s.ID, Text: "go"})

	waitFor(t, other, "finished session marked unseen", func(m rpc.Msg) bool {
		var si proto.SessionInfo
		return m.Method == proto.NChanged && json.Unmarshal(m.Params, &si) == nil && si.ID == s.ID && !si.Running && si.Unseen
	})
	if m, _ := e.d.readMeta(s.ID); !m.Unseen {
		t.Fatal("unseen was not saved to meta.json")
	}

	// marking seen from one client broadcasts unseen=false to the other client
	call[any](t, e.client, proto.MSeen, proto.IDParams{ID: s.ID})
	waitFor(t, other, "seen broadcast", func(m rpc.Msg) bool {
		var si proto.SessionInfo
		return m.Method == proto.NChanged && json.Unmarshal(m.Params, &si) == nil && si.ID == s.ID && !si.Unseen
	})
	if m, _ := e.d.readMeta(s.ID); m.Unseen {
		t.Fatal("seen was not saved to meta.json")
	}

	// also works when the session is not loaded in d.live
	e.d.mu.Lock()
	delete(e.d.live, s.ID)
	m, _ := e.d.readMeta(s.ID)
	m.Unseen = true
	e.d.writeMeta(s.ID, m)
	e.d.mu.Unlock()
	call[any](t, e.client, proto.MSeen, proto.IDParams{ID: s.ID})
	waitFor(t, other, "unloaded seen broadcast", func(m rpc.Msg) bool {
		var si proto.SessionInfo
		return m.Method == proto.NChanged && json.Unmarshal(m.Params, &si) == nil && si.ID == s.ID && !si.Unseen
	})
}
