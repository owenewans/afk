package catalog

import "github.com/owenewans/afk/internal/llm"

// Providers that exist only behind an account sign-in. They are not on
// models.dev, so they are built in and merged under the user's overrides.
// The daemon lists them only when a credential is stored.

// codexEfforts are the supported_reasoning_levels the ChatGPT backend accepts
// (CLIProxyAPI internal/registry/models/codex_client_models.json). The
// "ultra"/"persistent" modes are Codex-CLI orchestration modes and are not
// offered.
var codexEfforts = []string{"low", "medium", "high", "xhigh", "max"}

func codexModel(id, name string, window int, efforts ...string) Entry {
	if len(efforts) == 0 {
		efforts = codexEfforts
	}
	return Entry{
		ID: id, Name: name, Window: window, MaxOutput: 128000, Reasoning: true, Image: true,
		Efforts:   efforts,
		Rec:       "openai-codex",
		Endpoints: []Endpoint{{API: "openai-codex", BaseURL: "https://chatgpt.com/backend-api"}},
		Price:     llm.Price{}, // covered by the subscription
	}
}

// codexProvider lists the "codex-plus" tier of CLIProxyAPI
// internal/registry/models/models.json (ids, display names, context_length,
// max_completion_tokens), plus gpt-5.5 from codex_client_models.json, which
// the client lists but models.json omits. Pro accounts get larger windows on
// gpt-5.6-*; the Plus value is used so the context meter never overshoots.
func codexProvider() Provider {
	return Provider{
		ID: "openai-codex", Name: "ChatGPT Plus/Pro", Account: true,
		Models: []Entry{
			codexModel("gpt-6.3-astra", "GPT 6.3 Astra", 272000),
			codexModel("gpt-6.2-astra", "GPT 6.2 Astra", 272000),
			codexModel("gpt-6.2-sol", "GPT 6.2 Sol", 500000),
			codexModel("gpt-6.1-terra", "GPT 6.1 Terra", 500000),
			codexModel("gpt-6.1-sol", "GPT 6.1 Sol", 272000),
			codexModel("gpt-6-astra", "GPT 6.0 Astra", 272000),
			codexModel("gpt-6-sol", "GPT 6.0 Sol", 272000),
			codexModel("gpt-6-luna", "GPT 6.0 Luna", 272000),
			codexModel("gpt-6-chat-thinking", "GPT-6 Chat Thinking", 272000),
			codexModel("gpt-5.6-sol", "GPT 5.6 Sol", 372000),
			codexModel("gpt-5.6-terra", "GPT 5.6 Terra", 372000),
			codexModel("gpt-5.6-luna", "GPT 5.6 Luna", 372000),
			codexModel("gpt-5.5", "GPT-5.5", 272000),
			codexModel("codex-auto-review", "Codex Auto Review", 272000, "low", "medium", "high", "xhigh"),
		},
	}
}
