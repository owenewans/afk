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
// generator, no chat context) and the aliases that only differ by tier.
func antigravityProvider() Provider {
	ep := []Endpoint{{API: "google-antigravity", BaseURL: llm.AntigravityBaseURL}}
	m := func(id, name string, window, out int, reasoning bool, image bool, efforts ...string) Entry {
		return Entry{ID: id, Name: name, Window: window, MaxOutput: out, Reasoning: reasoning, Efforts: efforts,
			Image: image, Rec: "google-antigravity", Endpoints: ep}
	}
	lmh := []string{"low", "medium", "high"}
	return Provider{
		ID: "antigravity", Name: "Google Antigravity", Account: true,
		Models: []Entry{
			m("claude-opus-5-5-high", "Claude Opus 5.5 (High)", 1000000, 128000, true, true, lmh...),
			m("claude-sonnet-5-5-high", "Claude Sonnet 5.5 (High)", 1000000, 128000, true, true, lmh...),
			m("claude-opus-4-6-thinking", "Claude Opus 4.6 (Thinking)", 200000, 64000, true, true),
			m("claude-sonnet-4-6", "Claude Sonnet 4.6 (Thinking)", 200000, 64000, true, true),
			m("gemini-4-argon-high", "Gemini 4 Argon", 1048576, 65536, true, true, lmh...),
			m("gemini-4-carbon-high", "Gemini 4 Carbon", 1048576, 65536, true, true, lmh...),
			m("gemini-4-hydrogen-xhigh", "Gemini 4 Hydrogen", 1048576, 65536, true, true, "low", "medium", "high", "xhigh"),
			m("gemini-4-neon-xhigh", "Gemini 4 Neon", 1048576, 65536, true, true, "low", "medium", "high", "xhigh"),
			m("gemini-3.8-flash-high", "Gemini 3.8 Flash", 1048576, 65536, true, true, lmh...),
			m("gemini-3.8-flash-tiered", "Gemini 3.8 Flash (Tiered)", 1048576, 65536, true, true, lmh...),
			m("gemini-3-flash", "Gemini 3 Flash", 1048576, 65536, true, true, "minimal", "low", "medium", "high"),
			m("gemini-3.1-flash-lite", "Gemini 3.1 Flash Lite", 1048576, 65535, true, true, "minimal", "low", "medium", "high"),
			m("gemini-3.5-flash-lite", "Gemini 3.5 Flash Lite", 1048576, 65535, true, true, "minimal", "low", "medium", "high"),
			m("gpt-oss-120b-medium", "GPT-OSS 120B (Medium)", 114000, 32768, false, false),
		},
	}
}
