package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"net/http"
	"net/url"
	"strings"
)

// GoogleGenerateContent speaks the Gemini generateContent protocol
// (streaming over SSE).
type GoogleGenerateContent struct {
	HTTP *http.Client
	// Envelope switches to the Cloud Code Assist shape used by Antigravity:
	// the request is wrapped with project/model/requestId and every stream
	// chunk arrives inside {"response": ...}.
	Envelope bool
}

// dummySignature is accepted by Gemini 3 for function calls that carry no
// signature of their own (e.g. written by another model).
const dummySignature = "skip_thought_signature_validator"

func (d *GoogleGenerateContent) Stream(ctx context.Context, m Model, auth Auth, r Request) iter.Seq[Event] {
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
			hdr["x-goog-api-key"] = auth.APIKey
		}
		for k, v := range m.Headers {
			hdr[k] = v
		}
		for k, v := range auth.Header {
			hdr[k] = v
		}

		u := joinURL(m.BaseURL, "/models/"+url.PathEscape(m.ID)+":streamGenerateContent") + "?alt=sse"
		var body any = d.body(m, r)
		if d.Envelope {
			// buildAntigravityUpstreamHTTPRequest: POST <base>/v1internal:streamGenerateContent?alt=sse
			u = joinURL(m.BaseURL, "/v1internal:streamGenerateContent") + "?alt=sse"
			if _, ok := hdr["User-Agent"]; !ok {
				hdr["User-Agent"] = AntigravityUserAgent
			}
			body = antigravityEnvelope(m, auth, r, body.(map[string]any))
		}
		resp, err := post(ctx, d.HTTP, u, hdr, body)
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
		finished := false
		calls := 0
		var streamErr error
		err = readSSE(resp.Body, func(_, data string) bool {
			var c gChunk
			if d.Envelope {
				var env struct {
					Response json.RawMessage `json:"response"`
					Error    *struct {
						Code    int    `json:"code"`
						Message string `json:"message"`
					} `json:"error"`
				}
				if json.Unmarshal([]byte(data), &env) != nil {
					return true
				}
				if env.Error != nil {
					streamErr = &ProviderError{Status: env.Error.Code, Body: env.Error.Message}
					return false
				}
				data = string(env.Response)
			}
			if json.Unmarshal([]byte(data), &c) != nil {
				return true
			}
			if c.Error != nil {
				streamErr = &ProviderError{Status: c.Error.Code, Body: c.Error.Message}
				return false
			}
			if um := c.UsageMetadata; um != nil {
				usage = Usage{
					Input: um.PromptTokenCount - um.CachedContentTokenCount, CacheRead: um.CachedContentTokenCount,
					Output: um.CandidatesTokenCount + um.ThoughtsTokenCount, Reasoning: um.ThoughtsTokenCount,
				}
			}
			for _, cand := range c.Candidates {
				for _, p := range cand.Content.Parts {
					switch {
					case p.FunctionCall != nil:
						id := p.FunctionCall.ID
						if id == "" {
							id = fmt.Sprintf("%s_%d", p.FunctionCall.Name, calls)
						}
						part := b.startCall(calls, id, p.FunctionCall.Name)
						args := p.FunctionCall.Args
						if len(args) == 0 {
							args = json.RawMessage("{}")
						}
						b.callArgs(calls, string(args))
						b.msg.Parts[b.idx[calls]].Signature = p.ThoughtSignature
						calls++
						if !yield(Event{Type: EvToolStart, Part: part}) {
							return false
						}
					case p.Text != "" && p.Thought:
						b.addText(Thinking, p.Text)
						if p.ThoughtSignature != "" {
							b.msg.Parts[len(b.msg.Parts)-1].Signature = p.ThoughtSignature
						}
						if !yield(Event{Type: EvThinkingDelta, Delta: p.Text}) {
							return false
						}
					case p.Text != "":
						b.addText(Text, p.Text)
						if !yield(Event{Type: EvTextDelta, Delta: p.Text}) {
							return false
						}
					}
				}
				if cand.FinishReason != "" {
					finished = true
					if cand.FinishReason == "MAX_TOKENS" {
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
		if !finished && len(b.msg.Parts) == 0 {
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

type gChunk struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text             string `json:"text"`
				Thought          bool   `json:"thought"`
				ThoughtSignature string `json:"thoughtSignature"`
				FunctionCall     *struct {
					ID   string          `json:"id"`
					Name string          `json:"name"`
					Args json.RawMessage `json:"args"`
				} `json:"functionCall"`
			} `json:"parts"`
		} `json:"content"`
		FinishReason string `json:"finishReason"`
	} `json:"candidates"`
	UsageMetadata *struct {
		PromptTokenCount        int `json:"promptTokenCount"`
		CachedContentTokenCount int `json:"cachedContentTokenCount"`
		CandidatesTokenCount    int `json:"candidatesTokenCount"`
		ThoughtsTokenCount      int `json:"thoughtsTokenCount"`
	} `json:"usageMetadata"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (d *GoogleGenerateContent) body(m Model, r Request) map[string]any {
	gemini3 := strings.Contains(m.ID, "gemini-3")
	claude := strings.Contains(m.ID, "claude")
	names := map[string]string{} // call id -> function name
	var contents []map[string]any
	var results []map[string]any // consecutive tool results share one turn
	flush := func() {
		if len(results) > 0 {
			contents = append(contents, map[string]any{"role": "user", "parts": results})
			results = nil
		}
	}
	for _, msg := range Transform(r.Messages, m, 64) {
		if msg.Role != Tool {
			flush()
		}
		switch msg.Role {
		case User:
			parts := []map[string]any{{"text": msg.Text()}}
			for _, p := range msg.Images() {
				parts = append(parts, map[string]any{"inlineData": map[string]any{"mimeType": p.Mime, "data": p.Data}})
			}
			contents = append(contents, map[string]any{"role": "user", "parts": parts})
		case Tool:
			resp := map[string]any{"output": msg.Text()}
			if msg.IsError {
				resp = map[string]any{"error": msg.Text()}
			}
			fr := map[string]any{"name": names[msg.ToolCallID], "response": resp}
			if d.Envelope && claude {
				fr["id"] = msg.ToolCallID
			}
			results = append(results, map[string]any{"functionResponse": fr})
		case Assistant:
			same := sameModel(msg.Origin, m)
			firstCall := true
			var parts []map[string]any
			for _, p := range msg.Parts {
				switch p.Kind {
				case Text:
					parts = append(parts, map[string]any{"text": p.Text})
				case Thinking:
					// Claude behind Cloud Code wants its signed thinking back
					// (SanitizeAntigravityClaudeGeminiRequestSignatures keeps valid ones).
					if d.Envelope && claude && same && p.Signature != "" {
						parts = append(parts, map[string]any{"text": p.Text, "thought": true, "thoughtSignature": p.Signature})
					}
				case ToolCall:
					names[p.ID] = p.Name
					args := p.Args
					if len(args) == 0 {
						args = json.RawMessage("{}")
					}
					call := map[string]any{"name": p.Name, "args": args}
					if d.Envelope && claude {
						call["id"] = p.ID
					}
					fc := map[string]any{"functionCall": call}
					switch {
					case same && p.Signature != "":
						fc["thoughtSignature"] = p.Signature
					case d.Envelope && strings.Contains(m.ID, "gemini") && firstCall:
						// signature/gemini_validation.go: the sentinel goes on the first
						// functionCall of a turn that has no signature of its own.
						fc["thoughtSignature"] = dummySignature
					case !d.Envelope && gemini3:
						fc["thoughtSignature"] = dummySignature
					}
					firstCall = false
					parts = append(parts, fc)
				}
			}
			if len(parts) > 0 {
				contents = append(contents, map[string]any{"role": "model", "parts": parts})
			}
		}
	}
	flush()
	if d.Envelope {
		contents = agMergeUsers(contents)
	}

	body := map[string]any{"contents": contents}
	if r.System != "" {
		body["systemInstruction"] = map[string]any{"parts": []map[string]any{{"text": r.System}}}
		if d.Envelope {
			body["systemInstruction"] = agSystem(r.System)
		}
	}
	gen := map[string]any{}
	// The Cloud Code route drops maxOutputTokens for everything but Claude
	// (stripAntigravityMaxOutputTokensDoc); Claude keeps it, capped at the model max.
	if mt := firstPositive(r.MaxTokens, m.MaxOutput); mt > 0 && (!d.Envelope || claude) {
		if d.Envelope && m.MaxOutput > 0 && mt > m.MaxOutput {
			mt = m.MaxOutput
		}
		gen["maxOutputTokens"] = mt
	}
	if d.Envelope {
		if tc := agThinking(m, r, firstPositive(r.MaxTokens, m.MaxOutput)); tc != nil {
			gen["thinkingConfig"] = tc
		}
	} else if m.Reasoning && r.Thinking != "" && r.Thinking != LevelOff {
		tc := map[string]any{"includeThoughts": true}
		if gemini3 {
			lvl := "high"
			if r.Thinking == LevelMinimal || r.Thinking == LevelLow {
				lvl = "low"
			}
			tc["thinkingLevel"] = lvl
		} else {
			tc["thinkingBudget"] = levelBudget(r.Thinking)
		}
		gen["thinkingConfig"] = tc
	}
	if len(gen) > 0 {
		body["generationConfig"] = gen
	}
	if len(r.Tools) > 0 {
		var decl []map[string]any
		for _, t := range r.Tools {
			var schema any = schemaOrEmpty(t.Schema)
			if d.Envelope {
				// ConvertGeminiRequestToAntigravity: parameters -> parametersJsonSchema,
				// then sanitizeAntigravityToolSchemas cleans it.
				schema = agSchema(t.Schema, agNeedsPlaceholder(m.ID))
			}
			decl = append(decl, map[string]any{"name": t.Name, "description": t.Description, "parametersJsonSchema": schema})
		}
		body["tools"] = []map[string]any{{"functionDeclarations": decl}}
		if d.Envelope && claude {
			// shouldApplyClaudeValidated: Claude runs in VALIDATED mode.
			body["toolConfig"] = map[string]any{"functionCallingConfig": map[string]any{"mode": "VALIDATED"}}
		}
	}
	return body
}
