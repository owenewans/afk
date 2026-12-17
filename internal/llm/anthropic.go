package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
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
		url := anthropicURL(m.BaseURL)
		var payload any
		var names claudeAliases
		var st *claudeSession
		if oauth {
			var body map[string]any
			var promptID string
			body, names, st, promptID = d.oauthBody(m, r, auth)
			for k, v := range claudeHeaders(auth, r.SessionID, promptID) {
				hdr[k] = v
			}
			hdr["Anthropic-Beta"] = claudeBetas(m.ID, body)
			url += "?beta=true"
			raw, err := marshalOrdered(body, claudeKeyOrder)
			if err != nil {
				fail(err)
				return
			}
			payload = json.RawMessage(signClaudeBody(raw)) // the billing header carries a hash of the final body
		} else {
			switch {
			case auth.Bearer != "":
				hdr["Authorization"] = "Bearer " + auth.Bearer
			case auth.APIKey != "":
				hdr["x-api-key"] = auth.APIKey
			}
			payload = d.body(m, r)
		}
		for k, v := range m.Headers {
			hdr[k] = v
		}
		for k, v := range auth.Header {
			hdr[k] = v
		}

		resp, err := post(ctx, d.HTTP, url, hdr, payload)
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
		var msgID string
		err = readSSE(resp.Body, func(ev, data string) bool {
			var e anEvent
			if json.Unmarshal([]byte(data), &e) != nil {
				return true
			}
			switch e.Type {
			case "message_start":
				msgID = e.Message.ID
				u := e.Message.Usage
				usage.Input, usage.CacheRead, usage.CacheWrite = u.InputTokens, u.CacheReadInputTokens, u.CacheCreationInputTokens
				usage.Output = u.OutputTokens
			case "content_block_start":
				cb := e.ContentBlock
				switch cb.Type {
				case "tool_use":
					p := b.startCall(e.Index, cb.ID, names.local(cb.Name))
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
					} else { // a thinking block whose text was omitted
						b.msg.Parts = append(b.msg.Parts, Part{Kind: Thinking, Signature: dl.Signature})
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
		if st != nil {
			st.done(resp.Header.Get("Request-Id"), msgID)
		}
		msg := b.finish()
		msg.Usage, msg.Stop = usage, stop
		yield(Event{Type: EvDone, Message: &msg})
	}
}

// anthropicURL is the Messages endpoint under a base URL. Catalog bases end in
// /v1 (models.dev style); the path carries its own /v1, as in CLIProxyAPI's
// fmt.Sprintf("%s/v1/messages?beta=true", baseURL).
func anthropicURL(base string) string {
	base = strings.TrimRight(base, "/")
	base = strings.TrimSuffix(base, "/v1")
	if base == "" {
		base = "https://api.anthropic.com"
	}
	return base + "/v1/messages"
}

type anUsage struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
}

type anEvent struct {
	Type    string `json:"type"`
	Index   int    `json:"index"`
	Message struct {
		ID    string  `json:"id"`
		Usage anUsage `json:"usage"`
	} `json:"message"`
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

// --- JSON with a fixed key order ---

// jobj is a JSON object that keeps its key order, so subscription requests go
// out in Claude Code's wire order rather than Go's sorted map order.
type jobj []jkv

type jkv struct {
	k string
	v any
}

func (o jobj) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, kv := range o {
		if i > 0 {
			buf.WriteByte(',')
		}
		k, _ := json.Marshal(kv.k)
		buf.Write(k)
		buf.WriteByte(':')
		v, err := marshalNoEscape(kv.v)
		if err != nil {
			return nil, err
		}
		buf.Write(v)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

func (o jobj) get(k string) any {
	for _, kv := range o {
		if kv.k == k {
			return kv.v
		}
	}
	return nil
}

// marshalNoEscape is json.Marshal without HTML escaping, like JSON.stringify:
// "<system-reminder>" stays as it is.
func marshalNoEscape(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// anCache is cache_control in Claude Code's {type, ttl} order.
type anCache struct {
	Type string `json:"type"`
	TTL  string `json:"ttl,omitempty"`
}

var (
	cacheCtl   = anCache{Type: "ephemeral"}
	cacheCtl1h = anCache{Type: "ephemeral", TTL: "1h"} // OAuth credentials get the 1h pool (applyClaudeCacheControlTTLPolicyDoc)
)

func textBlock(s string) jobj { return jobj{{"type", "text"}, {"text", s}} }

// anMessages converts the history; name maps afk tool names to the ones sent.
func anMessages(m Model, r Request, name func(string) string) []jobj {
	var msgs []jobj
	var pending []jobj
	flush := func() {
		if len(pending) > 0 {
			msgs = append(msgs, jobj{{"role", "user"}, {"content", pending}})
			pending = nil
		}
	}
	for _, msg := range Transform(r.Messages, m, 64) {
		if msg.Role != Tool {
			flush()
		}
		switch msg.Role {
		case User:
			blocks := []jobj{textBlock(msg.Text())}
			for _, p := range msg.Images() {
				blocks = append(blocks, jobj{{"type", "image"}, {"source", jobj{{"type", "base64"}, {"media_type", p.Mime}, {"data", p.Data}}}})
			}
			msgs = append(msgs, jobj{{"role", "user"}, {"content", blocks}})
		case Tool:
			res := jobj{{"type", "tool_result"}, {"tool_use_id", msg.ToolCallID}, {"content", msg.Text()}}
			if msg.IsError {
				res = append(res, jkv{"is_error", true})
			}
			pending = append(pending, res)
		case Assistant:
			var blocks []jobj
			for _, p := range msg.Parts {
				switch p.Kind {
				case Text:
					blocks = append(blocks, textBlock(p.Text))
				case Thinking:
					if p.Redacted {
						blocks = append(blocks, jobj{{"type", "redacted_thinking"}, {"data", p.Signature}})
					} else {
						blocks = append(blocks, jobj{{"type", "thinking"}, {"thinking", p.Text}, {"signature", p.Signature}})
					}
				case ToolCall:
					args := p.Args
					if len(args) == 0 {
						args = json.RawMessage("{}")
					}
					blocks = append(blocks, jobj{{"type", "tool_use"}, {"id", p.ID}, {"name", name(p.Name)}, {"input", args}})
				}
			}
			msgs = append(msgs, jobj{{"role", "assistant"}, {"content", blocks}})
		}
	}
	flush()
	return msgs
}

func blocksOf(msg jobj) []jobj {
	b, _ := msg.get("content").([]jobj)
	return b
}

// cacheLast puts a breakpoint on the newest message's last block.
func cacheLast(msgs []jobj, cc anCache) {
	if n := len(msgs); n > 0 {
		if b := blocksOf(msgs[n-1]); len(b) > 0 && b[len(b)-1].get("cache_control") == nil {
			b[len(b)-1] = append(b[len(b)-1], jkv{"cache_control", cc})
		}
	}
}

func identity(s string) string { return s }

// anEffort is the model's level closest to the requested one from below (the
// lowest level when nothing is lower), as thinking.ClampLevel does.
func anEffort(m Model, l Level) string {
	order := []string{"minimal", "low", "medium", "high", "xhigh", "max"}
	want := -1
	for i, o := range order {
		if o == string(l) {
			want = i
		}
	}
	for i := want; i >= 0; i-- {
		for _, e := range m.Efforts {
			if e == order[i] {
				return e
			}
		}
	}
	return m.Efforts[0]
}

// body is the request for API keys and plain Bearer hosts.
func (d *AnthropicMessages) body(m Model, r Request) map[string]any {
	msgs := anMessages(m, r, identity)
	cacheLast(msgs, cacheCtl)
	maxTokens := firstPositive(r.MaxTokens, m.MaxOutput, 8192)
	body := map[string]any{"model": m.ID, "messages": msgs, "stream": true, "max_tokens": maxTokens}
	if r.System != "" { // the system prompt is the stable prefix
		body["system"] = []jobj{append(textBlock(r.System), jkv{"cache_control", cacheCtl})}
	}
	on := m.Reasoning && r.Thinking != "" && r.Thinking != LevelOff
	switch {
	case on && len(m.Efforts) > 0 && !d.Plain: // level models think adaptively (thinking/provider/claude)
		body["thinking"] = map[string]any{"type": "adaptive"}
		body["output_config"] = map[string]any{"effort": anEffort(m, r.Thinking)}
	case on:
		if budget := min(levelBudget(r.Thinking), maxTokens-1); budget >= 1024 {
			body["thinking"] = map[string]any{"type": "enabled", "budget_tokens": budget}
		}
	}
	if len(r.Tools) > 0 {
		var tools []jobj
		for _, t := range r.Tools {
			tools = append(tools, jobj{{"name", t.Name}, {"description", t.Description}, {"input_schema", schemaOrEmpty(t.Schema)}})
		}
		tools[len(tools)-1] = append(tools[len(tools)-1], jkv{"cache_control", cacheCtl})
		body["tools"] = tools
	}
	return body
}

// --- subscription (Claude Code) requests ---

// claudeSession carries what Claude Code remembers between the requests of
// one conversation: the previous request and message ids.
type claudeSession struct {
	mu               sync.Mutex
	prevReq, prevMsg string
}

var claudeSessions sync.Map // session id -> *claudeSession

func claudeSessionFor(id string) *claudeSession {
	v, _ := claudeSessions.LoadOrStore(id, &claudeSession{})
	return v.(*claudeSession)
}

func (s *claudeSession) done(reqID, msgID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if reqID != "" {
		s.prevReq = reqID
	}
	if msgID != "" {
		s.prevMsg = msgID
	}
}

// claudeKeyOrder is Claude Code's top-level body order (claudeCCH21220BaseBody
// in CLIProxyAPI's signing tests).
var claudeKeyOrder = []string{"model", "messages", "system", "tools", "metadata", "max_tokens", "thinking",
	"context_management", "output_config", "diagnostics", "stream"}

// marshalOrdered writes body's keys in order; unknown keys follow, sorted.
func marshalOrdered(body map[string]any, order []string) ([]byte, error) {
	var o jobj
	seen := map[string]bool{}
	for _, k := range order {
		if v, ok := body[k]; ok {
			o, seen[k] = append(o, jkv{k, v}), true
		}
	}
	var rest []string
	for k := range body {
		if !seen[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	for _, k := range rest {
		o = append(o, jkv{k, body[k]})
	}
	return marshalNoEscape(o)
}

// claudeFableReporting is the system block Claude Code appends for Fable 5.1
// (claudeCodeFableReportingOutcomes).
const claudeFableReporting = `# Reporting outcomes

Report what actually happened, not what you intended. When you say something is done, sent, saved, fixed, or verified, that claim must rest on a result you observed in this session — tool output, the file as it now reads, the page as it now loads — not on what the step should have produced. If you did not check, say you did not check. If any step failed, was skipped, or came back different from what you expected, say so in the first sentence of your report, before anything else, even when the rest of the work succeeded. Never quietly work around a failure in a way that makes it look resolved; a problem the user can see is recoverable, one your summary hides is not. When you stop before the task is complete, your first line says so plainly and names what is left. Do not describe partial work as done, and do not let a summary read as more certain than the evidence behind it.`

// claudeDateReminder is the currentDate block Claude Code puts first in the
// first user message (claudeCodeCurrentDateReminder).
func claudeDateReminder(date string) string {
	return "<system-reminder>\nAs you answer the user's questions, you can use the following context:\n# currentDate\nToday's date is " + date +
		".\n\n      IMPORTANT: this context may or may not be relevant to your tasks. You should not respond to this context unless it is highly relevant to your task.\n</system-reminder>\n\n"
}

func claudeSystemReminder(s string) string {
	if !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return "<system-reminder>\n" + s + "</system-reminder>"
}

// claudeTurn is cc_prompt_index (0-based, per user prompt) and cc_turn_index
// (1-based, per request within the prompt), counted from the history.
func claudeTurn(msgs []Message) (prompt, turn int) {
	prompt, turn = -1, 1
	for _, m := range msgs {
		switch m.Role {
		case User:
			prompt, turn = prompt+1, 1
		case Assistant:
			turn++
		}
	}
	return max(prompt, 0), turn
}

// claudeBillingHeader is system block 0 (generateBillingHeaderWithTurn):
// cc_version carries a 3-char hash of characters 4, 7 and 20 of the first
// user message; cch is filled in by signClaudeBody.
func claudeBillingHeader(firstUserText, prevReq, promptID string, prompt, turn int) string {
	var b strings.Builder
	b.WriteString("x-anthropic-billing-header: cc_version=" + ClaudeCLIVersion + "." + claudeFingerprint(firstUserText) +
		"; cc_entrypoint=" + ClaudeEntrypoint + "; cch=00000;")
	if prevReq != "" {
		b.WriteString(" cc_prev_req=" + prevReq + ";")
	}
	fmt.Fprintf(&b, " cc_prompt_id=%s; cc_turn_origin=human; cc_prompt_index=%d; cc_turn_index=%d;", promptID, prompt, turn)
	return b.String()
}

// oauthBody is the request as Claude Code sends it (applyCloaking with OAuth):
// system holds only the billing header and the CLI identity, the caller's
// system prompt moves into the conversation (a role=system turn after the
// first user message, or a <system-reminder> for models that reject one,
// #6432), the first user message starts with the currentDate reminder, tools
// travel under MCP aliases, and cache breakpoints use the 1h pool.
func (d *AnthropicMessages) oauthBody(m Model, r Request, auth Auth) (map[string]any, claudeAliases, *claudeSession, string) {
	var names []string
	for _, t := range r.Tools {
		names = append(names, t.Name)
	}
	al := newClaudeAliases(names)
	msgs := anMessages(m, r, al.upstream)

	sid := r.SessionID
	if sid == "" {
		sid = newUUID()
	}
	st := claudeSessionFor(sid)
	st.mu.Lock()
	prevReq, prevMsg := st.prevReq, st.prevMsg
	st.mu.Unlock()
	prompt, turn := claudeTurn(r.Messages)
	promptID := uuidFrom(fmt.Sprintf("afk-prompt:%s:%d", sid, prompt))

	first, date := "", time.Now()
	firstIdx := -1
	for _, msg := range r.Messages {
		if msg.Role == User {
			first = msg.Text()
			if !msg.At.IsZero() { // the date stays pinned for the session
				date = msg.At
			}
			break
		}
	}
	for i, msg := range msgs {
		if msg.get("role") == "user" {
			firstIdx = i
			break
		}
	}

	system := []jobj{
		textBlock(claudeBillingHeader(first, prevReq, promptID, prompt, turn)),
		append(textBlock(OAuthIdentity), jkv{"cache_control", cacheCtl1h}),
	}
	if claudeIsFable51(m.ID) {
		system = append(system, textBlock(claudeFableReporting))
	}

	if firstIdx >= 0 {
		blocks := blocksOf(msgs[firstIdx])
		var out []jobj
		out = append(out, textBlock(claudeDateReminder(date.Format("2006-01-02"))))
		if r.System != "" && claudeLegacy(m.ID) {
			out = append(out, textBlock(claudeSystemReminder(r.System)))
		}
		cached := false
		for _, b := range blocks {
			if !cached && b.get("type") == "text" && strings.TrimSpace(b.get("text").(string)) != "" {
				b, cached = append(b, jkv{"cache_control", cacheCtl1h}), true
			}
			out = append(out, b)
		}
		msgs[firstIdx] = jobj{{"role", "user"}, {"content", out}}
		if r.System != "" && !claudeLegacy(m.ID) {
			at := firstIdx + 1
			for at < len(msgs) && msgs[at].get("role") == "user" {
				at++
			}
			sys := jobj{{"role", "system"}, {"content", []jobj{append(textBlock(r.System), jkv{"cache_control", cacheCtl1h})}}}
			msgs = append(msgs[:at], append([]jobj{sys}, msgs[at:]...)...)
		}
	}
	cacheLast(msgs, cacheCtl1h)

	maxTokens := firstPositive(r.MaxTokens, m.MaxOutput, 8192)
	body := map[string]any{"model": m.ID, "messages": msgs, "system": system, "max_tokens": maxTokens, "stream": true}
	var tools []jobj
	for _, t := range r.Tools {
		tools = append(tools, jobj{{"name", al.upstream(t.Name)}, {"description", t.Description}, {"input_schema", schemaOrEmpty(t.Schema)}})
	}
	if len(tools) > 0 {
		body["tools"] = tools
	}
	body["metadata"] = jobj{{"user_id", claudeUserID(sid, auth.Extra["account_uuid"])}}

	if th := claudeThinking(m, r.Thinking, maxTokens); th != nil {
		body["thinking"] = th.thinking
		if th.effort != "" {
			body["output_config"] = jobj{{"effort", th.effort}}
		}
		if t := th.thinking.get("type"); t == "enabled" || t == "adaptive" {
			body["context_management"] = jobj{{"edits", []jobj{{{"type", "clear_thinking_20251015"}, {"keep", "all"}}}}}
		}
	}
	var prev any
	if prevMsg != "" {
		prev = prevMsg
	}
	body["diagnostics"] = jobj{{"previous_message_id", prev}}
	return body, al, st, promptID
}

type claudeThinkingCfg struct {
	thinking jobj
	effort   string
}

// claudeThinking follows thinking/provider/claude and validate.go: level
// models think adaptively at an effort, the rest get a token budget; models
// that cannot turn thinking off use their lowest level. Thinking text is
// requested as progress updates or summaries, which keeps redact-thinking off.
func claudeThinking(m Model, l Level, maxTokens int) *claudeThinkingCfg {
	if !m.Reasoning {
		return nil
	}
	on := l != "" && l != LevelOff
	if len(m.Efforts) > 0 {
		if !on && !claudeNoDisable(m.ID) {
			if claudeIs(m.ID, "claude-sonnet-5-5") {
				return &claudeThinkingCfg{thinking: jobj{{"type", "between_tools"}}}
			}
			return &claudeThinkingCfg{thinking: jobj{{"type", "disabled"}}}
		}
		effort := m.Efforts[0]
		if on {
			effort = anEffort(m, l)
		}
		display := "summarized"
		if claudeProgressDisplay(m.ID) {
			display = "updates"
		}
		return &claudeThinkingCfg{thinking: jobj{{"type", "adaptive"}, {"display", display}}, effort: effort}
	}
	if !on {
		return nil
	}
	if budget := min(levelBudget(l), maxTokens-1); budget >= 1024 {
		return &claudeThinkingCfg{thinking: jobj{{"type", "enabled"}, {"budget_tokens", budget}}}
	}
	return nil
}
