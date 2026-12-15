package catalog

import "github.com/owenewans/afk/internal/llm"

// Antigravity has no models.dev entry: it is Google's Cloud Code backend
// reached with a Google account (OAuth), not an API key.
//
// The models are the "antigravity" section of CLIProxyAPI's
// internal/registry/models/models.json: id, display_name, context_length,
// max_completion_tokens and thinking.levels are copied from there; a model
// without thinking.levels takes a token budget instead (no Efforts). Two
// entries from that file are left out: gemini-3.1-flash-image (an image
// generator, no chat context) and gemini-3.8-flash-tiered (a tier alias).
//
// Ids ending in a thinking level are members of a group (CLIProxyAPI
// parseAntigravityThinkingGroups: member id = group + "-" + level). They are
// listed once under the group id; the thinking level picks the member.
func antigravityProvider() Provider {
	ep := []Endpoint{{API: "google-antigravity", BaseURL: llm.AntigravityBaseURL}}
	group := []Endpoint{{API: "google-antigravity", BaseURL: llm.AntigravityBaseURL, Compat: llm.Compat{LevelSuffix: true}}}
	m := func(id, name string, window, out int, reasoning bool, image bool, efforts ...string) Entry {
		return Entry{ID: id, Name: name, Window: window, MaxOutput: out, Reasoning: reasoning, Efforts: efforts,
			Image: image, Rec: "google-antigravity", Endpoints: ep}
	}
	g := func(id, name string, window, out int, efforts ...string) Entry {
		e := m(id, name, window, out, true, true, efforts...)
		e.Endpoints = group
		return e
	}
	lmh := []string{"low", "medium", "high"}
	return Provider{
		ID: "antigravity", Name: "Google Antigravity", Account: true,
		Models: []Entry{
			g("claude-opus-5-5", "Claude Opus 5.5", 1000000, 128000, lmh...),
			g("claude-sonnet-5-5", "Claude Sonnet 5.5", 1000000, 128000, lmh...),
			m("claude-opus-4-6-thinking", "Claude Opus 4.6", 200000, 64000, true, true),
			m("claude-sonnet-4-6", "Claude Sonnet 4.6", 200000, 64000, true, true),
			g("gemini-4-argon", "Gemini 4 Argon", 1048576, 65536, lmh...),
			g("gemini-4-carbon", "Gemini 4 Carbon", 1048576, 65536, lmh...),
			g("gemini-4-hydrogen", "Gemini 4 Hydrogen", 1048576, 65536, "low", "medium", "high", "xhigh"),
			g("gemini-4-neon", "Gemini 4 Neon", 1048576, 65536, "low", "medium", "high", "xhigh"),
			g("gemini-3.8-flash", "Gemini 3.8 Flash", 1048576, 65536, lmh...),
			m("gemini-3-flash", "Gemini 3 Flash", 1048576, 65536, true, true, "minimal", "low", "medium", "high"),
			m("gemini-3.1-flash-lite", "Gemini 3.1 Flash Lite", 1048576, 65535, true, true, "minimal", "low", "medium", "high"),
			m("gemini-3.5-flash-lite", "Gemini 3.5 Flash Lite", 1048576, 65535, true, true, "minimal", "low", "medium", "high"),
			m("gpt-oss-120b-medium", "GPT-OSS 120B", 114000, 32768, false, false),
		},
	}
}
