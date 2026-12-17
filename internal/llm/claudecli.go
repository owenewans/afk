package llm

import (
	"crypto/hmac"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"
)

// Claude subscription (OAuth) requests present themselves as the Claude Code
// CLI. Everything that has to be bumped when that client changes lives here.
// Values come from CLIProxyAPI (router-for-me/CLIProxyAPI, MIT, see
// asset/cliproxyapi-license):
//   - ClaudeCLIVersion, UA, stainless package/runtime versions:
//     internal/runtime/executor/helps/claude_device_profile.go
//     (defaultClaudeFingerprintUserAgent / PackageVersion / RuntimeVersion)
//   - ClaudeOAuthTokenUA: internal/auth/claude/anthropic_auth.go
//     (applyClaudeOAuthAxiosHeaders)
//   - betas: internal/runtime/executor/claude_executor_request.go
//     (claudeCodeCLIBetasForEntrypoint)
//   - request-class headers: claude_executor_request.go
//     (applyClaudeHeadersWithDeviceProfile)
const (
	ClaudeCLIVersion   = "2.1.351"
	ClaudeCLIUserAgent = "claude-cli/" + ClaudeCLIVersion + " (external, cli)"
	ClaudeOAuthTokenUA = "axios/1.15.2" // token exchange / refresh calls
	ClaudeEntrypoint   = "cli"

	claudeStainlessPackage = "0.128.0"
	claudeStainlessRuntime = "v26.12.1"
)

// claudeModel is a model id without a provider prefix, lower case.
func claudeModel(model string) string {
	model = strings.ToLower(strings.TrimSpace(model))
	if i := strings.LastIndexByte(model, '/'); i >= 0 {
		model = model[i+1:]
	}
	return model
}

// claudeIs reports whether model is family (e.g. "claude-opus-5-5") or one of
// its dated or [1m] variants.
func claudeIs(model, family string) bool {
	m := claudeModel(model)
	return m == family || strings.HasPrefix(m, family+"-") || strings.HasPrefix(m, family+"[")
}

func claudeIsSonnet5(model string) bool {
	return claudeIs(model, "claude-sonnet-5") && !claudeIs(model, "claude-sonnet-5-5")
}

func claudeIsHaiku55(model string) bool {
	return claudeIs(model, "claude-haiku-5-5") || claudeIs(model, "claude-haiku-5.5")
}

func claudeIsFable51(model string) bool {
	m := claudeModel(model)
	for _, t := range []string{"fable-5-1", "fable-5.1", "mythos-5-1", "mythos-5.1"} {
		if i := strings.Index(m, t); i >= 0 {
			if n := i + len(t); n >= len(m) || m[n] < '0' || m[n] > '9' {
				return true
			}
		}
	}
	return false
}

func claudeIsFable52(model string) bool {
	return claudeIs(model, "claude-fable-5-2") || claudeIs(model, "claude-fable-5.2")
}

// claudeProgressDisplay: models Claude Code sends thinking.display=updates for
// (claudeModelUsesProgressDisplay).
func claudeProgressDisplay(model string) bool {
	return claudeIs(model, "claude-opus-5-5") || claudeIsFable51(model) || claudeIsFable52(model) ||
		claudeIsSonnet5(model) || claudeIs(model, "claude-sonnet-5-5") || claudeIsHaiku55(model)
}

// claudePerTurnEffort: models that get per-turn-control on every request
// (claudeModelHasPerTurnEffort).
func claudePerTurnEffort(model string) bool {
	return claudeIs(model, "claude-opus-5-5") || strings.HasPrefix(claudeModel(model), "claude-fable-5-1") ||
		claudeIsFable52(model) || claudeIs(model, "claude-sonnet-5-5") || claudeIsHaiku55(model)
}

// claudeLegacyModels reject a role=system message mid-conversation; caller
// system text goes into the first user message as a <system-reminder> instead
// (util.IsClaudeLegacySystemReminderModel).
var claudeLegacyModels = map[string]bool{
	"claude-3-5-haiku-20241022": true, "claude-3-5-haiku-latest": true,
	"claude-3-7-sonnet-20250219": true, "claude-3-7-sonnet-latest": true,
	"claude-haiku-4-5": true, "claude-haiku-4-5-20251001": true,
	"claude-opus-4": true, "claude-opus-4-20250514": true,
	"claude-opus-4-1": true, "claude-opus-4-1-20250805": true,
	"claude-opus-4-5": true, "claude-opus-4-5-20251101": true,
	"claude-opus-4-6": true, "claude-opus-4-7": true,
	"claude-sonnet-4": true, "claude-sonnet-4-20250514": true,
	"claude-sonnet-4-5": true, "claude-sonnet-4-5-20250929": true,
	"claude-sonnet-4-6": true,
}

