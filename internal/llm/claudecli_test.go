package llm

import (
	"strings"
	"testing"
)

func TestClaudeAliasesRoundTrip(t *testing.T) {
	a := newClaudeAliases([]string{"bash", "read file"})
	up := a.upstream("bash")
	if !strings.HasPrefix(up, "mcp__") || !strings.HasSuffix(up, "_bash") || len(up) > 64 || a.local(up) != "bash" {
		t.Fatalf("alias %q", up)
	}
	if r := a.upstream("read file"); !strings.HasSuffix(r, "_read_file") || a.local(r) != "read file" {
		t.Fatalf("alias %q", r)
	}
	if a.upstream("other") != "other" || a.local("Bash") != "Bash" {
		t.Fatal("unknown names pass through")
	}
	if b := newClaudeAliases([]string{"bash"}); b.upstream("bash") != up {
		t.Fatal("aliases must be stable")
	}
}

// The expected lists are CLIProxyAPI's claudeCode2321MainBetas (native Claude
// Code 2.1.351 captures) without the betas for features afk never sends
// (inline tools, advisor, deferred tools, safeguards, threads, afk-mode).
func TestClaudeBetasMatchClaudeCode(t *testing.T) {
	main := "claude-code-20250219,oauth-2025-04-20,interleaved-thinking-2025-05-14," +
		"context-management-2025-06-27,prompt-caching-scope-2026-01-05,per-turn-control-2026-07-01," +
		"mid-conversation-tool-changes-2026-07-01,tool-provenance-2026-10-26,thinking-token-count-2026-05-13," +
		"mid-conversation-system-clear-at-2026-08-21,effort-2025-11-24,thinking-binding-controls-2026-08-01," +
		"thinking-display-updates-2026-08-18,extended-cache-ttl-2025-04-11,cache-diagnosis-2026-04-07"
	body := func(display string) map[string]any {
		return map[string]any{"thinking": jobj{{"type", "adaptive"}, {"display", display}}, "diagnostics": jobj{}}
	}
	for _, m := range []string{"claude-opus-5-5", "claude-fable-5-2", "claude-fable-5-1", "claude-sonnet-5-5"} {
		if got := claudeBetas(m, body("updates")); got != main {
			t.Errorf("%s:\n got %s\nwant %s", m, got, main)
		}
	}
	haiku := strings.Replace(main, "claude-code-20250219,oauth-2025-04-20,interleaved-thinking-2025-05-14,context-management-2025-06-27,prompt-caching-scope-2026-01-05,",
		"oauth-2025-04-20,interleaved-thinking-2025-05-14,context-management-2025-06-27,prompt-caching-scope-2026-01-05,claude-code-20250219,", 1)
	if got := claudeBetas("claude-haiku-5-5", body("updates")); got != haiku {
		t.Errorf("haiku 5.5:\n got %s\nwant %s", got, haiku)
	}
	// a legacy model without thinking: redact-thinking, no mid-conversation betas, no effort
	got := claudeBetas("claude-sonnet-4-6", map[string]any{"thinking": jobj{{"type", "disabled"}}})
	want := "claude-code-20250219,oauth-2025-04-20,interleaved-thinking-2025-05-14,redact-thinking-2026-02-12," +
		"context-management-2025-06-27,prompt-caching-scope-2026-01-05,tool-provenance-2026-10-26," +
		"thinking-token-count-2026-05-13,extended-cache-ttl-2025-04-11"
	if got != want {
		t.Errorf("sonnet 4.6 off:\n got %s\nwant %s", got, want)
	}
}

func TestClaudeThinking(t *testing.T) {
	lv := Model{ID: "claude-opus-4-7", Reasoning: true, Efforts: []string{"low", "medium", "high", "xhigh", "max"}}
	c := claudeThinking(lv, LevelMedium, 64000)
	if c.thinking.get("type") != "adaptive" || c.thinking.get("display") != "summarized" || c.effort != "medium" {
		t.Fatalf("%+v", c)
	}
	if c := claudeThinking(lv, LevelOff, 64000); c.thinking.get("type") != "disabled" || c.effort != "" {
		t.Fatalf("off: %+v", c)
	}
	o55 := lv
	o55.ID = "claude-opus-5-5"
	if c := claudeThinking(o55, LevelOff, 64000); c.thinking.get("type") != "adaptive" || c.effort != "low" || c.thinking.get("display") != "updates" {
		t.Fatalf("opus 5.5 cannot turn thinking off: %+v", c)
	}
	s55 := lv
	s55.ID = "claude-sonnet-5-5"
	if c := claudeThinking(s55, LevelOff, 64000); c.thinking.get("type") != "between_tools" {
		t.Fatalf("sonnet 5.5 off: %+v", c)
	}
	o45 := Model{ID: "claude-opus-4-5", Reasoning: true, Efforts: []string{"low", "medium", "high"}}
	if c := claudeThinking(o45, LevelMax, 64000); c.effort != "high" {
		t.Fatalf("clamped to the highest level: %+v", c)
	}
	h45 := Model{ID: "claude-haiku-4-5", Reasoning: true}
	if c := claudeThinking(h45, LevelHigh, 64000); c.thinking.get("type") != "enabled" || c.thinking.get("budget_tokens") != 16384 {
		t.Fatalf("budget model: %+v", c)
	}
}

func TestAnthropicURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://api.anthropic.com/v1":      "https://api.anthropic.com/v1/messages",
		"https://api.anthropic.com/v1/":     "https://api.anthropic.com/v1/messages",
		"https://api.anthropic.com":         "https://api.anthropic.com/v1/messages",
		"https://api.z.ai/api/anthropic/v1": "https://api.z.ai/api/anthropic/v1/messages",
		"":                                  "https://api.anthropic.com/v1/messages",
	} {
		if got := anthropicURL(in); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}
