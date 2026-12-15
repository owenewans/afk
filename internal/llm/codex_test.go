package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCodexRequestShape(t *testing.T) {
	var body map[string]any
	var hdr http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/codex/responses" {
			t.Errorf("path %q", r.URL.Path)
		}
		hdr = r.Header
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &body)
		sse(w,
			`{"type":"response.output_text.delta","output_index":0,"delta":"ok"}`,
			`{"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":10,"output_tokens":2}}}`)
	}))
	defer srv.Close()

	m := Model{ID: "gpt-5.5", Provider: "openai-codex", API: "openai-codex", BaseURL: srv.URL, MaxOutput: 128000, Reasoning: true}
	d := Drivers(srv.Client())["openai-codex"]
	_, msg := collect(t, d.Stream(context.Background(), m,
		Auth{Bearer: "tok", Header: map[string]string{"chatgpt-account-id": "acc_1"}},
		Request{System: "sys", Messages: []Message{UserText("hi")}, SessionID: "s1", Thinking: LevelHigh}))
	if msg.Text() != "ok" || msg.Err != "" {
		t.Fatalf("msg = %+v", msg)
	}
	for k, v := range map[string]string{
		"Authorization": "Bearer tok", "Chatgpt-Account-Id": "acc_1", "Originator": CodexOriginator,
		"User-Agent": CodexUserAgent, "Session-Id": "s1",
	} {
		if hdr.Get(k) != v {
			t.Errorf("header %s = %q, want %q", k, hdr.Get(k), v)
		}
	}
	if _, ok := body["max_output_tokens"]; ok {
		t.Error("codex rejects max_output_tokens")
	}
	if body["store"] != false || body["stream"] != true || body["instructions"] != "sys" || body["parallel_tool_calls"] != true {
		t.Errorf("body = %v", body)
	}
}
