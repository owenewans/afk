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
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawBody, _ = io.ReadAll(r.Body)
		json.Unmarshal(rawBody, &got)
		hdr, query = r.Header, r.URL.RawQuery
		sse(w, `{"type":"message_start","message":{"usage":{}}}`, `{"type":"message_stop"}`)
	}))
	defer srv.Close()
	d := &AnthropicMessages{HTTP: srv.Client()}
	collect(t, d.Stream(context.Background(), Model{ID: "c", API: "anthropic-messages", BaseURL: srv.URL}, Auth{Bearer: "tok"},
		Request{System: "mine", SessionID: "s1", Messages: []Message{UserText("hello, how are you today?")}}))
	sys := got["system"].([]any)
	text := func(i int) string { return sys[i].(map[string]any)["text"].(string) }
	if !strings.HasPrefix(text(0), "x-anthropic-billing-header: cc_version="+ClaudeCLIVersion+".") ||
		strings.Contains(text(0), "cch=00000") || text(1) != OAuthIdentity || text(2) != "mine" {
		t.Fatalf("system = %v", sys)
	}
	if query != "beta=true" {
		t.Errorf("query = %q", query)
	}
	for k, v := range map[string]string{
		"Authorization": "Bearer tok", "User-Agent": ClaudeCLIUserAgent, "X-App": "cli",
		"Anthropic-Version": "2023-06-01", "Anthropic-Dangerous-Direct-Browser-Access": "true",
		"X-Stainless-Lang": "js", "X-Stainless-Runtime": "node",
	} {
		if hdr.Get(k) != v {
			t.Errorf("header %s = %q, want %q", k, hdr.Get(k), v)
		}
	}
	if b := hdr.Get("Anthropic-Beta"); !strings.HasPrefix(b, "claude-code-20250219,oauth-2025-04-20,") {
		t.Errorf("beta = %q", b)
	}
	if got["metadata"].(map[string]any)["user_id"] == "" {
		t.Error("metadata.user_id missing")
	}
	// the signature in the sent body must be the one we compute ourselves
	want := signClaudeBody([]byte(strings.Replace(string(rawBody), cchOf(rawBody), "00000", 1)))
	if string(want) != string(rawBody) {
		t.Error("cch does not verify")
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
	if !IsContextOverflow(&ProviderError{Status: 400, Body: msg.Err}) {
		t.Fatalf("overflow not recognised in %q", msg.Err)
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
