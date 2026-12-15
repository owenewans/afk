package llm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCopilotUsesLoginEndpointAndHeaders(t *testing.T) {
	var got http.Header
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, path = r.Header.Clone(), r.URL.Path
		sse(w, `{"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}`, `[DONE]`)
	}))
	defer srv.Close()

	drv := Drivers(srv.Client())
	m := Model{ID: "gpt-4.1", Provider: "github-copilot", API: APICopilot, BaseURL: "https://unused.invalid", MaxOutput: 100}
	_, msg := collect(t, drv[APICopilot].Stream(context.Background(), m, Auth{Bearer: "tok", BaseURL: srv.URL},
		Request{Messages: []Message{UserText("hi")}}))
	if msg.Text() != "ok" || path != "/chat/completions" {
		t.Fatalf("text %q path %q err %q", msg.Text(), path, msg.Err)
	}
	for k, v := range map[string]string{
		"Authorization": "Bearer tok", "Copilot-Integration-Id": "copilot-developer-cli", "X-Initiator": "user",
		"Openai-Intent": "conversation-agent", "Editor-Version": "copilot-cli/1.0.117", "Copilot-Harness-Id": "copilot-sdk",
		"X-GitHub-Api-Version": "2026-08-01", "X-Interaction-Type": "conversation-user",
		"User-Agent": CopilotUserAgent() + " client/github/cli",
	} {
		if got.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, got.Get(k), v)
		}
	}

	// A follow-up after a tool result is agent-initiated; an env token is sent as Bearer.
	msgs := []Message{UserText("hi"), {Role: Assistant}, ToolResult("c", "x", false)}
	collect(t, drv[APICopilot].Stream(context.Background(), m, Auth{APIKey: "envtok", BaseURL: srv.URL}, Request{Messages: msgs}))
	if got.Get("X-Initiator") != "agent" || got.Get("Authorization") != "Bearer envtok" {
		t.Fatalf("initiator %q auth %q", got.Get("X-Initiator"), got.Get("Authorization"))
	}
}

func TestCopilotResponsesRoute(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		sse(w, `{"type":"response.output_text.delta","output_index":0,"delta":"hi"}`,
			`{"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":1,"output_tokens":1}}}`)
	}))
	defer srv.Close()
	m := Model{ID: "gpt-5.3-codex", Provider: "github-copilot", API: APICopilotResponses, MaxOutput: 100}
	_, msg := collect(t, Drivers(srv.Client())[APICopilotResponses].Stream(context.Background(), m,
		Auth{Bearer: "t", BaseURL: srv.URL}, Request{Messages: []Message{UserText("hi")}}))
	if path != "/responses" || msg.Text() != "hi" {
		t.Fatalf("path %q text %q err %q", path, msg.Text(), msg.Err)
	}
}

func TestCopilotMessagesRouteForClaude(t *testing.T) {
	var path string
	var hdr http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, hdr = r.URL.Path+"?"+r.URL.RawQuery, r.Header.Clone()
		sse(w, `{"type":"message_start","message":{"usage":{}}}`, `{"type":"message_stop"}`)
	}))
	defer srv.Close()
	m := Model{ID: "claude-sonnet-5.5", Provider: "github-copilot", API: APICopilotMessages, MaxOutput: 100}
	collect(t, Drivers(srv.Client())[APICopilotMessages].Stream(context.Background(), m,
		Auth{Bearer: "t", BaseURL: srv.URL}, Request{System: "s", SessionID: "x", Messages: []Message{UserText("hi")}}))
	if path != "/v1/messages?" || hdr.Get("Authorization") != "Bearer t" || hdr.Get("Anthropic-Version") != "2023-06-01" ||
		hdr.Get("X-App") != "" || hdr.Get("Openai-Intent") != "" {
		t.Fatalf("path %q hdr %v", path, hdr)
	}
}
