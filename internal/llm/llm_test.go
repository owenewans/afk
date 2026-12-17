package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func init() { BackoffBase = time.Millisecond }

func collect(t *testing.T, seq func(func(Event) bool)) (events []Event, final *Message) {
	t.Helper()
	for ev := range seq {
		events = append(events, ev)
		if ev.Type == EvDone || ev.Type == EvError {
			final = ev.Message
		}
	}
	if final == nil {
		t.Fatal("stream ended without a terminal event")
	}
	return
}

func sse(w http.ResponseWriter, chunks ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, c := range chunks {
		fmt.Fprintf(w, "data: %s\n\n", c)
	}
}

func TestOpenAIStreamsTextAndToolCall(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &got)
		if r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("auth header = %q", r.Header.Get("Authorization"))
		}
		sse(w,
			`{"choices":[{"delta":{"content":"Hel"}}]}`,
			`{"choices":[{"delta":{"content":"lo"}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"bash","arguments":"{\"command\":"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"ls\"}"}}]},"finish_reason":"tool_calls"}]}`,
			`{"choices":[],"usage":{"prompt_tokens":100,"completion_tokens":20,"prompt_tokens_details":{"cached_tokens":60}}}`,
			`[DONE]`)
	}))
	defer srv.Close()

	m := Model{ID: "x", Provider: "p", API: "openai-completions", BaseURL: srv.URL, MaxOutput: 1000}
	d := &OpenAICompletions{HTTP: srv.Client()}
	evs, msg := collect(t, d.Stream(context.Background(), m, Auth{APIKey: "k"}, Request{
		System: "sys", Messages: []Message{UserText("hi")},
		Tools: []ToolSpec{{Name: "bash", Description: "run"}},
	}))

	if msg.Stop != StopTool || msg.Text() != "Hello" {
		t.Fatalf("stop=%s text=%q", msg.Stop, msg.Text())
	}
	calls := msg.ToolCalls()
	if len(calls) != 1 || calls[0].Name != "bash" || string(calls[0].Args) != `{"command":"ls"}` {
		t.Fatalf("bad tool call: %+v", calls)
	}
	if msg.Usage != (Usage{Input: 40, CacheRead: 60, Output: 20}) {
		t.Fatalf("usage = %+v", msg.Usage)
	}
	if evs[len(evs)-1].Type != EvDone {
		t.Fatal("last event must be done")
	}
	if got["stream"] != true || got["max_tokens"].(float64) != 1000 {
		t.Fatalf("request body = %v", got)
	}
}

func TestAnthropicStreamsThinkingAndTool(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &got)
		if r.Header.Get("x-api-key") != "k" {
			t.Errorf("x-api-key = %q", r.Header.Get("x-api-key"))
		}
		sse(w,
			`{"type":"message_start","message":{"usage":{"input_tokens":10,"cache_read_input_tokens":90,"cache_creation_input_tokens":5}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"thinking"}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"hm"}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"SIG"}}`,
			`{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"toolu_1","name":"bash"}}`,
			`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"command\":\"pwd\"}"}}`,
			`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":33}}`,
			`{"type":"message_stop"}`)
	}))
	defer srv.Close()

	m := Model{ID: "claude", Provider: "anthropic", API: "anthropic-messages", BaseURL: srv.URL, Reasoning: true, MaxOutput: 20000}
	d := &AnthropicMessages{HTTP: srv.Client()}
	_, msg := collect(t, d.Stream(context.Background(), m, Auth{APIKey: "k"}, Request{
		System: "sys", Messages: []Message{UserText("hi")}, Thinking: LevelMedium,
		Tools: []ToolSpec{{Name: "bash"}},
	}))

	if msg.Stop != StopTool || msg.Parts[0].Kind != Thinking || msg.Parts[0].Signature != "SIG" {
		t.Fatalf("message = %+v", msg)
	}
	if msg.Usage != (Usage{Input: 10, CacheRead: 90, CacheWrite: 5, Output: 33}) {
		t.Fatalf("usage = %+v", msg.Usage)
	}
	if th, _ := got["thinking"].(map[string]any); th["budget_tokens"].(float64) != 8192 {
		t.Fatalf("thinking = %v", got["thinking"])
	}
	// cache breakpoints: system, last tool, last message block
	sys := got["system"].([]any)[0].(map[string]any)
	if sys["cache_control"] == nil {
		t.Fatal("system prompt must carry cache_control")
	}
}