func claudeLegacy(model string) bool { return claudeLegacyModels[claudeModel(model)] }

// claudeNoDisable: adaptive-only models reject thinking.type=disabled; off
// becomes their lowest level (thinking/validate.go, ZeroAllowed=false).
func claudeNoDisable(model string) bool {
	return claudeIs(model, "claude-opus-5-5") || claudeIs(model, "claude-fable-5") ||
		claudeIs(model, "claude-fable-5-1") || claudeIsFable52(model)
}

// claudeBetas is the Anthropic-Beta header Claude Code sends from the cli
// entrypoint for an OAuth main-thread request, in wire order, reduced to the
// body shapes afk produces. b is the final request body.
func claudeBetas(model string, b map[string]any) string {
	th, _ := b["thinking"].(jobj)
	thinkingType, _ := th.get("type").(string)
	displayValue, _ := th.get("display").(string)
	display := displayValue != ""
	var out []string
	add := func(s ...string) { out = append(out, s...) }
	haiku55 := claudeIsHaiku55(model)
	if !haiku55 {
		add("claude-code-20250219")
	}
	add("oauth-2025-04-20", "interleaved-thinking-2025-05-14")
	// redact-thinking blanks the thinking text: Claude Code drops it when a
	// display is set; budget thinking has no display, so it goes there too.
	if !display && thinkingType != "enabled" {
		add("redact-thinking-2026-02-12")
	}
	add("context-management-2025-06-27", "prompt-caching-scope-2026-01-05")
	if haiku55 {
		add("claude-code-20250219")
	}
	if claudePerTurnEffort(model) {
		add("per-turn-control-2026-07-01")
	}
	if !claudeLegacy(model) && !claudeIsSonnet5(model) {
		add("mid-conversation-tool-changes-2026-07-01")
	}
	add("tool-provenance-2026-10-26", "thinking-token-count-2026-05-13")
	if !claudeLegacy(model) && claudeProgressDisplay(model) {
		add("mid-conversation-system-clear-at-2026-08-21")
	}
	m := claudeModel(model)
	if thinkingType != "disabled" && !(strings.Contains(m, "haiku") && !haiku55) {
		add("effort-2025-11-24")
	}
	if claudeProgressDisplay(model) && thinkingType != "disabled" {
		add("thinking-binding-controls-2026-08-01")
	}
	if displayValue == "updates" && thinkingType != "disabled" {
		add("thinking-display-updates-2026-08-18")
	}
	add("extended-cache-ttl-2025-04-11")
	if _, ok := b["diagnostics"]; ok {
		add("cache-diagnosis-2026-04-07")
	}
	return strings.Join(out, ",")
}

// claudeHeaders are the identity headers of the Claude Code CLI
// (claude_executor_request.go, identityHeader(...) block and the first-party
// request-class headers sent to api.anthropic.com).
func claudeHeaders(auth Auth, sessionID, promptID string) map[string]string {
	h := map[string]string{
		"Authorization": "Bearer " + auth.Bearer,
		"User-Agent":    ClaudeCLIUserAgent,
		"Anthropic-Dangerous-Direct-Browser-Access": "true",
		"X-App":                       "cli",
		"X-Stainless-Retry-Count":     "0",
		"X-Stainless-Runtime":         "node",
		"X-Stainless-Lang":            "js",
		"X-Stainless-Runtime-Version": claudeStainlessRuntime,
		"X-Stainless-Package-Version": claudeStainlessPackage,
		"X-Stainless-Os":              stainlessOS(),
		"X-Stainless-Arch":            stainlessArch(),
		"X-Stainless-Timeout":         "600",
		"X-Claude-Code-Session-Id":    uuidFrom(sessionID),
		"X-Claude-1P-Request-Class":   "main",
		"X-Claude-Code-Request-Class": "main",
		"X-Claude-Code-Prompt-Id":     promptID,
		"X-Claude-Code-Sandy-Plover":  "[]",
		"X-Client-Request-Id":         newUUID(),
		"Connection":                  "keep-alive",
		"Accept":                      "application/json",
	}
	return h
}

// Same mapping as helps.mapStainlessOS / mapStainlessArch.
func stainlessOS() string {
	switch runtime.GOOS {
	case "darwin":
		return "MacOS"
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	case "freebsd":
		return "FreeBSD"
	}
	return "Other::" + runtime.GOOS
}

