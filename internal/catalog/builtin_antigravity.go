package catalog

import "github.com/owenewans/afk/internal/llm"

// Antigravity has no models.dev entry: it is Google's Cloud Code backend
// reached with a Google account (OAuth), not an API key.
//
// The models are the "antigravity" section of CLIProxyAPI's
// internal/registry/models/models.json: id, display_name, context_length,
// max_completion_tokens and thinking.levels are copied from there. Only the
// current generation is listed.
//
// Ids ending in a thinking level are members of a group (CLIProxyAPI
// parseAntigravityThinkingGroups: member id = group + "-" + level). They are
// listed once under the group id; the thinking level picks the member.
func antigravityProvider() Provider {
	group := []Endpoint{{API: "google-antigravity", BaseURL: llm.AntigravityBaseURL, Compat: llm.Compat{LevelSuffix: true}}}
	g := func(id, name string, window, out int, efforts ...string) Entry {
		return Entry{ID: id, Name: name, Window: window, MaxOutput: out, Reasoning: true, Efforts: efforts,
			Image: true, Rec: "google-antigravity", Endpoints: group}
	}
	lmh := []string{"low", "medium", "high"}
	return Provider{
		ID: "antigravity", Name: "Google Antigravity", Account: true,
		Models: []Entry{
			g("claude-opus-5-5", "Claude Opus 5.5", 1000000, 128000, lmh...),
			g("claude-sonnet-5-5", "Claude Sonnet 5.5", 1000000, 128000, lmh...),
			g("gemini-4-argon", "Gemini 4 Argon", 1048576, 65536, lmh...),
			g("gemini-4-carbon", "Gemini 4 Carbon", 1048576, 65536, lmh...),
			g("gemini-4-hydrogen", "Gemini 4 Hydrogen", 1048576, 65536, "low", "medium", "high", "xhigh"),
			g("gemini-4-neon", "Gemini 4 Neon", 1048576, 65536, "low", "medium", "high", "xhigh"),
			g("gemini-4-helium", "Gemini 4 Helium", 1048576, 65536, "low", "medium", "high", "xhigh"),
		},
	}
}
