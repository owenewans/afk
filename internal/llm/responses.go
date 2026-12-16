package llm

import (
	"context"
	"encoding/json"
	"iter"
	"net/http"
)

// OpenAIResponses speaks the OpenAI Responses protocol. Requests are
// stateless (store=false); reasoning items are replayed to the model that
// wrote them, encrypted content included.
type OpenAIResponses struct {
	HTTP *http.Client
	// Variants of the same wire format (see codex.go); all optional.
	Path    string                          // default "/responses"
	Headers func(Request) map[string]string // extra request headers
	Tweak   func(body map[string]any)       // last edit of the request body
}

func (d *OpenAIResponses) Stream(ctx context.Context, m Model, auth Auth, r Request) iter.Seq[Event] {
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
		if d.Headers != nil {
			for k, v := range d.Headers(r) {
				hdr[k] = v
			}
		}
		for k, v := range m.Headers {
			hdr[k] = v
		}
		for k, v := range auth.Header {
			hdr[k] = v
		}

		resp, err := post(ctx, d.HTTP, joinURL(m.BaseURL, firstNonEmpty(d.Path, "/responses")), hdr, d.body(m, r))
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
		done := false
		var streamErr error
		reasoning := map[int]int{} // output index -> part index
		err = readSSE(resp.Body, func(_, data string) bool {
			if data == "[DONE]" {
				return false
			}
			var e rsEvent
			if json.Unmarshal([]byte(data), &e) != nil {
				return true
			}
			switch e.Type {
			case "response.output_item.added":
				switch e.Item.Type {
				case "reasoning":
					b.msg.Parts = append(b.msg.Parts, Part{Kind: Thinking})
					reasoning[e.OutputIndex] = len(b.msg.Parts) - 1
				case "function_call":
					p := b.startCall(e.OutputIndex, e.Item.CallID, e.Item.Name)
					if !yield(Event{Type: EvToolStart, Part: p}) {
						return false
					}
				}
			case "response.reasoning_summary_text.delta":
				if i, ok := reasoning[e.OutputIndex]; ok && e.Delta != "" {
					b.msg.Parts[i].Text += e.Delta
					if !yield(Event{Type: EvThinkingDelta, Delta: e.Delta}) {
						return false
					}
				}
			case "response.reasoning_summary_part.done":
				// separate summary sections with a blank line
				if i, ok := reasoning[e.OutputIndex]; ok && b.msg.Parts[i].Text != "" {
					b.msg.Parts[i].Text += "\n\n"
				}
			case "response.output_text.delta", "response.refusal.delta":
				if e.Delta != "" {
					b.addText(Text, e.Delta)
					if !yield(Event{Type: EvTextDelta, Delta: e.Delta}) {
						return false
					}
				}
			case "response.function_call_arguments.delta":
				b.callArgs(e.OutputIndex, e.Delta)
			case "response.output_item.done":
				switch e.Item.Type {
				case "reasoning":
					if i, ok := reasoning[e.OutputIndex]; ok {
						b.msg.Parts[i].Signature = string(e.RawItem)
					}
				case "function_call":
					if w := b.calls[e.OutputIndex]; w != nil && e.Item.Arguments != "" {
						w.Reset()
						w.WriteString(e.Item.Arguments)
					}
				}
			case "response.completed", "response.incomplete":
				done = true
				if e.Response.Status == "incomplete" || e.Type == "response.incomplete" {
					stop = StopLength
				}
				if u := e.Response.Usage; u != nil {
					usage = Usage{
						Input:     u.InputTokens - u.InputTokensDetails.CachedTokens,
						CacheRead: u.InputTokensDetails.CachedTokens,
						Output:    u.OutputTokens, Reasoning: u.OutputTokensDetails.ReasoningTokens,
					}
				}
				return false
			case "response.failed":
				msg := "response failed"
				if e.Response.Error != nil && e.Response.Error.Message != "" {
					msg = e.Response.Error.Message
				}
				streamErr = &ProviderError{Status: 500, Body: msg}
				return false
			case "error":
				streamErr = &ProviderError{Status: 500, Body: firstNonEmpty(e.Message, e.Error.Message)}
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
		if !done {
			fail(&ProviderError{Status: 502, Body: "stream ended before response.completed"})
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

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

type rsEvent struct {
	Type        string `json:"type"`
	OutputIndex int    `json:"output_index"`
	Delta       string `json:"delta"`
	Message     string `json:"message"`
	Error       struct {
		Message string `json:"message"`
	} `json:"error"`
	Item struct {
		Type      string `json:"type"`
		CallID    string `json:"call_id"`
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"-"`
	RawItem  json.RawMessage `json:"item"`
	Response struct {
		Status string `json:"status"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
		Usage *struct {
			InputTokens        int `json:"input_tokens"`
			OutputTokens       int `json:"output_tokens"`
			InputTokensDetails struct {
				CachedTokens int `json:"cached_tokens"`
			} `json:"input_tokens_details"`
			OutputTokensDetails struct {
				ReasoningTokens int `json:"reasoning_tokens"`
			} `json:"output_tokens_details"`
		} `json:"usage"`
	} `json:"response"`
}

// UnmarshalJSON fills Item from the raw "item" object as well.
func (e *rsEvent) UnmarshalJSON(b []byte) error {
	type plain rsEvent
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*e = rsEvent(p)
	if len(e.RawItem) > 0 {
		json.Unmarshal(e.RawItem, &e.Item)
	}
	return nil
}

func (d *OpenAIResponses) body(m Model, r Request) map[string]any {
	input := []map[string]any{}
	for _, msg := range Transform(r.Messages, m, 64) {
		switch msg.Role {
		case User:
			content := []map[string]any{{"type": "input_text", "text": msg.Text()}}
			for _, p := range msg.Images() {
				content = append(content, map[string]any{"type": "input_image", "image_url": p.dataURL()})
			}
			input = append(input, map[string]any{"role": "user", "content": content})
		case Tool:
			input = append(input, map[string]any{"type": "function_call_output", "call_id": msg.ToolCallID, "output": msg.Text()})
		case Assistant:
			for _, p := range msg.Parts {
				switch p.Kind {
				case Thinking:
					var item map[string]any
					if p.Signature != "" && json.Unmarshal([]byte(p.Signature), &item) == nil {
						input = append(input, item)
					}
				case Text:
					input = append(input, map[string]any{"type": "message", "role": "assistant",
						"content": []map[string]any{{"type": "output_text", "text": p.Text}}})
				case ToolCall:
					input = append(input, map[string]any{"type": "function_call", "call_id": p.ID, "name": p.Name, "arguments": string(p.Args)})
				}
			}
		}
	}

	body := map[string]any{"model": m.ID, "input": input, "stream": true, "store": false}
	if r.System != "" {
		body["instructions"] = r.System
	}
	if r.SessionID != "" {
		body["prompt_cache_key"] = r.SessionID
	}
	if mt := firstPositive(r.MaxTokens, m.MaxOutput); mt > 0 {
		body["max_output_tokens"] = mt
	}
	if m.Reasoning {
		if r.Thinking != "" && r.Thinking != LevelOff {
			body["reasoning"] = map[string]any{"effort": string(r.Thinking), "summary": "auto"}
		}
		body["include"] = []string{"reasoning.encrypted_content"}
	}
	if len(r.Tools) > 0 {
		var tools []map[string]any
		for _, t := range r.Tools {
			tools = append(tools, map[string]any{"type": "function", "name": t.Name,
				"description": t.Description, "parameters": schemaOrEmpty(t.Schema), "strict": false})
		}
		body["tools"] = tools
	}
	if d.Tweak != nil {
		d.Tweak(body)
	}
	return body
}