func stainlessArch() string {
	switch runtime.GOARCH {
	case "amd64":
		return "x64"
	case "arm64":
		return "arm64"
	case "386":
		return "x86"
	}
	return "other::" + runtime.GOARCH
}

// claudeUserID is metadata.user_id in the format of Claude Code >= 2.1.78
// (rebuildClaudeMetadataUserID): a JSON string with a 64-hex device id, the
// account uuid from the login and the session uuid. The device id is stable
// per machine; without a known account a stable one is derived from it
// (stableClaudeCLIAccountUUID does the same for logins that lack it).
func claudeUserID(sessionID, account string) string {
	host, _ := os.Hostname()
	sum := sha256.Sum256([]byte("afk-device:" + host))
	device := hex.EncodeToString(sum[:])
	if account == "" {
		account = uuidFrom("afk-account:" + device)
	}
	v, _ := json.Marshal(struct {
		DeviceID    string `json:"device_id"`
		AccountUUID string `json:"account_uuid"`
		SessionID   string `json:"session_id"`
	}{device, account, uuidFrom(sessionID)})
	return string(v)
}

// uuidFrom turns any stable id into a UUID-shaped string (Claude Code's
// session id is a UUID); a UUID passes through unchanged.
func uuidFrom(id string) string {
	if len(id) == 36 && strings.Count(id, "-") == 4 {
		return id
	}
	if id == "" {
		return newUUID()
	}
	s := sha256.Sum256([]byte(id))
	s[6] = s[6]&0x0f | 0x40
	s[8] = s[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", s[0:4], s[4:6], s[6:8], s[8:10], s[10:16])
}

// --- tool names ---

// Subscription requests carry client tools under Claude Code MCP-style
// aliases, mcp__<word>_<word>__<word>_<name>, so a third-party tool list never
// reaches Anthropic verbatim (helps/claude_mcp_alias.go, BIP-39 word list).
// The server pair is per machine, the tool word per tool name; collisions are
// impossible for afk's handful of tools but are probed like upstream does.

//go:embed claude_words.txt
var claudeWordsRaw string

var claudeWords = strings.Fields(claudeWordsRaw)

func claudeAliasSecret() string {
	host, _ := os.Hostname()
	return "afk-claude-mcp:" + host
}

func claudeAliasDigest(secret, purpose, original string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("cpa-claude-mcp-alias-v2\x00"))
	mac.Write([]byte(purpose))
	mac.Write([]byte{0})
	mac.Write([]byte(original))
	return mac.Sum(nil)
}

func claudeAliasWord(d []byte, off, attempt int) string {
	return claudeWords[(int(binary.BigEndian.Uint16(d[off:off+2]))+attempt)%len(claudeWords)]
}

func claudeAliasSuffix(original string, max int) string {
	var b strings.Builder
	sep := false
	for _, c := range original {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			sep = b.Len() > 0
			continue
		}
		if sep && b.Len()+1 < max {
			b.WriteByte('_')
		}
		sep = false
		if b.Len() >= max {
			break
		}
		b.WriteRune(c)
	}
	if s := strings.Trim(b.String(), "_-"); s != "" {
		return s
	}
	return "tool"
}

// claudeAliases maps afk tool names to their aliases and back.
type claudeAliases struct{ to, from map[string]string }

func newClaudeAliases(names []string) claudeAliases {
	a := claudeAliases{to: map[string]string{}, from: map[string]string{}}
	secret := claudeAliasSecret()
	sd := claudeAliasDigest(secret, "server", "")
	server := claudeAliasWord(sd, 0, 0) + "_" + claudeAliasWord(sd, 2, 0)
	for _, n := range names {
		if _, ok := a.to[n]; ok || n == "" {
			continue
		}
		td := claudeAliasDigest(secret, "tool", n)
		for attempt := 0; attempt < len(claudeWords); attempt++ {
			prefix := "mcp__" + server + "__" + claudeAliasWord(td, 0, attempt) + "_"
			alias := prefix + claudeAliasSuffix(n, max(1, 64-len(prefix)))
			if _, taken := a.from[alias]; !taken {
				a.to[n], a.from[alias] = alias, n
				break
			}
		}
	}
	return a
}

func (a claudeAliases) upstream(name string) string {
	if v, ok := a.to[name]; ok {
		return v
	}
	return name
}

func (a claudeAliases) local(name string) string {
	if v, ok := a.from[name]; ok {
		return v
	}
	return name
}
