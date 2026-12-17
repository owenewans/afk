package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

const maxAttempts = 4

var userAgent = "afk"

// post sends a JSON request. Network errors and retryable statuses are
// retried here, before any event has been seen, so callers never see
// half-streams restart.
func post(ctx context.Context, client *http.Client, url string, hdr map[string]string, body any) (*http.Response, error) {
	raw, ok := body.(json.RawMessage) // sent byte for byte: json.Marshal would escape it again
	if !ok {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			return nil, err
		}
	}
	var last error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
		req.Header.Set("User-Agent", userAgent)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err == nil && resp.StatusCode/100 == 2 {
			return resp, nil
		}
		if err == nil {
			err = newProviderError(resp)
			resp.Body.Close()
		}
		last = err
		if !Retryable(err) || attempt == maxAttempts-1 {
			break
		}
		select {
		case <-time.After(Backoff(attempt, err)):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return nil, last
}

// builder accumulates the assistant message while a stream arrives.
type builder struct {
	msg   Message
	calls map[int]*strings.Builder // tool call index -> argument text
	idx   map[int]int              // tool call index -> part index
}

func newBuilder(m Model) *builder {
	return &builder{
		msg:   Message{Role: Assistant, Origin: m.Origin(), At: time.Now()},
		calls: map[int]*strings.Builder{},
		idx:   map[int]int{},
	}
}

func (b *builder) addText(kind PartKind, d string) {
	if n := len(b.msg.Parts); n > 0 && b.msg.Parts[n-1].Kind == kind {
		b.msg.Parts[n-1].Text += d
		return
	}
	b.msg.Parts = append(b.msg.Parts, Part{Kind: kind, Text: d})
}

func (b *builder) startCall(i int, id, name string) Part {
	p := Part{Kind: ToolCall, ID: id, Name: name}
	b.msg.Parts = append(b.msg.Parts, p)
	b.idx[i] = len(b.msg.Parts) - 1
	b.calls[i] = &strings.Builder{}
	return p
}

func (b *builder) callArgs(i int, d string) {
	if w := b.calls[i]; w != nil {
		w.WriteString(d)
	}
}

// finish seals tool call arguments and returns the message.
func (b *builder) finish() Message {
	for i, w := range b.calls {
		s := strings.TrimSpace(w.String())
		if s == "" {
			s = "{}"
		}
		b.msg.Parts[b.idx[i]].Args = json.RawMessage(s)
	}
	b.calls, b.idx = map[int]*strings.Builder{}, map[int]int{}
	return b.msg
}

func levelBudget(l Level) int {
	switch l {
	case LevelMinimal:
		return 1024
	case LevelLow:
		return 2048
	case LevelMedium:
		return 8192
	case LevelHigh:
		return 16384
	case LevelXHigh:
		return 32768
	case LevelMax:
		return 65536
	}
	return 0
}

func joinURL(base, path string) string {
	return strings.TrimRight(base, "/") + path
}

func schemaOrEmpty(s json.RawMessage) json.RawMessage {
	if len(s) == 0 {
		return json.RawMessage(`{"type":"object","properties":{}}`)
	}
	return s
}

// Drivers maps a Model.API name to its implementation.
func Drivers(client *http.Client) map[string]Driver {
	if client == nil {
		client = &http.Client{Timeout: 0}
	}
	completions, responses := &OpenAICompletions{HTTP: client}, &OpenAIResponses{HTTP: client}
	return map[string]Driver{
		"openai-completions":      completions,
		"anthropic-messages":      &AnthropicMessages{HTTP: client},
		"openai-responses":        responses,
		APICopilot:                &Copilot{Next: completions},
		APICopilotResponses:       &Copilot{Next: responses},
		APICopilotMessages:        &Copilot{Next: &AnthropicMessages{HTTP: client, Plain: true}, Claude: true},
		"openai-codex":            Codex(client),
		"google-generate-content": &GoogleGenerateContent{HTTP: client},
		"google-antigravity":      &GoogleGenerateContent{HTTP: client, Envelope: true},
	}
}
