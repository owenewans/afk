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

func TestAntigravityWrapsRequestAndUnwrapsStream(t *testing.T) {
	var got map[string]any
	var ua, authz string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1internal:streamGenerateContent" || r.URL.Query().Get("alt") != "sse" {
			t.Errorf("url = %s", r.URL)
		}
		ua, authz = r.Header.Get("User-Agent"), r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &got)
		sse(w,
			`{"response":{"candidates":[{"content":{"parts":[{"text":"hmm","thought":true,"thoughtSignature":"SIG"}]}}]}}`,
			`{"response":{"candidates":[{"content":{"parts":[{"text":"ok"},{"functionCall":{"id":"c1","name":"bash","args":{"command":"ls"}}}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":10,"candidatesTokenCount":3}}}`)
	}))
	defer srv.Close()

	m := Model{ID: "claude-sonnet-4-6", Provider: "antigravity", API: "google-antigravity", BaseURL: srv.URL, MaxOutput: 64000, Reasoning: true}
	d := &GoogleGenerateContent{HTTP: srv.Client(), Envelope: true}
	tools := []ToolSpec{{Name: "bash", Description: "run", Schema: json.RawMessage(
		`{"$schema":"x","type":"object","additionalProperties":false,"properties":{"command":{"type":"string","minLength":1},"timeout_s":{"type":"number","minimum":1}},"required":["command"]}`)}}
	auth := Auth{Bearer: "tok", Extra: map[string]string{"project": "proj-1"}}
	req := Request{System: "sys", Messages: []Message{UserText("hi")}, Tools: tools, Thinking: LevelHigh, SessionID: "s1"}
	_, msg := collect(t, d.Stream(context.Background(), m, auth, req))

	if msg.Stop != StopTool || msg.Text() != "ok" || msg.Parts[0].Kind != Thinking || msg.Parts[0].Signature != "SIG" || msg.Usage.Input != 10 {
		t.Fatalf("msg = %+v", msg)
	}
	if call := msg.ToolCalls(); len(call) != 1 || call[0].ID != "c1" {
		t.Fatalf("calls = %+v", call)
	}
	if authz != "Bearer tok" || ua != AntigravityUserAgent ||
		ua != "antigravity/hub/2.40.0 (aidev_client; os_type=darwin; arch=arm64; cl=1042482837)" {
		t.Fatalf("headers: %q %q", authz, ua)
	}
	if got["project"] != "proj-1" || got["model"] != m.ID || got["requestType"] != "agent" || got["userAgent"] != "antigravity" {
		t.Fatalf("envelope = %+v", got)
	}
	reqb := got["request"].(map[string]any)
	labels := reqb["labels"].(map[string]any)
	rid := got["requestId"].(string)
	parts := strings.Split(rid, "/")
	if len(parts) != 5 || parts[0] != "agent" || parts[1] != labels["cascade_id"] || parts[3] != labels["trajectory_id"] || parts[4] != "1" {
		t.Fatalf("requestId %q labels %+v", rid, labels)
	}
	if labels["used_claude"] != "true" || labels["last_step_index"] != "0" || labels["used_non_gemini_model"] != "true" {
		t.Fatalf("labels = %+v", labels)
	}
	if reqb["sessionId"] == nil || reqb["sessionId"] == "" {
		t.Fatalf("no sessionId")
	}
	si := reqb["systemInstruction"].(map[string]any)
	if si["role"] != "user" {
		t.Fatalf("systemInstruction = %+v", si)
	}
	decl := reqb["tools"].([]any)[0].(map[string]any)["functionDeclarations"].([]any)[0].(map[string]any)
	if decl["parameters"] != nil || decl["parametersJsonSchema"] == nil {
		t.Fatalf("tools use parametersJsonSchema: %+v", decl)
	}
	sch := decl["parametersJsonSchema"].(map[string]any)
	if sch["$schema"] != nil || sch["additionalProperties"] != nil ||
		sch["properties"].(map[string]any)["command"].(map[string]any)["minLength"] != nil {
		t.Fatalf("schema not cleaned: %+v", sch)
	}
	tc := reqb["toolConfig"].(map[string]any)["functionCallingConfig"].(map[string]any)
	if tc["mode"] != "VALIDATED" {
		t.Fatalf("claude runs VALIDATED: %+v", tc)
	}
	gen := reqb["generationConfig"].(map[string]any)
	if gen["maxOutputTokens"] != float64(64000) || gen["thinkingConfig"].(map[string]any)["thinkingBudget"] != float64(16384) {
		t.Fatalf("generationConfig = %+v", gen)
	}

	// second turn: same session keeps cascade/trajectory, advances the step, replays signed thinking
	var second map[string]any
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &second)
		sse(w, `{"response":{"candidates":[{"content":{"parts":[{"text":"done"}]},"finishReason":"STOP"}]}}`)
	}))
	defer srv2.Close()
	m2 := m
	m2.BaseURL = srv2.URL
	msg.Origin = m.Origin()
	req.Messages = append(req.Messages, *msg, ToolResult("c1", "file", false))
	collect(t, d.Stream(context.Background(), m2, auth, req))
	l2 := second["request"].(map[string]any)["labels"].(map[string]any)
	if l2["cascade_id"] != labels["cascade_id"] || l2["trajectory_id"] != labels["trajectory_id"] || l2["last_step_index"] != "2" {
		t.Fatalf("second labels = %+v", l2)
	}
	contents := second["request"].(map[string]any)["contents"].([]any)
	model := contents[1].(map[string]any)["parts"].([]any)
	if model[0].(map[string]any)["thoughtSignature"] != "SIG" || model[0].(map[string]any)["thought"] != true {
		t.Fatalf("signed thinking not replayed: %+v", model)
	}
	fr := contents[2].(map[string]any)["parts"].([]any)[0].(map[string]any)["functionResponse"].(map[string]any)
	if fr["id"] != "c1" || fr["response"].(map[string]any)["output"] != "file" {
		t.Fatalf("functionResponse = %+v", fr)
	}
}