func TestAnthropicOAuthSendsClaudeCodeIdentity(t *testing.T) {
	var got map[string]any
	var hdr http.Header
	var rawBody []byte
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawBody, _ = io.ReadAll(r.Body)
		got = nil
		json.Unmarshal(rawBody, &got)
		hdr, path = r.Header, r.URL.Path+"?"+r.URL.RawQuery
		w.Header().Set("Request-Id", "req_prev")
		sse(w, `{"type":"message_start","message":{"id":"msg_prev","usage":{}}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"t1","name":"`+newClaudeAliases([]string{"bash"}).upstream("bash")+`"}}`,
			`{"type":"message_delta","delta":{"stop_reason":"tool_use"}}`, `{"type":"message_stop"}`)
	}))
	defer srv.Close()
	d := &AnthropicMessages{HTTP: srv.Client()}
	m := Model{ID: "claude-opus-5-5", API: "anthropic-messages", BaseURL: srv.URL + "/v1", Reasoning: true,
		Efforts: []string{"low", "medium", "high", "xhigh", "max"}, MaxOutput: 128000}
	req := Request{System: "mine", SessionID: "s1", Thinking: LevelHigh, Tools: []ToolSpec{{Name: "bash"}},
		Messages: []Message{UserText("hello, how are you today?")}}
	_, msg := collect(t, d.Stream(context.Background(), m, Auth{Bearer: "tok", Extra: map[string]string{"account_uuid": "acc-1"}}, req))

	if path != "/v1/messages?beta=true" {
		t.Errorf("path = %q", path)
	}
	if calls := msg.ToolCalls(); len(calls) != 1 || calls[0].Name != "bash" {
		t.Errorf("tool name must come back as afk's: %+v", msg.Parts)
	}
	sys := got["system"].([]any)
	text := func(v any) string { return v.(map[string]any)["text"].(string) }
	if len(sys) != 2 || !strings.HasPrefix(text(sys[0]), "x-anthropic-billing-header: cc_version="+ClaudeCLIVersion+".") ||
		strings.Contains(text(sys[0]), "cch=00000") || !strings.Contains(text(sys[0]), "cc_prompt_index=0; cc_turn_index=1;") ||
		text(sys[1]) != OAuthIdentity {
		t.Fatalf("system = %v", sys)
	}
	if strings.Contains(string(rawBody), `"text":"mine"`) && strings.Index(string(rawBody), `"mine"`) > strings.Index(string(rawBody), `"system":`) {
		t.Fatal("the caller prompt must not be a top-level system block")
	}
	msgs := got["messages"].([]any)
	first := msgs[0].(map[string]any)["content"].([]any)
	if !strings.HasPrefix(text(first[0]), "<system-reminder>\nAs you answer") || text(first[1]) != "hello, how are you today?" {
		t.Fatalf("first user message = %v", first)
	}
	if s := msgs[1].(map[string]any); s["role"] != "system" || text(s["content"].([]any)[0]) != "mine" {
		t.Fatalf("caller prompt turn = %v", s)
	}
	if !strings.Contains(string(rawBody), `"cache_control":{"type":"ephemeral","ttl":"1h"}`) || strings.Contains(string(rawBody), `\u003c`) {
		t.Error("1h breakpoints and unescaped text expected")
	}
	if strings.Index(string(rawBody), `"model"`) != 1 || strings.Index(string(rawBody), `"messages"`) > strings.Index(string(rawBody), `"system"`) {
		t.Error("key order")
	}
	th := got["thinking"].(map[string]any)
	if th["type"] != "adaptive" || th["display"] != "updates" || got["output_config"].(map[string]any)["effort"] != "high" ||
		got["context_management"] == nil {
		t.Errorf("thinking = %v %v", got["thinking"], got["output_config"])
	}
	tool := got["tools"].([]any)[0].(map[string]any)["name"].(string)
	if !strings.HasPrefix(tool, "mcp__") {
		t.Errorf("tool = %q", tool)
	}
	var uid map[string]string
	json.Unmarshal([]byte(got["metadata"].(map[string]any)["user_id"].(string)), &uid)
	if uid["account_uuid"] != "acc-1" || len(uid["device_id"]) != 64 || uid["session_id"] != hdr.Get("X-Claude-Code-Session-Id") {
		t.Errorf("user_id = %v", uid)
	}
	for k, v := range map[string]string{
		"Authorization": "Bearer tok", "User-Agent": ClaudeCLIUserAgent, "X-App": "cli",
		"Anthropic-Version": "2023-06-01", "Anthropic-Dangerous-Direct-Browser-Access": "true",
		"X-Stainless-Lang": "js", "X-Stainless-Runtime": "node", "X-Claude-1P-Request-Class": "main",
		"X-Claude-Code-Request-Class": "main", "X-Claude-Code-Sandy-Plover": "[]",
	} {
		if hdr.Get(k) != v {
			t.Errorf("header %s = %q, want %q", k, hdr.Get(k), v)
		}
	}
	if !strings.Contains(text(sys[0]), "cc_prompt_id="+hdr.Get("X-Claude-Code-Prompt-Id")+";") {
		t.Error("prompt id differs between header and billing block")
	}
	if b := hdr.Get("Anthropic-Beta"); b != claudeBetas(m.ID, map[string]any{"thinking": jobj{{"type", "adaptive"}, {"display", "updates"}}, "diagnostics": jobj{}}) {
		t.Errorf("beta = %q", b)
	}
	// the signature in the sent body must be the one we compute ourselves
	want := signClaudeBody([]byte(strings.Replace(string(rawBody), cchOf(rawBody), "00000", 1)))
	if string(want) != string(rawBody) {
		t.Error("cch does not verify")
	}

	// the next request of the session carries the previous ids
	req.Messages = append(req.Messages, *msg, ToolResult("t1", "ok", false))
	collect(t, d.Stream(context.Background(), m, Auth{Bearer: "tok"}, req))
	if !strings.Contains(string(rawBody), "cc_prev_req=req_prev;") || !strings.Contains(string(rawBody), `"previous_message_id":"msg_prev"`) ||
		!strings.Contains(string(rawBody), "cc_prompt_index=0; cc_turn_index=2;") {
		t.Errorf("second request: %s", rawBody)
	}
}

