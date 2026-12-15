package llm

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"
)

// Claude subscription (OAuth) requests present themselves as the Claude Code
// CLI. Everything that has to be bumped when that client changes lives here.
// Values come from CLIProxyAPI (router-for-me/CLIProxyAPI):
//   - ClaudeCLIVersion, UA, stainless package/runtime versions:
//     internal/runtime/executor/helps/claude_device_profile.go
//     (defaultClaudeFingerprintUserAgent / PackageVersion / RuntimeVersion)
//   - ClaudeOAuthTokenUA: internal/auth/claude/anthropic_auth.go
//     (applyClaudeOAuthAxiosHeaders)
//   - beta list order: internal/runtime/executor/claude_executor_request.go
//     (claudeCodeCLIBetas, claudeCodeCLIConstantBetas)
const (
	ClaudeCLIVersion   = "2.1.321"
	ClaudeCLIUserAgent = "claude-cli/" + ClaudeCLIVersion + " (external, cli)"
	ClaudeOAuthTokenUA = "axios/1.15.2" // token exchange / refresh calls
	ClaudeEntrypoint   = "cli"

	claudeStainlessPackage = "0.128.0"
	claudeStainlessRuntime = "v26.12.1"
)

// claudeBetas is the Anthropic-Beta header Claude Code sends from the cli
// entrypoint, in wire order, for the features afk uses. redact-thinking is
// left out while thinking is on, because it would blank the thinking text.
func claudeBetas(thinking bool) string {
	b := []string{"claude-code-20250219", "oauth-2025-04-20", "interleaved-thinking-2025-05-14"}
	if !thinking {
		b = append(b, "redact-thinking-2026-02-12")
	}
	b = append(b, "context-management-2025-06-27", "prompt-caching-scope-2026-01-05",
		"tool-provenance-2026-10-26", "thinking-token-count-2026-05-13", "extended-cache-ttl-2025-04-11")
	return strings.Join(b, ",")
}

// claudeHeaders are the identity headers of the Claude Code CLI
// (claude_executor_request.go, identityHeader(...) block).
func claudeHeaders(auth Auth, sessionID string, thinking bool) map[string]string {
	h := map[string]string{
		"Authorization":  "Bearer " + auth.Bearer,
		"User-Agent":     ClaudeCLIUserAgent,
		"Anthropic-Beta": claudeBetas(thinking),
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
		"X-Client-Request-Id":         newUUID(),
		"Accept":                      "application/json",
	}
	if sessionID != "" {
		h["X-Claude-Code-Session-Id"] = uuidFrom(sessionID)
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
// (helps/cloak_utils.go generateFakeUserIDWithSessionID): a JSON string with a
// 64-hex device id, an empty account uuid and the session uuid. The device id
// is stable per machine.
func claudeUserID(sessionID string) string {
	host, _ := os.Hostname()
	sum := sha256.Sum256([]byte("afk-device:" + host))
	v, _ := json.Marshal(struct {
		DeviceID    string `json:"device_id"`
		AccountUUID string `json:"account_uuid"`
		SessionID   string `json:"session_id"`
	}{hex.EncodeToString(sum[:]), "", uuidFrom(sessionID)})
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

// claudeToolName maps afk's lowercase tool names to the ones the Claude Code
// client uses; subscription requests with unknown tool names are refused.
func claudeToolName(oauth bool, name string) string {
	if oauth && name == "bash" {
		return "Bash"
	}
	return name
}

func afkToolName(oauth bool, name string) string {
	if oauth && name == "Bash" {
		return "bash"
	}
	return name
}
