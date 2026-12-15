package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGoogleStreamsThoughtTextToolAndReplays(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models/gemini-3-pro:streamGenerateContent" || r.URL.Query().Get("alt") != "sse" {
			t.Errorf("url = %s", r.URL)
		}
		if r.Header.Get("x-goog-api-key") != "k" {
			t.Errorf("key header = %q", r.Header.Get("x-goog-api-key"))
		}
		b, _ := io.ReadAll(r.Body)
		var got map[string]any
		json.Unmarshal(b, &got)
		bodies = append(bodies, got)
		sse(w,
			`{"candidates":[{"content":{"parts":[{"text":"hmm","thought":true}]}}]}`,
			`{"candidates":[{"content":{"parts":[{"text":"Hel"}]}}]}`,
			`{"candidates":[{"content":{"parts":[{"text":"lo"},{"functionCall":{"name":"bash","args":{"command":"ls"}},"thoughtSignature":"SIG"}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":100,"cachedContentTokenCount":60,"candidatesTokenCount":15,"thoughtsTokenCount":5}}`)
	}))
	defer srv.Close()

	m := Model{ID: "gemini-3-pro", Provider: "g", API: "google-generate-content", BaseURL: srv.URL, MaxOutput: 900, Reasoning: true}
	d := &GoogleGenerateContent{HTTP: srv.Client()}
	tools := []ToolSpec{{Name: "bash", Description: "run", Schema: json.RawMessage(`{"type":"object"}`)}}
	_, msg := collect(t, d.Stream(context.Background(), m, Auth{APIKey: "k"}, Request{
		System: "sys", Messages: []Message{UserText("hi")}, Tools: tools, Thinking: LevelHigh}))

	if msg.Stop != StopTool || msg.Text() != "Hello" || msg.Parts[0].Kind != Thinking || msg.Parts[0].Text != "hmm" {
		t.Fatalf("msg = %+v", msg)
	}
	c := msg.ToolCalls()
	if len(c) != 1 || c[0].Name != "bash" || string(c[0].Args) != `{"command":"ls"}` || c[0].Signature != "SIG" {
		t.Fatalf("calls = %+v", c)
	}
	if msg.Usage != (Usage{Input: 40, CacheRead: 60, Output: 20, Reasoning: 5}) {
		t.Fatalf("usage = %+v", msg.Usage)
	}
	req := bodies[0]
	gen := req["generationConfig"].(map[string]any)
	if gen["maxOutputTokens"] != float64(900) || gen["thinkingConfig"].(map[string]any)["thinkingLevel"] != "high" {
		t.Fatalf("gen = %v", gen)
	}
	if req["systemInstruction"] == nil || req["tools"] == nil {
		t.Fatalf("body = %v", req)
	}

	msg.Origin = m.Origin()
	hist := []Message{UserText("hi"), *msg, ToolResult(c[0].ID, "out", false)}
	collect(t, d.Stream(context.Background(), m, Auth{APIKey: "k"}, Request{Messages: hist, Tools: tools}))
	cs := bodies[1]["contents"].([]any)
	if len(cs) != 3 {
		t.Fatalf("contents = %v", cs)
	}
	model := cs[1].(map[string]any)
	if model["role"] != "model" {
		t.Fatalf("model turn = %v", model)
	}
	parts := model["parts"].([]any)
	if parts[1].(map[string]any)["thoughtSignature"] != "SIG" {
		t.Fatalf("signature not replayed: %v", parts)
	}
	fr := cs[2].(map[string]any)["parts"].([]any)[0].(map[string]any)["functionResponse"].(map[string]any)
	if fr["name"] != "bash" {
		t.Fatalf("functionResponse = %v", fr)
	}
}

func TestGoogleErrorKeepsPartialAndMaxTokens(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sse(w, `{"candidates":[{"content":{"parts":[{"text":"par"}]}}]}`,
			`{"error":{"code":400,"message":"bad"}}`)
	}))
	defer srv.Close()
	m := Model{ID: "gemini-2.5-pro", Provider: "g", API: "google-generate-content", BaseURL: srv.URL}
	_, msg := collect(t, (&GoogleGenerateContent{HTTP: srv.Client()}).Stream(context.Background(), m, Auth{}, Request{Messages: []Message{UserText("x")}}))
	if msg.Stop != StopError || msg.Text() != "par" {
		t.Fatalf("msg = %+v", msg)
	}

	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sse(w, `{"candidates":[{"content":{"parts":[{"text":"a"}]},"finishReason":"MAX_TOKENS"}]}`)
	}))
	defer srv2.Close()
	m.BaseURL = srv2.URL
	_, msg = collect(t, (&GoogleGenerateContent{HTTP: srv2.Client()}).Stream(context.Background(), m, Auth{}, Request{Messages: []Message{UserText("x")}}))
	if msg.Stop != StopLength {
		t.Fatalf("stop = %s", msg.Stop)
	}
}
