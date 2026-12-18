package catalog

import "github.com/owenewans/afk/internal/llm"

// GitHub Copilot is served from CLIProxyAPI's own model list: ids, display
// names, context_length, max_completion_tokens and thinking levels come from
// internal/registry/models/models.json ("copilot"), and the wire protocol
// from internal/auth/copilot/compat.json (endpoint per model:
// /chat/completions, /responses or /v1/messages). The Decisions-only model is
// left out. The provider is usable with a Copilot login or COPILOT_GITHUB_TOKEN.
var copilotModels = []struct {
	id, name       string
	window, maxOut int
	reasoning      bool
	api            string
	efforts        []string
}{
	{"claude-fable-5", "Claude Fable 5", 1000000, 64000, true, llm.APICopilotMessages, []string{"low", "medium", "high", "xhigh", "max"}},
	{"claude-fable-5.1", "Claude Fable 5.1", 1000000, 64000, true, llm.APICopilotMessages, []string{"low", "medium", "high", "xhigh", "max"}},
	{"claude-fable-5.2", "Claude Fable 5.2", 1000000, 128000, true, llm.APICopilotMessages, []string{"low", "medium", "high", "xhigh", "max"}},
	{"claude-haiku-4.5", "Claude Haiku 4.5", 144000, 32000, true, llm.APICopilotMessages, []string{}},
	{"claude-haiku-5.5", "Claude Haiku 5.5", 1000000, 128000, true, llm.APICopilotMessages, []string{"low", "medium", "high", "xhigh", "max"}},
	{"claude-opus-4.8-fast", "Claude Opus 4.8 (fast mode)", 1000000, 64000, true, llm.APICopilotMessages, []string{"low", "medium", "high", "xhigh", "max"}},
	{"claude-opus-5", "Claude Opus 5", 1000000, 64000, true, llm.APICopilot, []string{"low", "medium", "high", "xhigh", "max"}},
	{"claude-opus-5.5", "Claude Opus 5.5", 1000000, 128000, true, llm.APICopilotMessages, []string{"low", "medium", "high", "xhigh", "max"}},
	{"claude-sonnet-5", "Claude Sonnet 5", 1000000, 64000, true, llm.APICopilotMessages, []string{"low", "medium", "high", "xhigh", "max"}},
	{"claude-sonnet-5.5", "Claude Sonnet 5.5", 1000000, 128000, true, llm.APICopilotMessages, []string{"low", "medium", "high", "xhigh", "max"}},
	{"gemini-4-argon", "Gemini 4 Argon", 1048576, 65536, true, llm.APICopilot, []string{"low", "medium", "high"}},
	{"gemini-4-carbon", "Gemini 4 Carbon", 1000000, 64000, true, llm.APICopilot, []string{"low", "medium", "high"}},
	{"gemini-4-hydrogen", "Gemini 4 Hydrogen", 1048576, 65536, true, llm.APICopilot, []string{"low", "medium", "high"}},
	{"gemini-4-neon", "Gemini 4 Neon", 1048576, 65536, true, llm.APICopilot, []string{"low", "medium", "high"}},
	{"gemini-4-helium", "Gemini 4 Helium", 1048576, 65536, true, llm.APICopilot, []string{"low", "medium", "high"}},
	{"kimi-k3", "Kimi K3", 1048576, 131072, true, llm.APICopilot, []string{"low", "high", "max"}},
	{"gpt-5.3-codex", "GPT-5.3-Codex", 400000, 128000, true, llm.APICopilotResponses, []string{"low", "medium", "high", "xhigh"}},
	{"gpt-5.6-luna", "GPT-5.6 Luna", 1050000, 128000, true, llm.APICopilotResponses, []string{"low", "medium", "high", "xhigh", "max"}},
	{"gpt-5.6-sol", "GPT-5.6 Sol", 1050000, 128000, true, llm.APICopilotResponses, []string{"low", "medium", "high", "xhigh", "max"}},
	{"gpt-6-astra", "GPT-6 Astra", 1050000, 128000, true, llm.APICopilotResponses, []string{"low", "medium", "high", "xhigh", "max"}},
	{"gpt-6-luna", "GPT-6 Luna", 1000000, 128000, true, llm.APICopilotResponses, []string{"low", "medium", "high", "xhigh", "max"}},
	{"gpt-6-sol", "GPT-6 Sol", 1000000, 128000, true, llm.APICopilotResponses, []string{"low", "medium", "high", "xhigh", "max"}},
	{"gpt-6.1-sol", "GPT-6.1 Sol", 1050000, 128000, true, llm.APICopilotResponses, []string{"low", "medium", "high", "xhigh", "max"}},
	{"gpt-6.1-terra", "GPT-6.1 Terra", 1000000, 128000, true, llm.APICopilotResponses, []string{"low", "medium", "high", "xhigh", "max"}},
	{"gpt-6.2-astra", "GPT-6.2 Astra", 1050000, 128000, true, llm.APICopilotResponses, []string{"low", "medium", "high", "xhigh", "max"}},
	{"gpt-6.2-sol", "GPT-6.2 Sol", 1050000, 128000, true, llm.APICopilotResponses, []string{"low", "medium", "high", "xhigh", "max"}},
	{"grok-4.6", "Grok 4.6", 500000, 128000, true, llm.APICopilotResponses, []string{"low", "medium", "high", "xhigh"}},
	{"grok-4.7", "Grok 4.7", 500000, 128000, true, llm.APICopilotResponses, []string{"low", "medium", "high", "xhigh"}},
	{"mai-code-1.1-flash", "MAI-Code-1.1-Flash", 256000, 128000, true, llm.APICopilotResponses, []string{"low", "medium", "high"}},
	{"mai-code-2", "MAI Code 2", 1050000, 128000, true, llm.APICopilotResponses, []string{"low", "medium", "high", "xhigh", "max"}},
	{"mai-code-2-flash", "MAI Code 2 Flash", 1050000, 128000, true, llm.APICopilotResponses, []string{"low", "medium", "high", "xhigh", "max"}},
}

func adaptCopilot(ps []Provider) []Provider {
	p := Provider{ID: "github-copilot", Name: "GitHub Copilot", Env: []string{"COPILOT_GITHUB_TOKEN"}}
	for _, m := range copilotModels {
		p.Models = append(p.Models, Entry{
			ID: m.id, Name: m.name, Window: m.window, MaxOutput: m.maxOut, Reasoning: m.reasoning,
			Efforts: m.efforts, Image: true, Rec: m.api,
			Endpoints: []Endpoint{{API: m.api, BaseURL: llm.CopilotDefaultBase}},
		})
	}
	for i := range ps {
		if ps[i].ID == p.ID {
			ps[i] = p
			return ps
		}
	}
	return append(ps, p)
}