func TestAnthropicOAuthLegacyModelGetsSystemReminder(t *testing.T) {
	b, _, _, _ := (&AnthropicMessages{}).oauthBody(Model{ID: "claude-sonnet-4-6"}, Request{System: "mine", Messages: []Message{UserText("hi")}}, Auth{Bearer: "t"})
	msgs := b["messages"].([]jobj)
	if len(msgs) != 1 {
		t.Fatalf("no role=system turn for legacy models: %v", msgs)
	}
	blocks := blocksOf(msgs[0])
	if len(blocks) != 3 || blocks[1].get("text") != "<system-reminder>\nmine\n</system-reminder>" || blocks[2].get("text") != "hi" {
		t.Fatalf("blocks = %v", blocks)
	}
	if _, ok := b["thinking"]; ok {
		t.Error("no thinking for a non-reasoning model")
	}
}

func TestAnthropicPlainBearerHasNoClaudeIdentity(t *testing.T) {
	var got map[string]any
	var hdr http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &got)
		hdr = r.Header
		sse(w, `{"type":"message_start","message":{"usage":{}}}`, `{"type":"message_stop"}`)
	}))
	defer srv.Close()
	d := &AnthropicMessages{HTTP: srv.Client(), Plain: true}
	collect(t, d.Stream(context.Background(), Model{ID: "c", BaseURL: srv.URL}, Auth{Bearer: "tok"},
		Request{System: "mine", Messages: []Message{UserText("hi")}}))
	if sys := got["system"].([]any); len(sys) != 1 || hdr.Get("Authorization") != "Bearer tok" || hdr.Get("X-App") != "" {
		t.Fatalf("system=%v hdr=%v", sys, hdr)
	}
}

func TestMidStreamFailureKeepsPartialMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sse(w, `{"choices":[{"delta":{"content":"partial"}}]}`,
			`{"error":{"message":"overloaded"}}`)
	}))
	defer srv.Close()
	d := &OpenAICompletions{HTTP: srv.Client()}
	_, msg := collect(t, d.Stream(context.Background(), Model{ID: "x", BaseURL: srv.URL}, Auth{}, Request{Messages: []Message{UserText("hi")}}))
	if msg.Stop != StopError || msg.Text() != "partial" || !strings.Contains(msg.Err, "overloaded") {
		t.Fatalf("message = %+v", msg)
	}
}

func TestRetriesTransientStatusBeforeStreaming(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.Header().Set("Retry-After", "0")
			http.Error(w, "busy", 503)
			return
		}
		sse(w, `{"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}`, `[DONE]`)
	}))
	defer srv.Close()
	d := &OpenAICompletions{HTTP: srv.Client()}
	_, msg := collect(t, d.Stream(context.Background(), Model{ID: "x", BaseURL: srv.URL}, Auth{}, Request{Messages: []Message{UserText("hi")}}))
	if msg.Text() != "ok" || calls.Load() != 3 {
		t.Fatalf("text=%q calls=%d", msg.Text(), calls.Load())
	}
}

func TestPermanentErrorIsNotRetriedAndOverflowDetected(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, `{"error":{"message":"prompt is too long: 250000 tokens > 200000 maximum"}}`, 400)
	}))
	defer srv.Close()
	d := &AnthropicMessages{HTTP: srv.Client()}
	_, msg := collect(t, d.Stream(context.Background(), Model{ID: "c", BaseURL: srv.URL}, Auth{}, Request{Messages: []Message{UserText("hi")}}))
	if calls.Load() != 1 || msg.Stop != StopError {
		t.Fatalf("calls=%d stop=%s", calls.Load(), msg.Stop)
	}
}

func TestTransformHandoff(t *testing.T) {
	a := Model{ID: "a", Provider: "p", API: "anthropic-messages"}
	b := Model{ID: "b", Provider: "q", API: "openai-completions"}
	hist := []Message{
		UserText("go"),
		{Role: Assistant, Origin: a.Origin(), Stop: StopTool, Parts: []Part{
			{Kind: Thinking, Text: "t", Signature: "S"},
			{Kind: ToolCall, ID: "toolu|weird id", Name: "bash", Args: json.RawMessage(`{}`)},
			{Kind: ToolCall, ID: "dangling", Name: "bash", Args: json.RawMessage(`{}`)},
		}},
		ToolResult("toolu|weird id", "out", false),
		{Role: Assistant, Origin: a.Origin(), Stop: StopError, Parts: []Part{{Kind: Text, Text: "broken"}}},
		ToolResult("orphan", "x", false),
		UserText("next"),
	}

	same := Transform(hist, a, 64)
	if same[1].Parts[0].Kind != Thinking {
		t.Fatal("same model keeps signed thinking")
	}
	other := Transform(hist, b, 40)
	for _, m := range other {
		for _, p := range m.Parts {
			if p.Kind == Thinking {
				t.Fatal("thinking must not cross models")
			}
		}
	}
	var ids []string
	for _, m := range other {
		if m.Role == Tool {
			ids = append(ids, m.ToolCallID)
		}
	}
	if len(ids) != 2 || ids[0] != "toolu_weird_id" || ids[1] != "dangling" {
		t.Fatalf("tool results = %v (want remapped result and a synthetic one for the dangling call)", ids)
	}
	if strings.Contains(fmt.Sprint(other), "broken") || strings.Contains(fmt.Sprint(other), "orphan") {
		t.Fatal("errored turns and orphan results must be dropped")
	}
}
