package llm

import "net/http"

// Client identity sent to the ChatGPT backend. Values copied from
// CLIProxyAPI internal/runtime/executor/codex_executor_request.go
// (codexUserAgent, codexOriginator). Bump them here, nowhere else.
const (
	CodexUserAgent  = "codex-tui/0.154.0 (Mac OS 26.5.2; arm64) iTerm.app/3.6.11 (codex-tui; 0.154.0)"
	CodexOriginator = "codex-tui"
)

// Codex is the ChatGPT-subscription backend (chatgpt.com/backend-api/codex).
// It speaks the Responses format; what differs, per CLIProxyAPI
// codex_executor_request.go (applyCodexHeadersWithSIWC, cacheHelperDoc) and
// translator/codex/openai/responses/codex_openai-responses_request.go:
//   - POST {base}/codex/responses with Originator, User-Agent, Session-Id and
//     Chatgpt-Account-Id (the latter arrives through Auth.Header);
//   - stream=true, store=false, parallel_tool_calls=true;
//   - include always carries reasoning.encrypted_content;
//   - "instructions" must be present (empty string is fine);
//   - no max_output_tokens (the real Codex client never sends it).
func Codex(client *http.Client) *OpenAIResponses {
	return &OpenAIResponses{
		HTTP: client,
		Path: "/codex/responses",
		Headers: func(r Request) map[string]string {
			h := map[string]string{
				"Originator": CodexOriginator,
				"User-Agent": CodexUserAgent,
				"Accept":     "text/event-stream",
			}
			if r.SessionID != "" {
				h["Session-Id"] = r.SessionID
			}
			return h
		},
		Tweak: func(b map[string]any) {
			delete(b, "max_output_tokens")
			b["parallel_tool_calls"] = true
			b["include"] = []string{"reasoning.encrypted_content"}
			if _, ok := b["instructions"]; !ok {
				b["instructions"] = ""
			}
		},
	}
}
