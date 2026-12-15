package llm

import "testing"

func TestClaudeToolNames(t *testing.T) {
	if claudeToolName(true, "bash") != "Bash" || afkToolName(true, "Bash") != "bash" {
		t.Fatal("subscription requests must use Bash")
	}
	if claudeToolName(false, "bash") != "bash" || afkToolName(false, "Bash") != "Bash" {
		t.Fatal("API-key requests keep names as they are")
	}
}
