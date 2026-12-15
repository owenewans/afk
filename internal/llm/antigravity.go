package llm

// Antigravity (Google Cloud Code, "v1internal") backend. Everything here is
// taken from router-for-me/CLIProxyAPI (the file is named next to each
// constant). Only the agent request path is ported: no credits, connection
// pools, word obfuscation or aicode v1alpha routing.

import (
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Hub version and changelist. internal/misc/antigravity_version.go:
// antigravityFallbackVersion = "2.40.0" and antigravityHubChangelists["2.40.0"].
// Cloud Code rejects newer models for clients below 2.23.0. Keep these two
// in one place; they change together when the Hub ships.
const (
	antigravityVersion    = "2.40.0"
	antigravityChangelist = "1042482837"
)

// AntigravityUserAgent is AntigravityUserAgentForPlatform("") from
// internal/misc/antigravity_version.go: the default platform label is
// "os_type=darwin; arch=arm64".
var AntigravityUserAgent = "antigravity/hub/" + antigravityVersion +
	" (aidev_client; os_type=darwin; arch=arm64; cl=" + antigravityChangelist + ")"

// AntigravityBaseURL is the default endpoint: antigravityBaseURLDaily =
// antigravity.DailyAPIEndpoint (internal/auth/antigravity/constants.go, used
// by resolveAntigravityCCPAFallbackBaseURL when nothing overrides it).
const AntigravityBaseURL = "https://daily-cloudcode-pa.googleapis.com"

// isClaudeID is util.IsClaudeModel (internal/util/claude_model.go).
func isClaudeID(model string) bool {
	base := strings.ToLower(strings.TrimSpace(model))
	if base == "" {
		return false
	}
	if strings.Contains(base, "claude") || strings.HasPrefix(base, "anthropic/") || strings.Contains(base, "/anthropic/") {
		return true
	}
	name := base
	if i := strings.LastIndexByte(base, '/'); i >= 0 {
		name = base[i+1:]
	}
	for _, p := range []string{"fable-", "opus-", "sonnet-", "haiku-"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// agSession is what CLIProxyAPI keeps per agent session
// (helps/antigravity_agent_envelope.go: antigravityAgentSession): the cascade
// and trajectory ids stay fixed, the flags latch once set.
type agSession struct {
	cascade, trajectory  string
	last                 int64
	claude, conservative bool
	nonGemini            bool
}

var (
	agMu       sync.Mutex
	agSessions = map[string]*agSession{}
)

// uuidV5 is uuid.NewSHA1(uuid.NameSpaceOID, name), which the strict path of
// applyAntigravityAgentEnvelope uses so ids survive a restart.
func uuidV5(name string) string {
	h := sha1.New()
	h.Write([]byte{0x6b, 0xa7, 0xb8, 0x12, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8})
	h.Write([]byte(name))
	s := h.Sum(nil)[:16]
	s[6] = s[6]&0x0f | 0x50
	s[8] = s[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", s[0:4], s[4:6], s[6:8], s[8:10], s[10:16])
}

// hashSessionID is helps.HashAntigravitySessionID (derived_session.go):
// FNV-1a 64 printed as a signed decimal.
func hashSessionID(in string) string {
	h := fnv.New64a()
	h.Write([]byte(in))
	return strconv.FormatInt(int64(h.Sum64()), 10)
}

// antigravityEnvelope is geminiToAntigravityDocForAuthWithFailover plus
// applyAntigravityAgentEnvelope: {model, userAgent, requestType:"agent",
// project, requestId, request:{..., sessionId, labels}}.
func antigravityEnvelope(m Model, auth Auth, r Request, req map[string]any) map[string]any {
	contents, _ := req["contents"].([]map[string]any)
	hasPrior, turns, results := false, 0, 0
	for _, c := range contents {
		role, _ := c["role"].(string)
		parts, _ := c["parts"].([]map[string]any)
		generated := false
		for _, p := range parts {
			if _, ok := p["functionResponse"]; ok {
				results++
			} else if role == "model" {
				generated = true
			}
		}
		if role == "model" {
			hasPrior = true
		}
		if generated {
			turns++
		}
	}
	lastStep := turns + results

	sid := r.SessionID
	if sid == "" { // generateStableSessionIDFromContents: first user text
		for _, c := range contents {
			if role, _ := c["role"].(string); role == "user" {
				parts, _ := c["parts"].([]map[string]any)
				for _, p := range parts {
					if t, _ := p["text"].(string); t != "" {
						sid = "text:" + t
						break
					}
				}
				if sid != "" {
					break
				}
			}
		}
	}
	key := m.Provider + "/" + auth.Extra["project"] + "/" + sid

	agMu.Lock()
	s := agSessions[key]
	fresh := s == nil
	if fresh {
		s = &agSession{cascade: uuidV5(key + "/cascade"), trajectory: uuidV5(key + "/trajectory")}
		agSessions[key] = s
	}
	stamp := time.Now().UnixMilli()
	if stamp <= s.last {
		stamp = s.last + 1
	}
	s.last = stamp
	if isClaudeID(m.ID) {
		s.claude = true
	}
	if s.claude {
		s.conservative = true
	} else if fresh && hasPrior { // legacy multi-turn history arriving cold
		s.conservative = true
	}
	if !strings.Contains(strings.ToLower(m.ID), "gemini") {
		s.nonGemini = true
	}
	cascade, traj := s.cascade, s.trajectory
	claude, conservative, nonGemini := s.claude, s.conservative, s.nonGemini
	agMu.Unlock()

	// labels as set at the end of applyAntigravityAgentEnvelope. model_enum is
	// omitted: it comes from the account's fetchAvailableModels catalog and is
	// deleted when unknown.
	req["sessionId"] = hashSessionID(cascade)
	req["labels"] = map[string]string{
		"cascade_id":               cascade,
		"root_cascade_id":          cascade,
		"trajectory_id":            traj,
		"request_id":               traj + "-" + strconv.Itoa(turns),
		"last_step_index":          strconv.Itoa(lastStep),
		"used_claude":              strconv.FormatBool(claude),
		"used_claude_conservative": strconv.FormatBool(conservative),
		"used_non_gemini_model":    strconv.FormatBool(nonGemini),
	}
	env := map[string]any{
		"model":       agModelID(m, r),
		"userAgent":   "antigravity",
		"requestType": "agent",
		"requestId":   fmt.Sprintf("agent/%s/%d/%s/%d", cascade, stamp, traj, lastStep+1),
		"request":     req,
	}
	if p := auth.Extra["project"]; p != "" {
		env["project"] = p
	}
	return env
}

// agLevel is the model's level closest to the requested one from below; off,
// unset or anything lower than the lowest level gives the lowest level.
func agLevel(m Model, r Request) string {
	order := []string{"minimal", "low", "medium", "high", "xhigh", "max"}
	want := -1
	for i, o := range order {
		if o == string(r.Thinking) {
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

// agModelID is the id sent upstream: a group model gets its variant suffix.
func agModelID(m Model, r Request) string {
	if m.Compat.LevelSuffix && len(m.Efforts) > 0 {
		return m.ID + "-" + agLevel(m, r)
	}
	return m.ID
}

// agNeedsPlaceholder is antigravitySchemaSanitizationFlags: Claude and the
// gemini-3(.1)-pro models use the "Antigravity schema" (placeholder on).
func agNeedsPlaceholder(model string) bool {
	l := strings.ToLower(model)
	return isClaudeID(model) || strings.Contains(l, "gemini-3-pro") || strings.Contains(l, "gemini-3.1-pro")
}

// agSchema is util.CleanJSONSchemaForAntigravityTool /
// CleanJSONSchemaForAntigravityClaudeTool (internal/util/gemini_schema.go),
// reduced to what the rewrites do to ordinary tool schemas: constraint
// keywords move into the description, enums/$schema/additionalProperties go,
// unions collapse to one branch, type arrays to one type, objects get a type,
// arrays get items, and an empty object gets the "reason" placeholder.
func agSchema(raw json.RawMessage, placeholder bool) any {
	var v any
	if len(raw) == 0 || json.Unmarshal(raw, &v) != nil {
		v = map[string]any{"type": "object", "properties": map[string]any{}}
	}
	m, ok := v.(map[string]any)
	if !ok {
		m = map[string]any{"type": "object", "properties": map[string]any{}}
	}
	cleanSchema(m, placeholder, true)
	if placeholder {
		addPlaceholder(m)
	}
	return m
}

// unsupportedConstraints + antigravitySemantics extras (gemini_schema.go).
var agDropKeys = []string{
	"minLength", "maxLength", "exclusiveMinimum", "exclusiveMaximum", "pattern", "minItems", "maxItems",
	"minProperties", "maxProperties", "uniqueItems", "contains", "format", "default", "examples",
	"minimum", "maximum", "multipleOf", "not",
}

func hint(m map[string]any, s string) {
	d, _ := m["description"].(string)
	if d != "" {
		d += " "
	}
	m["description"] = d + "(" + s + ")"
}

func cleanSchema(m map[string]any, keepTitle, root bool) {
	for _, k := range []string{"$schema", "$id", "$defs", "definitions", "prefixItems"} {
		delete(m, k)
	}
	if ap, ok := m["additionalProperties"]; ok {
		if b, isBool := ap.(bool); isBool && !b {
			hint(m, "additionalProperties: false")
		}
		delete(m, "additionalProperties")
	}
	keys := append([]string(nil), agDropKeys...)
	sort.Strings(keys)
	for _, k := range keys {
		if v, ok := m[k]; ok {
			b, _ := json.Marshal(v)
			hint(m, k+": "+strings.Trim(string(b), `"`))
			delete(m, k)
		}
	}
	if e, ok := m["enum"]; ok { // dropAllEnums
		b, _ := json.Marshal(e)
		hint(m, "enum: "+string(b))
		delete(m, "enum")
	}
	if c, ok := m["const"]; ok {
		b, _ := json.Marshal(c)
		hint(m, "const: "+string(b))
		delete(m, "const")
	}
	if !keepTitle {
		delete(m, "title")
	}
	delete(m, "nullable")
	for _, u := range []string{"anyOf", "oneOf"} { // flattenAnyOfOneOf: strongest branch
		if br, ok := m[u].([]any); ok {
			delete(m, u)
			var pick map[string]any
			for _, b := range br {
				if bm, ok := b.(map[string]any); ok {
					if t, _ := bm["type"].(string); t == "null" {
						continue
					}
					if pick == nil || bm["type"] == "object" || (bm["type"] == "array" && pick["type"] != "object") {
						pick = bm
					}
				}
			}
			for k, v := range pick {
				if _, exists := m[k]; !exists {
					m[k] = v
				}
			}
		}
	}
	if al, ok := m["allOf"].([]any); ok { // mergeAllOf
		delete(m, "allOf")
		for _, b := range al {
			if bm, ok := b.(map[string]any); ok {
				for k, v := range bm {
					if _, exists := m[k]; !exists {
						m[k] = v
					}
				}
			}
		}
	}
	if ta, ok := m["type"].([]any); ok { // flattenTypeArrays
		pick := "string"
		for _, t := range ta {
			if s, _ := t.(string); s != "" && s != "null" {
				pick = s
				break
			}
		}
		m["type"] = pick
	}
	if props, ok := m["properties"].(map[string]any); ok {
		if t, _ := m["type"].(string); !strings.EqualFold(t, "object") {
			m["type"] = "object"
		}
		for _, p := range props {
			if pm, ok := p.(map[string]any); ok {
				cleanSchema(pm, keepTitle, false)
			}
		}
		if req, ok := m["required"].([]any); ok { // cleanupRequiredFields
			var keep []any
			seen := map[string]bool{}
			for _, r := range req {
				s, _ := r.(string)
				if _, has := props[s]; has && !seen[s] {
					seen[s] = true
					keep = append(keep, s)
				}
			}
			if len(keep) == 0 {
				delete(m, "required")
			} else {
				m["required"] = keep
			}
		}
	}
	if t, _ := m["type"].(string); t == "array" { // sanitizeArrayItems
		if it, ok := m["items"].(map[string]any); ok {
			cleanSchema(it, keepTitle, false)
		} else {
			m["items"] = map[string]any{"type": "string"}
		}
	}
}

// addPlaceholder is addEmptySchemaPlaceholder (gemini_schema.go, Phase 4): an
// object without properties gets a required "reason"; one whose properties
// are all optional gets a "_" boolean.
func addPlaceholder(m map[string]any) {
	if t, _ := m["type"].(string); t != "object" {
		return
	}
	props, _ := m["properties"].(map[string]any)
	if len(props) == 0 {
		m["properties"] = map[string]any{"reason": map[string]any{
			"type": "string", "description": "Brief explanation of why you are calling this tool"}}
		m["required"] = []any{"reason"}
		return
	}
	if req, _ := m["required"].([]any); len(req) == 0 {
		props["_"] = map[string]any{"type": "boolean"}
		m["required"] = []any{"_"}
	}
}

// agThinking is internal/thinking/provider/antigravity/apply.go: models with
// levels get thinkingLevel (upper case), the rest thinkingBudget. includeThoughts
// is what a client asks for to see thoughts. Claude budgets stay below the
// output limit and under the model minimum thinking is dropped
// (normalizeClaudeBudgetDoc).
func agThinking(m Model, r Request, maxOut int) map[string]any {
	if m.Compat.LevelSuffix && len(m.Efforts) > 0 { // a group variant always thinks at its level
		return map[string]any{"includeThoughts": true, "thinkingLevel": strings.ToUpper(agLevel(m, r))}
	}
	if !m.Reasoning || r.Thinking == "" || r.Thinking == LevelOff {
		return nil
	}
	if len(m.Efforts) > 0 {
		return map[string]any{"includeThoughts": true, "thinkingLevel": strings.ToUpper(agLevel(m, r))}
	}
	budget := levelBudget(r.Thinking)
	if isClaudeID(m.ID) {
		if maxOut > 0 && budget >= maxOut {
			budget = maxOut - 1
		}
		if budget < 1024 {
			return nil
		}
	}
	return map[string]any{"includeThoughts": true, "thinkingBudget": budget}
}

// agSystem is normalizeAntigravitySystemInstructionDoc: role user and one
// text part.
func agSystem(s string) map[string]any {
	return map[string]any{"role": "user", "parts": []map[string]any{{"text": s}}}
}

// agMergeUsers is MergeAdjacentGeminiUserContents (translator/common): the
// Claude route cannot take two user turns in a row.
func agMergeUsers(in []map[string]any) []map[string]any {
	var out []map[string]any
	for _, c := range in {
		if n := len(out); n > 0 && c["role"] == "user" && out[n-1]["role"] == "user" &&
			agAllText(out[n-1]) && agAllText(c) {
			prev := out[n-1]["parts"].([]map[string]any)
			out[n-1]["parts"] = append(prev, c["parts"].([]map[string]any)...)
			continue
		}
		out = append(out, c)
	}
	return out
}

func agAllText(c map[string]any) bool {
	for _, p := range c["parts"].([]map[string]any) {
		if _, ok := p["text"]; !ok {
			return false
		}
	}
	return true
}