func TestAntigravityGeminiLevelsAndNoMaxTokens(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &got)
		sse(w, `{"response":{"candidates":[{"content":{"parts":[{"text":"x"}]},"finishReason":"STOP"}]}}`)
	}))
	defer srv.Close()
	m := Model{ID: "gemini-3-flash", Provider: "antigravity", API: "google-antigravity", BaseURL: srv.URL, MaxOutput: 65536,
		Reasoning: true, Efforts: []string{"minimal", "low", "medium", "high"}}
	d := &GoogleGenerateContent{HTTP: srv.Client(), Envelope: true}
	collect(t, d.Stream(context.Background(), m, Auth{Bearer: "t"}, Request{Messages: []Message{UserText("hi")}, Thinking: LevelXHigh}))
	gen := got["request"].(map[string]any)["generationConfig"].(map[string]any)
	if gen["maxOutputTokens"] != nil {
		t.Fatalf("non-Claude drops maxOutputTokens: %+v", gen)
	}
	tc := gen["thinkingConfig"].(map[string]any)
	if tc["thinkingLevel"] != "HIGH" || tc["includeThoughts"] != true || tc["thinkingBudget"] != nil {
		t.Fatalf("thinkingConfig = %+v", tc)
	}
	if got["request"].(map[string]any)["toolConfig"] != nil {
		t.Fatalf("only Claude is VALIDATED")
	}
}

func TestAntigravityStreamErrorEnvelope(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sse(w, `{"error":{"code":429,"message":"quota"}}`)
	}))
	defer srv.Close()
	m := Model{ID: "gemini-3-flash", API: "google-antigravity", BaseURL: srv.URL}
	d := &GoogleGenerateContent{HTTP: srv.Client(), Envelope: true}
	evs := d.Stream(context.Background(), m, Auth{Bearer: "t"}, Request{Messages: []Message{UserText("hi")}})
	var last Event
	for e := range evs {
		last = e
	}
	if last.Type != EvError {
		t.Fatalf("want error event, got %+v", last)
	}
}

func TestAntigravityGroupPicksVariantByLevel(t *testing.T) {
	m := Model{ID: "gemini-4-neon", Reasoning: true, Efforts: []string{"low", "medium", "high", "xhigh"}, Compat: Compat{LevelSuffix: true}}
	for lv, want := range map[Level]string{
		LevelHigh: "gemini-4-neon-high", LevelXHigh: "gemini-4-neon-xhigh",
		LevelOff: "gemini-4-neon-low", "": "gemini-4-neon-low", LevelMinimal: "gemini-4-neon-low",
	} {
		if got := agModelID(m, Request{Thinking: lv}); got != want {
			t.Errorf("%q: %s, want %s", lv, got, want)
		}
	}
	if got := agModelID(Model{ID: "gemini-3-flash", Efforts: []string{"low"}}, Request{Thinking: LevelHigh}); got != "gemini-3-flash" {
		t.Errorf("a model without groups keeps its id: %s", got)
	}
}
