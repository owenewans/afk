package llm

import (
	"context"
	"encoding/json"
	"iter"
	"net/http"
)

// AnthropicMessages speaks the Anthropic Messages protocol. Plain makes a
// Bearer token authenticate without the Claude Code identity (used by hosts
// that merely proxy the protocol, like Copilot).
type AnthropicMessages struct {
	HTTP  *http.Client
	Plain bool
}

// OAuthIdentity is the system block Anthropic requires first when a
// subscription (OAuth) token is used. It is only sent with Auth.Bearer.
const OAuthIdentity = "You are Claude Code, Anthropic's official CLI for Claude."

func (d *AnthropicMessages) Stream(ctx context.Context, m Model, auth Auth, r Request) iter.Seq[Event] {
	return func(yield func(Event) bool) {
		b := newBuilder(m)
		fail := func(err error) {
			msg := errMessage(m, b.finish(), err, ctx)
			yield(Event{Type: EvError, Message: &msg})
		}

		oauth := auth.Bearer != "" && !d.Plain
		hdr := map[string]string{"anthropic-version": "2023-06-01"}
		path := "/v1/messages"
		thinking := m.Reasoning && levelBudget(r.Thinking) > 0
		switch {
		case oauth:
			for k, v := range claudeHeaders(auth, r.SessionID, thinking) {
				hdr[k] = v
			}
			path += "?beta=true"
		case auth.Bearer != "":
			hdr["Authorization"] = "Bearer " + auth.Bearer
		case auth.APIKey != "":
			hdr["x-api-key"] = auth.APIKey
		}
		for k, v := range m.Headers {
			hdr[k] = v
		}
		for k, v := range auth.Header {
			hdr[k] = v
		}

		var payload any = d.body(m, r, oauth)
		if oauth { // the billing header carries a hash of the final body
			raw, err := json.Marshal(payload)
			if err != nil {
				fail(err)
				return
			}
			payload = json.RawMessage(signClaudeBody(raw))
		}
		resp, err := post(ctx, d.HTTP, joinURL(m.BaseURL, path), hdr, payload)
		if err != nil {
			fail(err)
			return
		}
		defer resp.Body.Close()
		if !yield(Event{Type: EvStart}) {
			return
		}

		var usage Usage
		stop := StopEnd
		var streamErr error
		kinds := map[int]string{} // block index -> text | thinking | tool_use
		err = readSSE(resp.Body, func(ev, data string) bool {
			var e anEvent
			if json.Unmarshal([]byte(data), &e) != nil {
				return true
			}
			switch e.Type {
			case "message_start":
				u := e.Message.Usage
				usage.Input, usage.CacheRead, usage.CacheWrite = u.InputTokens, u.CacheReadInputTokens, u.CacheCreationInputTokens
				usage.Output = u.OutputTokens
			case "content_block_start":
				cb := e.ContentBlock
				kinds[e.Index] = cb.Type
				switch cb.Type {
				case "tool_use":
					p := b.startCall(e.Index, cb.ID, afkToolName(oauth, cb.Name))
					if !yield(Event{Type: EvToolStart, Part: p}) {
						return false
					}
				case "redacted_thinking":
					b.msg.Parts = append(b.msg.Parts, Part{Kind: Thinking, Redacted: true, Signature: cb.Data})
				}
			case "content_block_delta":
				dl := e.Delta
				switch dl.Type {
				case "text_delta":
					b.addText(Text, dl.Text)
					if !yield(Event{Type: EvTextDelta, Delta: dl.Text}) {
						return false
					}
				case "thinking_delta":
					b.addText(Thinking, dl.Thinking)
					if !yield(Event{Type: EvThinkingDelta, Delta: dl.Thinking}) {
						return false
					}
				case "signature_delta":
					if n := len(b.msg.Parts); n > 0 && b.msg.Parts[n-1].Kind == Thinking {
						b.msg.Parts[n-1].Signature += dl.Signature
					}
				case "input_json_delta":
					b.callArgs(e.Index, dl.PartialJSON)
				}
			case "message_delta":
				switch e.Delta.StopReason {
				case "tool_use":
					stop = StopTool
				case "max_tokens":
					stop = StopLength
				}
				if e.Usage != nil {
					usage.Output = e.Usage.OutputTokens
				}
			case "error":
				streamErr = &ProviderError{Status: 529, Body: e.Error.Type + ": " + e.Error.Message}
				return false
			case "message_stop":
				return false
			}
			return true
		})
		if err == nil {
			err = streamErr
		}
		if err != nil {
			fail(err)
			return
		}
		msg := b.finish()
		msg.Usage, msg.Stop = usage, stop
		yield(Event{Type: EvDone, Message: &msg})
	}
}

