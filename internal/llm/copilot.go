package llm

import (
	"context"
	"iter"
	"runtime"
	"strconv"
	"strings"
)

// Copilot driver names. Each wraps a standard protocol; which one a model
// uses is fixed by its endpoint in CLIProxyAPI's compat.json
// (internal/auth/copilot/compat.json): /chat/completions, /responses or
// /v1/messages.
const (
	APICopilot          = "github-copilot"           // /chat/completions
	APICopilotResponses = "github-copilot-responses" // /responses
	APICopilotMessages  = "github-copilot-messages"  // /v1/messages (Claude models)
)

// Copilot CLI identity. Copied from CLIProxyAPI internal/auth/copilot/client.go
// (cliVersion, CLIEditor, CLIUserAgent) and
// internal/runtime/executor/helps/copilot.go (SetCopilotInferenceHeaders).
// One place to bump.
const (
	copilotCLIVersion = "1.0.117"
	copilotEditor     = "copilot-cli/" + copilotCLIVersion
	copilotIntegrID   = "copilot-developer-cli"
	copilotHarnessID  = "copilot-sdk"
	copilotAPIDate    = "2026-08-01"
)

// CopilotUserAgent is "copilot/<ver> (<platform> v24.22.3) term/unknown",
// the exchange/device-flow UA of CLIProxyAPI's CLIUserAgent.
func CopilotUserAgent() string {
	platform := runtime.GOOS
	if platform == "windows" {
		platform = "win32"
	}
	return "copilot/" + copilotCLIVersion + " (" + platform + " v24.22.3) term/unknown"
}

// CopilotDefaultBase is used when the token exchange returned no endpoint
// (client.go defaultAPI).
const CopilotDefaultBase = "https://api.individual.githubcopilot.com"

// Copilot adds Copilot's endpoint and headers to another driver's requests.
type Copilot struct {
	Next   Driver
	Claude bool // /v1/messages: no Openai-Intent / Accept override, Anthropic-Version instead
}

func (d *Copilot) Stream(ctx context.Context, m Model, auth Auth, r Request) iter.Seq[Event] {
	if auth.BaseURL != "" {
		m.BaseURL = auth.BaseURL
	} else if m.BaseURL == "" || strings.Contains(m.BaseURL, "://api.githubcopilot.com") {
		m.BaseURL = CopilotDefaultBase
	}
	initiator := copilotInitiator(r.Messages)
	turn := strconv.Itoa(userTurns(r.Messages))
	h := map[string]string{
		"User-Agent":                CopilotUserAgent() + " client/github/cli",
		"Editor-Version":            copilotEditor,
		"Copilot-Integration-Id":    copilotIntegrID,
		"Copilot-Harness-Id":        copilotHarnessID,
		"X-GitHub-Api-Version":      copilotAPIDate,
		"X-Stainless-Helper-Method": "stream",
		"X-Initiator":               initiator,
		"X-Interaction-Type":        "conversation-" + initiator,
		"X-Interaction-Id":          uuidFrom(r.SessionID + "#interaction#" + turn),
		"X-Agent-Task-Id":           uuidFrom(r.SessionID + "#task#" + turn),
		"X-Client-Session-Id":       uuidFrom(r.SessionID),
	}
	if m.Image && hasFiles(r.Messages) {
		h["Copilot-Vision-Request"] = "true"
	}
	if d.Claude {
		h["Anthropic-Version"] = "2023-06-01"
	} else {
		h["Accept"] = "application/json"
		h["Openai-Intent"] = "conversation-agent"
	}
	for k, v := range m.Headers { // model-level overrides win
		h[k] = v
	}
	m.Headers = h
	if auth.Bearer == "" && auth.APIKey != "" { // COPILOT_GITHUB_TOKEN style token
		auth.Bearer, auth.APIKey = auth.APIKey, ""
	}
	return d.Next.Stream(ctx, m, auth, r)
}

// copilotInitiator says whether the call continues the agent's own work
// (after an assistant or tool message) or starts from the user.
func copilotInitiator(msgs []Message) string {
	if n := len(msgs); n > 0 && msgs[n-1].Role != User {
		return "agent"
	}
	return "user"
}

func hasFiles(msgs []Message) bool {
	for _, m := range msgs {
		for _, p := range m.Parts {
			if p.Kind == File {
				return true
			}
		}
	}
	return false
}

func userTurns(msgs []Message) int {
	n := 0
	for _, m := range msgs {
		if m.Role == User {
			n++
		}
	}
	return n
}
