package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResponsesStreamsReasoningTextToolAndReplays(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/responses" || r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("path %q auth %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		b, _ := io.ReadAll(r.Body)
		var got map[string]any
		json.Unmarshal(b, &got)
		bodies = append(bodies, got)
		sse(w,
			`{"type":"response.output_item.added","output_index":0,"item":{"type":"reasoning","id":"rs_1"}}`,
			`{"type":"response.reasoning_summary_text.delta","output_index":0,"delta":"think"}`,
			`{"type":"response.output_item.done","output_index":0,"item":{"type":"reasoning","id":"rs_1","encrypted_content":"ENC","summary":[{"type":"summary_text","text":"think"}]}}`,
			`{"type":"response.output_text.delta","output_index":1,"delta":"Hel"}`,
			`{"type":"response.output_text.delta","output_index":1,"delta":"lo"}`,
			`{"type":"response.output_item.added","output_index":2,"item":{"type":"function_call","call_id":"call_1","name":"bash"}}`,
			`{"type":"response.function_call_arguments.delta","output_index":2,"delta":"{\"command\":"}`,
			`{"type":"response.function_call_arguments.delta","output_index":2,"delta":"\"ls\"}"}`,
			`{"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":100,"output_tokens":20,"input_tokens_details":{"cached_tokens":60},"output_tokens_details":{"reasoning_tokens":5}}}}`)
	}))
	defer srv.Close()

	m := Model{ID: "gpt", Provider: "p", API: "openai-responses", BaseURL: srv.URL, MaxOutput: 500, Reasoning: true}
	d := &OpenAIResponses{HTTP: srv.Client()}
	tools := []ToolSpec{{Name: "bash", Description: "run", Schema: json.RawMessage(`{"type":"object"}`)}}
	evs, msg := collect(t, d.Stream(context.Background(), m, Auth{APIKey: "k"}, Request{
		System: "sys", Messages: []Message{UserText("hi")}, Tools: tools, Thinking: LevelHigh, SessionID: "s1"}))

	if msg.Stop != StopTool || msg.Text() != "Hello" {
		t.Fatalf("stop=%s text=%q err=%q", msg.Stop, msg.Text(), msg.Err)
	}
	if len(msg.Parts) != 3 || msg.Parts[0].Kind != Thinking || msg.Parts[0].Text != "think" || !strings.Contains(msg.Parts[0].Signature, "ENC") {
		t.Fatalf("parts = %+v", msg.Parts)
	}
	c := msg.ToolCalls()
	if len(c) != 1 || c[0].ID != "call_1" || string(c[0].Args) != `{"command":"ls"}` {
		t.Fatalf("calls = %+v", c)
	}
	if msg.Usage != (Usage{Input: 40, CacheRead: 60, Output: 20, Reasoning: 5}) {
		t.Fatalf("usage = %+v", msg.Usage)
	}
	var kinds []EventType
	for _, e := range evs {
		kinds = append(kinds, e.Type)
	}
	if kinds[0] != EvStart || kinds[len(kinds)-1] != EvDone {
		t.Fatalf("events = %v", kinds)
	}
	req := bodies[0]
	if req["store"] != false || req["prompt_cache_key"] != "s1" || req["instructions"] != "sys" || req["max_output_tokens"] != float64(500) {
		t.Fatalf("body = %v", req)
	}
	if req["reasoning"].(map[string]any)["effort"] != "high" {
		t.Fatalf("reasoning = %v", req["reasoning"])
	}

	// Replay: reasoning item, text, call and its output go back as input items.
	msg.Origin = m.Origin()
	hist := []Message{UserText("hi"), *msg, ToolResult("call_1", "out", false)}
	collect(t, d.Stream(context.Background(), m, Auth{APIKey: "k"}, Request{Messages: hist, Tools: tools}))
	in := bodies[1]["input"].([]any)
	var types []string
	for _, it := range in {
		o := it.(map[string]any)
		if ty, ok := o["type"].(string); ok {
			types = append(types, ty)
		} else {
			types = append(types, o["role"].(string))
		}
	}
	if strings.Join(types, ",") != "user,reasoning,message,function_call,function_call_output" {
		t.Fatalf("input = %v", types)
	}
	if in[1].(map[string]any)["encrypted_content"] != "ENC" {
		t.Fatalf("reasoning item not replayed: %v", in[1])
	}
}

func TestResponsesFailureKeepsPartial(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sse(w,
			`{"type":"response.output_text.delta","output_index":0,"delta":"par"}`,
			`{"type":"response.failed","response":{"error":{"message":"boom"}}}`)
	}))
	defer srv.Close()
	m := Model{ID: "g", Provider: "p", API: "openai-responses", BaseURL: srv.URL}
	_, msg := collect(t, (&OpenAIResponses{HTTP: srv.Client()}).Stream(context.Background(), m, Auth{}, Request{Messages: []Message{UserText("x")}}))
	if msg.Stop != StopError || msg.Text() != "par" || !strings.Contains(msg.Err, "boom") {
		t.Fatalf("msg = %+v", msg)
	}
}

func TestResponsesIncompleteIsLength(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sse(w, `{"type":"response.output_text.delta","delta":"a"}`,
			`{"type":"response.incomplete","response":{"status":"incomplete"}}`)
	}))
	defer srv.Close()
	m := Model{ID: "g", Provider: "p", API: "openai-responses", BaseURL: srv.URL}
	_, msg := collect(t, (&OpenAIResponses{HTTP: srv.Client()}).Stream(context.Background(), m, Auth{}, Request{Messages: []Message{UserText("x")}}))
	if msg.Stop != StopLength {
		t.Fatalf("stop = %s", msg.Stop)
	}
}
