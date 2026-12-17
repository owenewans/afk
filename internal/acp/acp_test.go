package acp

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"iter"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/owenewans/afk/internal/auth"
	"github.com/owenewans/afk/internal/catalog"
	"github.com/owenewans/afk/internal/config"
	"github.com/owenewans/afk/internal/daemon"
	"github.com/owenewans/afk/internal/llm"
	"github.com/owenewans/afk/internal/rpc"
)

// fakeDriver simulates streaming thinking, text, bash tool calls, auto-naming,
// and slow/cancellable requests.
type fakeDriver struct {
	mu      sync.Mutex
	lastReq llm.Request
	slow    bool
}

func (f *fakeDriver) Stream(ctx context.Context, m llm.Model, a llm.Auth, r llm.Request) iter.Seq[llm.Event] {
	return func(yield func(llm.Event) bool) {
		if strings.HasPrefix(r.System, "You name coding-agent sessions") {
			msg := llm.Message{
				Role:   llm.Assistant,
				Origin: m.Origin(),
				Stop:   llm.StopEnd,
				Parts:  []llm.Part{{Kind: llm.Text, Text: `{"name": "Echo Hello", "icon": "terminal"}`}},
				Usage:  llm.Usage{Input: 50, Output: 10},
			}
			yield(llm.Event{Type: llm.EvDone, Message: &msg})
			return
		}

		f.mu.Lock()
		f.lastReq = r
		slow := f.slow
		f.mu.Unlock()

		if slow {
			yield(llm.Event{Type: llm.EvThinkingDelta, Delta: "thinking slowly..."})
			select {
			case <-ctx.Done():
				msg := llm.Message{Role: llm.Assistant, Origin: m.Origin(), Stop: llm.StopAborted}
				yield(llm.Event{Type: llm.EvError, Message: &msg})
				return
			case <-time.After(10 * time.Second):
			}
		}

		// First user turn without tool result yet -> call bash.
		last := r.Messages[len(r.Messages)-1]
		if last.Role == llm.User && strings.Contains(last.Text(), "run-bash") {
			yield(llm.Event{Type: llm.EvThinkingDelta, Delta: "let me run a command"})
			msg := llm.Message{
				Role:   llm.Assistant,
				Origin: m.Origin(),
				Stop:   llm.StopTool,
				Parts: []llm.Part{
					{Kind: llm.Thinking, Text: "let me run a command"},
					{Kind: llm.ToolCall, ID: "call_1", Name: "bash", Args: json.RawMessage(`{"command":"echo acp-ok"}`)},
				},
				Usage: llm.Usage{Input: 200, Output: 40},
			}
			yield(llm.Event{Type: llm.EvDone, Message: &msg})
			return
		}

		reply := "done!"
		if last.Role == llm.Tool {
			reply = "command finished"
		} else if last.Role == llm.User {
			reply = "got: " + last.Text()
		}
		yield(llm.Event{Type: llm.EvTextDelta, Delta: reply})
		msg := llm.Message{
			Role:   llm.Assistant,
			Origin: m.Origin(),
			Stop:   llm.StopEnd,
			Parts:  []llm.Part{{Kind: llm.Text, Text: reply}},
			Usage:  llm.Usage{Input: 300, Output: 20},
		}
		yield(llm.Event{Type: llm.EvDone, Message: &msg})
	}
}

type harness struct {
	t      *testing.T
	dir    string
	workdir string
	drv    *fakeDriver
	inW    *io.PipeWriter
	msgs   chan rpcMessage
	done   chan error
	cancel context.CancelFunc

	mu     sync.Mutex
	nextID int
	wait   map[string]chan rpcMessage
	notes  chan rpcMessage
}