type anUsage struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
}

type anEvent struct {
	Type         string                  `json:"type"`
	Index        int                     `json:"index"`
	Message      struct{ Usage anUsage } `json:"message"`
	ContentBlock struct {
		Type, ID, Name, Data string
	} `json:"content_block"`
	Delta struct {
		Type        string `json:"type"`
		Text        string `json:"text"`
		Thinking    string `json:"thinking"`
		Signature   string `json:"signature"`
		PartialJSON string `json:"partial_json"`
		StopReason  string `json:"stop_reason"`
	} `json:"delta"`
	Usage *anUsage                       `json:"usage"`
	Error struct{ Type, Message string } `json:"error"`
}

var cacheCtl = map[string]any{"type": "ephemeral"}

func (d *AnthropicMessages) body(m Model, r Request, oauth bool) map[string]any {
	var system []map[string]any
	if oauth { // Claude Code's system prefix: billing header, then identity
		first := ""
		for _, msg := range r.Messages {
			if msg.Role == User {
				first = msg.Text()
				break
			}
		}
		system = append(system,
			map[string]any{"type": "text", "text": claudeBillingHeader(first)},
			map[string]any{"type": "text", "text": OAuthIdentity})
	}
	if r.System != "" {
		system = append(system, map[string]any{"type": "text", "text": r.System})
	}
	if n := len(system); n > 0 {
		system[n-1]["cache_control"] = cacheCtl // the system prompt is the stable prefix
	}

	var msgs []map[string]any
	var pendingResults []map[string]any
	flushResults := func() {
		if len(pendingResults) > 0 {
			msgs = append(msgs, map[string]any{"role": "user", "content": pendingResults})
			pendingResults = nil
		}
	}
	for _, msg := range Transform(r.Messages, m, 64) {
		if msg.Role != Tool {
			flushResults()
		}
		switch msg.Role {
		case User:
			blocks := []map[string]any{{"type": "text", "text": msg.Text()}}
			for _, p := range msg.Images() {
				blocks = append(blocks, map[string]any{"type": "image", "source": map[string]any{"type": "base64", "media_type": p.Mime, "data": p.Data}})
			}
			msgs = append(msgs, map[string]any{"role": "user", "content": blocks})
		case Tool:
			pendingResults = append(pendingResults, map[string]any{
				"type": "tool_result", "tool_use_id": msg.ToolCallID, "is_error": msg.IsError, "content": msg.Text(),
			})
		case Assistant:
			var blocks []map[string]any
			for _, p := range msg.Parts {
				switch p.Kind {
				case Text:
					blocks = append(blocks, map[string]any{"type": "text", "text": p.Text})
				case Thinking:
					if p.Redacted {
						blocks = append(blocks, map[string]any{"type": "redacted_thinking", "data": p.Signature})
					} else {
						blocks = append(blocks, map[string]any{"type": "thinking", "thinking": p.Text, "signature": p.Signature})
					}
				case ToolCall:
					args := p.Args
					if len(args) == 0 {
						args = json.RawMessage("{}")
					}
					blocks = append(blocks, map[string]any{"type": "tool_use", "id": p.ID, "name": claudeToolName(oauth, p.Name), "input": args})
				}
			}
			msgs = append(msgs, map[string]any{"role": "assistant", "content": blocks})
		}
	}
	flushResults()
	// cache everything up to the newest message
	if n := len(msgs); n > 0 {
		if blocks, ok := msgs[n-1]["content"].([]map[string]any); ok && len(blocks) > 0 {
			blocks[len(blocks)-1]["cache_control"] = cacheCtl
		}
	}

	maxTokens := firstPositive(r.MaxTokens, m.MaxOutput, 8192)
	body := map[string]any{"model": m.ID, "messages": msgs, "stream": true, "max_tokens": maxTokens}
	if len(system) > 0 {
		body["system"] = system
	}
	if oauth {
		body["metadata"] = map[string]any{"user_id": claudeUserID(r.SessionID)}
	}
	if budget := levelBudget(r.Thinking); m.Reasoning && budget > 0 {
		budget = min(budget, maxTokens-1)
		if budget >= 1024 {
			body["thinking"] = map[string]any{"type": "enabled", "budget_tokens": budget}
		}
	}
	if len(r.Tools) > 0 {
		var tools []map[string]any
		for _, t := range r.Tools {
			tools = append(tools, map[string]any{"name": claudeToolName(oauth, t.Name), "description": t.Description, "input_schema": schemaOrEmpty(t.Schema)})
		}
		tools[len(tools)-1]["cache_control"] = cacheCtl
		body["tools"] = tools
	}
	return body
}
