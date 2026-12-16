package catalog

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/owenewans/afk/internal/llm"
)

var have = func(api string) bool { return api == "anthropic-messages" || api == "openai-completions" }

func TestEmbeddedSnapshotResolvesRealModels(t *testing.T) {
	c, err := LoadWith("", "")
	if err != nil {
		t.Fatal(err)
	}
	if n := len(c.Providers()); n < 100 {
		t.Fatalf("only %d providers in the snapshot", n)
	}
	m, err := c.Resolve("anthropic", "claude-fable-5-2", have)
	if err != nil {
		t.Fatal(err)
	}
	if m.API != "anthropic-messages" || m.Window != 1_000_000 || !m.Reasoning || m.Price.Input != 8 || m.Price.CacheRead != 0.2 {
		t.Fatalf("model = %+v", m)
	}
	// without an anthropic driver the same model falls back to chat completions
	m2, err := c.Resolve("anthropic", "claude-fable-5-2", func(a string) bool { return a == "openai-completions" })
	if err != nil || m2.API != "openai-completions" {
		t.Fatalf("fallback = %+v, %v", m2, err)
	}
	if _, err := c.Resolve("anthropic", "nope", have); err == nil {
		t.Fatal("unknown model must fail")
	}
	if len(c.Usable("anthropic", have)) == 0 || len(c.Usable("anthropic", func(string) bool { return false })) != 0 {
		t.Fatal("Usable must follow the available drivers")
	}
}

func TestConvertKeepsChatToolModelsAndTiers(t *testing.T) {
	raw := `{"id":"p","name":"P","env":["P_KEY"],"models":{
	 "chat":{"id":"chat","type":"chat","recommended_api":"chat-completions","capabilities":{"tools":{"supported":true},"reasoning":{"supported":true,"effort":["low","high"]}},
	   "limit":{"context":1000,"output":100},
	   "cost":{"text":{"input":{"price":1,"cache":{"read":0.1,"write":1.25},"overrides":[{"when":{"context":{"gt":500}},"price":2,"cache":{"read":0.2,"write":2.5}}]},
	                   "output":{"price":4,"overrides":[{"when":{"context":{"gt":500}},"price":8}]}}},
	   "api":{"chat-completions":{"base_url":"https://x/v1","compatibility":{"max_tokens_field":"max_completion_tokens"}},"images":{"base_url":"https://x/i"}}},
	 "img":{"id":"img","type":"image","capabilities":{"tools":{"supported":true}},"api":{"images":{"base_url":"u"}}},
	 "notools":{"id":"notools","type":"chat","capabilities":{"tools":{"supported":false}},"api":{"chat-completions":{"base_url":"u"}}},
	 "future":{"id":"future","type":"chat","brand_new_field":{"x":1},"capabilities":{"tools":{"supported":true}},"api":{"messages":{"base_url":"u"}}}}}`
	p, err := Convert([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Models) != 2 || p.Models[0].ID != "chat" || p.Models[1].ID != "future" {
		t.Fatalf("models = %+v", p.Models)
	}
	e := p.Models[0]
	if len(e.Endpoints) != 1 || e.Endpoints[0].Compat.MaxTokensField != "max_completion_tokens" || e.Rec != "openai-completions" {
		t.Fatalf("endpoints = %+v rec=%s", e.Endpoints, e.Rec)
	}
	if len(e.Price.Tiers) != 1 || e.Price.Tiers[0].Output != 8 || e.Price.CacheWrite != 1.25 {
		t.Fatalf("price = %+v", e.Price)
	}
	small := e.Price.Cost(llm.Usage{Input: 100, Output: 100})
	large := e.Price.Cost(llm.Usage{Input: 600, Output: 100})
	if small != (100*1+100*4)/1e6 || large != (600*2+100*8)/1e6 {
		t.Fatalf("tiered cost small=%v large=%v", small, large)
	}
}

func TestUserFileOverridesAndAddsModels(t *testing.T) {
	f := filepath.Join(t.TempDir(), "models.json")
	os.WriteFile(f, []byte(`[{"id":"anthropic","models":[{"id":"claude-fable-5-2","window":42,"endpoints":[{"api":"anthropic-messages","base_url":"http://proxy"}],"rec":"anthropic-messages"}]},
	 {"id":"local","name":"Local","env":[],"models":[{"id":"llama","window":8000,"endpoints":[{"api":"openai-completions","base_url":"http://localhost:11434/v1"}]}]}]`), 0o600)
	c, err := LoadWith(f, "")
	if err != nil {
		t.Fatal(err)
	}
	m, _ := c.Resolve("anthropic", "claude-fable-5-2", have)
	if m.Window != 42 || m.BaseURL != "http://proxy" {
		t.Fatalf("override not applied: %+v", m)
	}
	if _, err := c.Resolve("anthropic", "claude-opus-5-5", have); err != nil {
		t.Fatalf("other snapshot models must survive an override: %v", err)
	}
	if l, err := c.Resolve("local", "llama", have); err != nil || l.BaseURL != "http://localhost:11434/v1" {
		t.Fatalf("user provider: %+v %v", l, err)
	}
}

func TestCopilotModelsRouteThroughCopilotDrivers(t *testing.T) {
	c, err := LoadWith("", "")
	if err != nil {
		t.Fatal(err)
	}
	have := func(api string) bool { return api == llm.APICopilot || api == llm.APICopilotResponses }
	us := c.Usable("github-copilot", have)
	if len(us) == 0 {
		t.Fatal("no usable copilot models")
	}
	for _, e := range us {
		m, err := c.Resolve("github-copilot", e.ID, have)
		if err != nil || (m.API != llm.APICopilot && m.API != llm.APICopilotResponses) {
			t.Fatalf("%s: %+v %v", e.ID, m, err)
		}
	}
}

func TestCodexAccountModelsResolve(t *testing.T) {
	c, err := LoadWith("", "")
	if err != nil {
		t.Fatal(err)
	}
	have := func(api string) bool { return api == "openai-codex" }
	m, err := c.Resolve("openai-codex", "gpt-5.5", have)
	if err != nil || m.API != "openai-codex" || m.BaseURL != "https://chatgpt.com/backend-api" {
		t.Fatalf("%+v %v", m, err)
	}
	if !c.Provider("openai-codex").Account {
		t.Fatal("codex must be an account provider")
	}
}

func TestOutdated(t *testing.T) {
	for id, want := range map[string]bool{
		"gemini-2.5-pro": true, "gemini-3-flash-preview": true, "gemini-3.8-flash": true,
		"gemini-4-neon": false, "gemini-flash-latest": false, "gemma-4-31b-it": false,
	} {
		if got := Outdated("google", id); got != want {
			t.Errorf("Outdated(google, %s) = %v", id, got)
		}
	}
	if Outdated("openrouter", "gemini-2.5-pro") {
		t.Error("other providers are left alone")
	}
}