func startHarness(t *testing.T) *harness {
	t.Helper()
	dir, err := os.MkdirTemp("", "afk-acp-test-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })

	workdir := filepath.Join(dir, "workspace")
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		t.Fatal(err)
	}

	paths := config.Paths{Home: dir}
	userModels := filepath.Join(dir, "models.json")
	modelsJSON := `[{
		"id":"test",
		"name":"Test Provider",
		"env":["TEST_KEY"],
		"models":[
			{"id":"m1","name":"Model One","window":100000,"reasoning":true,"efforts":["low","medium","high"],"price":{"in":1,"out":2},
				"endpoints":[{"api":"fake","base_url":"http://x"}],"rec":"fake"},
			{"id":"m2","name":"Model Two","window":64000,"reasoning":false,"price":{"in":0.5,"out":1},
				"endpoints":[{"api":"fake","base_url":"http://x"}],"rec":"fake"}
		]
	}]`
	if err := os.WriteFile(userModels, []byte(modelsJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.LoadWith(userModels, "")
	if err != nil {
		t.Fatal(err)
	}
	store := auth.NewStore(paths.Auth())
	if err := store.Set("test", auth.Credential{Type: "api_key", Key: "k"}); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Model = "test/m1"
	cfg.Thinking = "medium"
	drv := &fakeDriver{}
	d := daemon.New(paths, cfg, cat, store, map[string]llm.Driver{"fake": drv, "anthropic-messages": drv})

	ln, err := net.Listen("unix", paths.Socket())
	if err != nil {
		t.Fatal(err)
	}
	go rpc.Serve(ln, d.Handle, d.OnClose)
	t.Cleanup(func() { ln.Close() })

	inR, inW := io.Pipe()
	outR, outW := io.Pipe()

	ctx, cancel := context.WithCancel(context.Background())
	srv := New(Options{
		Paths: paths,
		Dial:  func() (*rpc.Client, error) { return rpc.Dial(paths.Socket()) },
	})

	h := &harness{
		t:       t,
		dir:     dir,
		workdir: workdir,
		drv:     drv,
		inW:     inW,
		done:    make(chan error, 1),
		cancel:  cancel,
		wait:    map[string]chan rpcMessage{},
		notes:   make(chan rpcMessage, 256),
	}

	go func() {
		err := srv.Serve(ctx, inR, outW)
		outW.Close()
		h.done <- err
	}()

	go func() {
		sc := bufio.NewScanner(outR)
		sc.Buffer(make([]byte, 1<<20), 16<<20)
		for sc.Scan() {
			var m rpcMessage
			if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
				continue
			}
			if m.Method != "" && len(m.ID) == 0 {
				h.notes <- m
				continue
			}
			key := canonicalID(m.ID)
			h.mu.Lock()
			ch := h.wait[key]
			delete(h.wait, key)
			h.mu.Unlock()
			if ch != nil {
				ch <- m
			}
		}
	}()

	t.Cleanup(func() {
		inW.Close()
		cancel()
		select {
		case <-h.done:
		case <-time.After(5 * time.Second):
			t.Errorf("server did not shut down cleanly")
		}
	})
	return h
}

func (h *harness) call(method string, params any) (json.RawMessage, *rpcError) {
	h.t.Helper()
	h.mu.Lock()
	h.nextID++
	id := h.nextID
	rawID, _ := json.Marshal(id)
	key := canonicalID(rawID)
	ch := make(chan rpcMessage, 1)
	h.wait[key] = ch
	h.mu.Unlock()

	rawParams, _ := json.Marshal(params)
	b, _ := json.Marshal(rpcMessage{JSONRPC: "2.0", ID: rawID, Method: method, Params: rawParams})
	if _, err := h.inW.Write(append(b, '\n')); err != nil {
		h.t.Fatal(err)
	}
	select {
	case resp := <-ch:
		if resp.Error != nil {
			return nil, resp.Error
		}
		rawRes, _ := json.Marshal(resp.Result)
		return rawRes, nil
	case <-time.After(10 * time.Second):
		h.t.Fatalf("timed out waiting for %s", method)
		return nil, nil
	}
}

func (h *harness) startCall(method string, params any) (json.RawMessage, <-chan rpcMessage) {
	h.t.Helper()
	h.mu.Lock()
	h.nextID++
	id := h.nextID
	rawID, _ := json.Marshal(id)
	key := canonicalID(rawID)
	ch := make(chan rpcMessage, 1)
	h.wait[key] = ch
	h.mu.Unlock()

	rawParams, _ := json.Marshal(params)
	b, _ := json.Marshal(rpcMessage{JSONRPC: "2.0", ID: rawID, Method: method, Params: rawParams})
	if _, err := h.inW.Write(append(b, '\n')); err != nil {
		h.t.Fatal(err)
	}
	return rawID, ch
}

func (h *harness) notify(method string, params any) {
	h.t.Helper()
	rawParams, _ := json.Marshal(params)
	b, _ := json.Marshal(rpcMessage{JSONRPC: "2.0", Method: method, Params: rawParams})
	if _, err := h.inW.Write(append(b, '\n')); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) drainUpdates(timeout time.Duration) []map[string]any {
	var out []map[string]any
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	for {
		select {
		case m := <-h.notes:
			if m.Method != "session/update" {
				continue
			}
			var n struct {
				SessionID string         `json:"sessionId"`
				Update    map[string]any `json:"update"`
			}
			if json.Unmarshal(m.Params, &n) == nil {
				n.Update["_sessionId"] = n.SessionID
				out = append(out, n.Update)
			}
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(50 * time.Millisecond)
		case <-timer.C:
			return out
		}
	}
}

func TestInitializeAndCapabilities(t *testing.T) {
	h := startHarness(t)

	// Even if client requests v2, server negotiates v1.
	raw, rpcErr := h.call("initialize", map[string]any{
		"protocolVersion": 2,
		"clientInfo":      map[string]any{"name": "zed", "version": "1.32.0"},
		"clientCapabilities": map[string]any{
			"session": map[string]any{"notices": map[string]any{}},
		},
	})
	if rpcErr != nil {
		t.Fatalf("initialize error: %+v", rpcErr)
	}
	var resp InitializeResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ProtocolVersion != 1 {
		t.Fatalf("got protocolVersion=%d, want 1", resp.ProtocolVersion)
	}
	if !resp.AgentCapabilities.LoadSession {
		t.Fatalf("expected loadSession=true")
	}
	if !resp.AgentCapabilities.PromptCapabilities.Image || !resp.AgentCapabilities.PromptCapabilities.EmbeddedContext {
		t.Fatalf("expected image & embeddedContext prompt capabilities")
	}
	if resp.AgentCapabilities.SessionCapabilities.List == nil ||
		resp.AgentCapabilities.SessionCapabilities.Options == nil ||
		resp.AgentCapabilities.SessionCapabilities.Title == nil ||
		resp.AgentCapabilities.SessionCapabilities.Resume == nil ||
		resp.AgentCapabilities.SessionCapabilities.Close == nil {
		t.Fatalf("expected all session capabilities advertised: %+v", resp.AgentCapabilities.SessionCapabilities)
	}
	if resp.AgentInfo == nil || resp.AgentInfo.Name != "afk" {
		t.Fatalf("unexpected agentInfo: %+v", resp.AgentInfo)
	}
}

func TestSessionLifecycleAndToolStreaming(t *testing.T) {
	h := startHarness(t)

	if _, err := h.call("initialize", map[string]any{"protocolVersion": 1}); err != nil {
		t.Fatalf("initialize: %+v", err)
	}

	// session/options
	optRaw, err := h.call("session/options", map[string]any{"cwd": h.workdir})
	if err != nil {
		t.Fatalf("session/options: %+v", err)
	}
	var optResp SessionOptionsResponse
	json.Unmarshal(optRaw, &optResp)
	if len(optResp.ConfigOptions) != 2 {
		t.Fatalf("want 2 config options (model + thinking), got %d: %+v", len(optResp.ConfigOptions), optResp.ConfigOptions)
	}

	// session/new
	newRaw, err := h.call("session/new", map[string]any{
		"cwd":        h.workdir,
		"mcpServers": []any{},
	})
	if err != nil {
		t.Fatalf("session/new: %+v", err)
	}
	var newResp NewSessionResponse
	json.Unmarshal(newRaw, &newResp)
	if newResp.SessionID == "" {
		t.Fatal("empty sessionId")
	}

	// Prompt that triggers thinking + bash tool call + text reply.
	promptRaw, err := h.call("session/prompt", map[string]any{
		"sessionId": newResp.SessionID,
		"prompt": []map[string]any{
			{"type": "text", "text": "please run-bash"},
		},
	})
	if err != nil {
		t.Fatalf("session/prompt: %+v", err)
	}
	var promptResp PromptResponse
	json.Unmarshal(promptRaw, &promptResp)
	if promptResp.StopReason != "end_turn" {
		t.Fatalf("stopReason=%q, want end_turn", promptResp.StopReason)
	}

	updates := h.drainUpdates(400 * time.Millisecond)
	var sawCmds, sawThought, sawTool, sawToolDone, sawText, sawUsage, sawTitle bool
	for _, u := range updates {
		switch u["sessionUpdate"] {
		case "available_commands_update":
			sawCmds = true
		case "agent_thought_chunk":
			sawThought = true
		case "tool_call":
			sawTool = true
			if u["kind"] != "execute" || u["status"] != "in_progress" {
				t.Errorf("unexpected tool_call: %+v", u)
			}
		case "tool_call_update":
			sawToolDone = true
			if u["status"] != "completed" {
				t.Errorf("unexpected tool_call_update status: %+v", u)
			}
			rawOut, _ := u["rawOutput"].(map[string]any)
			outStr, _ := rawOut["output"].(string)
			if !strings.Contains(outStr, "acp-ok") {
				t.Errorf("expected bash output acp-ok, got %q", outStr)
			}
			if strings.Contains(outStr, "[afk] turn ") {
				t.Errorf("expected meter line stripped from tool output, got %q", outStr)
			}
		case "agent_message_chunk":
			sawText = true
		case "usage_update":
			sawUsage = true
		case "session_info_update":
			if u["title"] == "echo hello" {
				sawTitle = true
			}
		}
	}
	if !sawCmds || !sawThought || !sawTool || !sawToolDone || !sawText || !sawUsage || !sawTitle {
		t.Fatalf("missing updates: cmds=%v thought=%v tool=%v toolDone=%v text=%v usage=%v title=%v\nall=%+v",
			sawCmds, sawThought, sawTool, sawToolDone, sawText, sawUsage, sawTitle, updates)
	}

	// session/list filtered by cwd
	listRaw, err := h.call("session/list", map[string]any{"cwd": h.workdir})
	if err != nil {
		t.Fatalf("session/list: %+v", err)
	}
	var listResp ListSessionsResponse
	json.Unmarshal(listRaw, &listResp)
	if len(listResp.Sessions) != 1 || listResp.Sessions[0].SessionID != newResp.SessionID {
		t.Fatalf("unexpected session/list: %+v", listResp.Sessions)
	}
	if listResp.Sessions[0].Title != "echo hello" {
		t.Fatalf("expected title 'Echo Hello', got %q", listResp.Sessions[0].Title)
	}

	// session/set_title
	titleRaw, err := h.call("session/set_title", map[string]any{
		"sessionId": newResp.SessionID,
		"title":     "  Renamed Thread  ",
	})
	if err != nil {
		t.Fatalf("session/set_title: %+v", err)
	}
	var titleResp SetSessionTitleResponse
	json.Unmarshal(titleRaw, &titleResp)
	if titleResp.Title != "Renamed Thread" {
		t.Fatalf("expected normalized title, got %q", titleResp.Title)
	}

	// session/set_config_option: switch thinking & switch to non-reasoning model
	cfgRaw, err := h.call("session/set_config_option", map[string]any{
		"sessionId": newResp.SessionID,
		"configId":  "thinking",
		"value":     "high",
	})
	if err != nil {
		t.Fatalf("set thinking: %+v", err)
	}
	var cfgResp SetConfigOptionResponse
	json.Unmarshal(cfgRaw, &cfgResp)
	if len(cfgResp.ConfigOptions) != 2 || cfgResp.ConfigOptions[1].CurrentValue != "high" {
		t.Fatalf("unexpected configOptions after thinking switch: %+v", cfgResp.ConfigOptions)
	}

	cfgRaw, err = h.call("session/set_config_option", map[string]any{
		"sessionId": newResp.SessionID,
		"configId":  "model",
		"value":     "test/m2",
	})
	if err != nil {
		t.Fatalf("set model: %+v", err)
	}
	json.Unmarshal(cfgRaw, &cfgResp)
	// m2 has reasoning=false so thinking option disappears.
	if len(cfgResp.ConfigOptions) != 1 || cfgResp.ConfigOptions[0].CurrentValue != "test/m2" {
		t.Fatalf("unexpected configOptions after model switch: %+v", cfgResp.ConfigOptions)
	}

	// session/load replays user, thinking, tool_call, tool_call_update, text BEFORE returning!
	h.drainUpdates(50 * time.Millisecond)
	_, err = h.call("session/load", map[string]any{
		"sessionId":  newResp.SessionID,
		"cwd":        h.workdir,
		"mcpServers": []any{},
	})
	if err != nil {
		t.Fatalf("session/load: %+v", err)
	}
	replayed := h.drainUpdates(100 * time.Millisecond)
	var rUser, rThought, rTool, rToolUp, rAgent bool
	for _, u := range replayed {
		switch u["sessionUpdate"] {
		case "user_message_chunk":
			rUser = true
		case "agent_thought_chunk":
			rThought = true
		case "tool_call":
			rTool = true
		case "tool_call_update":
			rToolUp = true
		case "agent_message_chunk":
			rAgent = true
		}
	}
	if !rUser || !rThought || !rTool || !rToolUp || !rAgent {
		t.Fatalf("incomplete replay: user=%v thought=%v tool=%v toolUp=%v agent=%v", rUser, rThought, rTool, rToolUp, rAgent)
	}

	// session/resume does NOT replay history.
	_, err = h.call("session/resume", map[string]any{
		"sessionId": newResp.SessionID,
		"cwd":       h.workdir,
	})
	if err != nil {
		t.Fatalf("session/resume: %+v", err)
	}
	resumed := h.drainUpdates(100 * time.Millisecond)
	for _, u := range resumed {
		if u["sessionUpdate"] == "user_message_chunk" || u["sessionUpdate"] == "agent_message_chunk" {
			t.Fatalf("session/resume should not replay history, got %+v", u)
		}
	}

	// session/close
	if _, err := h.call("session/close", map[string]any{"sessionId": newResp.SessionID}); err != nil {
		t.Fatalf("session/close: %+v", err)
	}
}

func TestPromptAttachmentsAndSlashCommands(t *testing.T) {
	h := startHarness(t)
	h.call("initialize", map[string]any{"protocolVersion": 1})
	raw, err := h.call("session/new", map[string]any{"cwd": h.workdir, "mcpServers": []any{}})
	if err != nil {
		t.Fatalf("session/new: %+v", err)
	}
	var newResp NewSessionResponse
	json.Unmarshal(raw, &newResp)
	h.drainUpdates(50 * time.Millisecond)

	// Send text + embedded resource + image block.
	imgData := base64.StdEncoding.EncodeToString([]byte("fake-png-bytes"))
	resText := "package main\nfunc main() {}"
	_, err = h.call("session/prompt", map[string]any{
		"sessionId": newResp.SessionID,
		"prompt": []map[string]any{
			{"type": "text", "text": "inspect this"},
			{"type": "resource", "resource": map[string]any{"uri": "file:///tmp/main.go", "text": resText}},
			{"type": "image", "mimeType": "image/png", "data": imgData},
		},
	})
	if err != nil {
		t.Fatalf("prompt with attachments: %+v", err)
	}

	h.drv.mu.Lock()
	req := h.drv.lastReq
	h.drv.mu.Unlock()
	if len(req.Messages) == 0 {
		t.Fatal("driver saw no messages")
	}
	userMsg := req.Messages[0]
	if !strings.Contains(userMsg.Text(), "inspect this") || !strings.Contains(userMsg.Text(), "package main") {
		t.Fatalf("expected text and embedded resource in prompt, got %q", userMsg.Text())
	}
	var hasFile bool
	for _, p := range userMsg.Parts {
		if p.Kind == llm.File && strings.HasSuffix(p.Text, ".png") {
			hasFile = true
			if b, e := os.ReadFile(p.Text); e != nil || string(b) != "fake-png-bytes" {
				t.Fatalf("uploaded image mismatch: err=%v data=%q", e, string(b))
			}
		}
	}
	if !hasFile {
		t.Fatalf("expected uploaded image file part in %+v", userMsg.Parts)
	}

	// /usage slash command works locally without calling the LLM.
	h.drainUpdates(100 * time.Millisecond)
	pRaw, err := h.call("session/prompt", map[string]any{
		"sessionId": newResp.SessionID,
		"prompt":    []map[string]any{{"type": "text", "text": "/usage"}},
	})
	if err != nil {
		t.Fatalf("/usage error: %+v", err)
	}
	var pResp PromptResponse
	json.Unmarshal(pRaw, &pResp)
	if pResp.StopReason != "end_turn" {
		t.Fatalf("want end_turn for /usage, got %q", pResp.StopReason)
	}
	updates := h.drainUpdates(100 * time.Millisecond)
	if len(updates) == 0 || updates[0]["sessionUpdate"] != "agent_message_chunk" {
		t.Fatalf("expected agent_message_chunk from /usage, got %+v", updates)
	}
}

func TestCancelDuringPrompt(t *testing.T) {
	h := startHarness(t)
	h.call("initialize", map[string]any{"protocolVersion": 1})
	raw, err := h.call("session/new", map[string]any{"cwd": h.workdir, "mcpServers": []any{}})
	if err != nil {
		t.Fatalf("session/new: %+v", err)
	}
	var newResp NewSessionResponse
	json.Unmarshal(raw, &newResp)
	h.drainUpdates(50 * time.Millisecond)

	h.drv.mu.Lock()
	h.drv.slow = true
	h.drv.mu.Unlock()

	_, respCh := h.startCall("session/prompt", map[string]any{
		"sessionId": newResp.SessionID,
		"prompt":    []map[string]any{{"type": "text", "text": "take forever"}},
	})

	// Wait until streaming has started, then send session/cancel.
	deadline := time.After(3 * time.Second)
	for {
		select {
		case m := <-h.notes:
			if m.Method == "session/update" {
				goto cancelNow
			}
		case <-deadline:
			t.Fatal("never saw thinking chunk from slow prompt")
		}
	}
cancelNow:
	h.notify("session/cancel", map[string]any{"sessionId": newResp.SessionID})

	select {
	case resp := <-respCh:
		if resp.Error != nil {
			t.Fatalf("unexpected error on cancelled prompt: %+v", resp.Error)
		}
		b, _ := json.Marshal(resp.Result)
		var pr PromptResponse
		json.Unmarshal(b, &pr)
		if pr.StopReason != "cancelled" {
			t.Fatalf("got stopReason=%q, want cancelled", pr.StopReason)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for cancelled prompt response")
	}
}

func TestErrors(t *testing.T) {
	h := startHarness(t)
	h.call("initialize", map[string]any{"protocolVersion": 1})

	// Unknown method -> -32601
	if _, err := h.call("does/not_exist", nil); err == nil || err.Code != codeMethodNotFound {
		t.Fatalf("expected -32601, got %+v", err)
	}
	// Relative cwd -> -32602
	if _, err := h.call("session/new", map[string]any{"cwd": "relative/path", "mcpServers": []any{}}); err == nil || err.Code != codeInvalidParams {
		t.Fatalf("expected -32602 for relative cwd, got %+v", err)
	}
	// Unknown session -> -32002
	if _, err := h.call("session/load", map[string]any{"sessionId": "nope", "cwd": h.workdir, "mcpServers": []any{}}); err == nil || err.Code != codeNotFound {
		t.Fatalf("expected -32002 for unknown session, got %+v", err)
	}
	// Empty title -> -32602
	if _, err := h.call("session/set_title", map[string]any{"sessionId": "nope", "title": "   "}); err == nil || err.Code != codeInvalidParams {
		t.Fatalf("expected -32602 for empty title, got %+v", err)
	}
}

func TestInitialConfigOptionsAndCancelRequest(t *testing.T) {
	h := startHarness(t)
	h.call("initialize", map[string]any{"protocolVersion": 1})

	// Duplicate configId must be rejected with -32602.
	_, err := h.call("session/new", map[string]any{
		"cwd":        h.workdir,
		"mcpServers": []any{},
		"configOptions": []map[string]any{
			{"configId": "model", "value": "test/m2"},
			{"configId": "model", "value": "test/m1"},
		},
	})
	if err == nil || err.Code != codeInvalidParams {
		t.Fatalf("expected -32602 for duplicate configId, got %+v", err)
	}

	// Valid initial configOptions sets model & thinking.
	raw, err := h.call("session/new", map[string]any{
		"cwd":        h.workdir,
		"mcpServers": []any{},
		"configOptions": []map[string]any{
			{"configId": "model", "value": "test/m1"},
			{"configId": "thinking", "value": "low"},
			{"configId": "unknown_opt", "value": "ignored"},
		},
	})
	if err != nil {
		t.Fatalf("session/new with configOptions: %+v", err)
	}
	var nr NewSessionResponse
	json.Unmarshal(raw, &nr)
	if len(nr.ConfigOptions) != 2 || nr.ConfigOptions[0].CurrentValue != "test/m1" || nr.ConfigOptions[1].CurrentValue != "low" {
		t.Fatalf("unexpected initial configOptions: %+v", nr.ConfigOptions)
	}
	h.drainUpdates(50 * time.Millisecond)

	// Cancel via $/cancel_request using the prompt's JSON-RPC request ID.
	h.drv.mu.Lock()
	h.drv.slow = true
	h.drv.mu.Unlock()

	reqID, respCh := h.startCall("session/prompt", map[string]any{
		"sessionId": nr.SessionID,
		"prompt":    []map[string]any{{"type": "text", "text": "slow"}},
	})
	deadline := time.After(3 * time.Second)
	for {
		select {
		case m := <-h.notes:
			if m.Method == "session/update" {
				goto cancelReq
			}
		case <-deadline:
			t.Fatal("never saw thinking chunk")
		}
	}
cancelReq:
	h.notify("$/cancel_request", map[string]any{"requestId": json.RawMessage(reqID)})
	select {
	case resp := <-respCh:
		if resp.Error != nil {
			t.Fatalf("unexpected error: %+v", resp.Error)
		}
		b, _ := json.Marshal(resp.Result)
		var pr PromptResponse
		json.Unmarshal(b, &pr)
		if pr.StopReason != "cancelled" {
			t.Fatalf("got stopReason=%q, want cancelled", pr.StopReason)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for $/cancel_request response")
	}
}
