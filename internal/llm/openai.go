package llm

import (
	"context"
	"encoding/json"
	"iter"
	"net/http"
)

// OpenAICompletions speaks the OpenAI Chat Completions protocol, which most
// providers in the catalog offer.
type OpenAICompletions struct{ HTTP *http.Client }

func (d *OpenAICompletions) Stream(ctx context.Context, m Model, auth Auth, r Request) iter.Seq[Event] {
	return func(yield func(Event) bool) {
		b := newBuilder(m)
		fail := func(err error) {
			msg := errMessage(m, b.finish(), err, ctx)
			yield(Event{Type: EvError, Message: &msg})
		}

		hdr := map[string]string{}
		switch {
		case auth.Bearer != "":
			hdr["Authorization"] = "Bearer " + auth.Bearer
		case auth.APIKey != "":
			hdr["Authorization"] = "Bearer " + auth.APIKey
		}
		for k, v := range m.Headers {
			hdr[k] = v
		}
		for k, v := range auth.Header {
			hdr[k] = v
		}

		resp, err := post(ctx, d.HTTP, joinURL(m.BaseURL, "/chat/completions"), hdr, d.body(m, r))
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
		stopped := false
		var streamErr error
		err = readSSE(resp.Body, func(_, data string) bool {
			if data == "[DONE]" {
				return false
			}
			var c oaChunk
			if json.Unmarshal([]byte(data), &c) != nil {
				return true
			}
			if c.Error != nil {
				streamErr = &ProviderError{Status: 500, Body: c.Error.Message}
				return false
			}
			if c.Usage != nil {
				cached := c.Usage.PromptTokensDetails.CachedTokens
				usage = Usage{
					Input: c.Usage.PromptTokens - cached, CacheRead: cached,
					Output: c.Usage.CompletionTokens, Reasoning: c.Usage.CompletionTokensDetails.ReasoningTokens,
				}
			}
			for _, ch := range c.Choices {
				dl := ch.Delta
				if t := firstNonNil(dl.ReasoningContent, dl.Reasoning); t != nil && *t != "" {
					b.addText(Thinking, *t)
					if !yield(Event{Type: EvThinkingDelta, Delta: *t}) {
						return false
					}
				}
				if dl.Content != nil && *dl.Content != "" {
					b.addText(Text, *dl.Content)
					if !yield(Event{Type: EvTextDelta, Delta: *dl.Content}) {
						return false
					}
				}
				for _, tc := range dl.ToolCalls {
					if _, ok := b.calls[tc.Index]; !ok {
						p := b.startCall(tc.Index, tc.ID, tc.Function.Name)
						if !yield(Event{Type: EvToolStart, Part: p}) {
							return false
						}
					}
					b.callArgs(tc.Index, tc.Function.Arguments)
				}
				if ch.FinishReason != nil && *ch.FinishReason != "" {
					stopped = true
					switch *ch.FinishReason {
					case "tool_calls", "function_call":
						stop = StopTool
					case "length":
						stop = StopLength
					}
				}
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
		if !stopped && len(b.calls) == 0 && len(b.msg.Parts) == 0 {
			fail(&ProviderError{Status: 502, Body: "stream ended without content"})
			return
		}
		msg := b.finish()
		if len(msg.ToolCalls()) > 0 && stop == StopEnd {
			stop = StopTool
		}
		msg.Usage, msg.Stop = usage, stop
		yield(Event{Type: EvDone, Message: &msg})
	}
}

func firstNonNil(a, b *string) *string {
	if a != nil {
		return a
	}
	return b
}

type oaChunk struct {
	Choices []struct {
		Delta struct {
			Content          *string `json:"content"`
			ReasoningContent *string `json:"reasoning_content"`
			Reasoning        *string `json:"reasoning"`
			ToolCalls        []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens        int `json:"prompt_tokens"`
		CompletionTokens    int `json:"completion_tokens"`
		PromptTokensDetails struct {
			CachedTokens int `json:"cached_tokens"`
		} `json:"prompt_tokens_details"`
		CompletionTokensDetails struct {
			ReasoningTokens int `json:"reasoning_tokens"`
		} `json:"completion_tokens_details"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (d *OpenAICompletions) body(m Model, r Request) map[string]any {
	msgs := []map[string]any{}
	if r.System != "" {
		role := "system"
		if m.Compat.DeveloperRole && m.Reasoning {
			role = "developer"
		}
		msgs = append(msgs, map[string]any{"role": role, "content": r.System})
	}
	for _, msg := range Transform(r.Messages, m, 40) {
		switch msg.Role {
		case User:
			var content any = msg.Text()
			if pics := msg.Images(); len(pics) > 0 {
				parts := []map[string]any{{"type": "text", "text": msg.Text()}}
				for _, p := range pics {
					parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]any{"url": p.dataURL()}})
				}
				content = parts
			}
			msgs = append(msgs, map[string]any{"role": "user", "content": content})
		case Tool:
			msgs = append(msgs, map[string]any{"role": "tool", "tool_call_id": msg.ToolCallID, "content": msg.Text()})
		case Assistant:
			am := map[string]any{"role": "assistant"}
			if t := msg.Text(); t != "" {
				am["content"] = t
			} else {
				am["content"] = nil
			}
			var calls []map[string]any
			for _, c := range msg.ToolCalls() {
				calls = append(calls, map[string]any{
					"id": c.ID, "type": "function",
					"function": map[string]any{"name": c.Name, "arguments": string(c.Args)},
				})
			}
			if calls != nil {
				am["tool_calls"] = calls
			}
			msgs = append(msgs, am)
		}
	}

	body := map[string]any{"model": m.ID, "messages": msgs, "stream": true}
	if !m.Compat.NoStreamUsage {
		body["stream_options"] = map[string]any{"include_usage": true}
	}
	field := m.Compat.MaxTokensField
	if field == "" {
		field = "max_tokens"
	}
	if mt := firstPositive(r.MaxTokens, m.MaxOutput); mt > 0 {
		body[field] = mt
	}
	if m.Reasoning && r.Thinking != "" && r.Thinking != LevelOff {
		eff := string(r.Thinking)
		if r.Thinking == LevelXHigh {
			eff = "high"
		}
		body["reasoning_effort"] = eff
	}
	if len(r.Tools) > 0 {
		var tools []map[string]any
		for _, t := range r.Tools {
			tools = append(tools, map[string]any{"type": "function", "function": map[string]any{
				"name": t.Name, "description": t.Description, "parameters": schemaOrEmpty(t.Schema),
			}})
		}
		body["tools"] = tools
	}
	return body
}

func firstPositive(v ...int) int {
	for _, x := range v {
		if x > 0 {
			return x
		}
	}
	return 0
}
