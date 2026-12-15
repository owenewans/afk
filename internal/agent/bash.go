package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/owenewans/afk/internal/llm"
)

const (
	defaultTimeout = 120
	maxOutputChars = 30_000
)

var bashSpec = llm.ToolSpec{
	Name: "bash",
	Description: "Run a bash command (bash -lc) in the working directory. Returns combined stdout and stderr and the exit code. " +
		"The process group is killed after timeout_s seconds (default 120). For a job that should keep running, start it detached " +
		"and log to a file: nohup CMD > LOG 2>&1 &  then read LOG later.",
	Schema: json.RawMessage(`{"type":"object","properties":{"command":{"type":"string"},"timeout_s":{"type":"integer","description":"seconds before the command is killed"}},"required":["command"],"additionalProperties":false}`),
}

type bashArgs struct {
	Command  string          `json:"command"`
	TimeoutS json.RawMessage `json:"timeout_s"`
}

// runBash executes one bash tool call. The returned string is what the model
// reads; isErr marks failures of the call itself (bad arguments), not
// commands that exit non-zero.
func (s *Session) runBash(ctx context.Context, id string, raw json.RawMessage) (out string, isErr bool) {
	var a bashArgs
	if err := json.Unmarshal(raw, &a); err != nil || strings.TrimSpace(a.Command) == "" {
		return "bash: arguments must be {\"command\": string, \"timeout_s\"?: integer}; the command was not run", true
	}
	timeout := defaultTimeout
	if len(a.TimeoutS) > 0 && string(a.TimeoutS) != "null" {
		var f float64
		if err := json.Unmarshal(a.TimeoutS, &f); err != nil {
			var str string
			if _, e := fmt.Sscan(str, &f); json.Unmarshal(a.TimeoutS, &str) != nil || e != nil {
				return "bash: timeout_s must be a number of seconds; the command was not run", true
			}
		}
		if f < 1 || f > 86400 {
			return fmt.Sprintf("bash: timeout_s must be between 1 and 86400, got %v; the command was not run", f), true
		}
		timeout = int(f)
	}

	outFile := filepath.Join(s.dir, "out", id+".txt")
	os.MkdirAll(filepath.Dir(outFile), 0o700)
	f, err := os.Create(outFile)
	if err != nil {
		return "bash: " + err.Error(), true
	}
	defer f.Close()

	cmd := exec.Command("bash", "-lc", a.Command)
	cmd.Dir = s.cfg.Workdir
	cmd.Stdout, cmd.Stderr = f, f
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Env = append(os.Environ(), "AFK_SESSION="+s.ID, "AFK_SOCK="+s.cfg.Socket)
	if err := cmd.Start(); err != nil {
		return "bash: " + err.Error(), true
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	kill := func() { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }

	var werr error
	note := ""
	select {
	case werr = <-done:
	case <-time.After(time.Duration(timeout) * time.Second):
		kill()
		werr = <-done
		note = fmt.Sprintf("[killed after %ds timeout]", timeout)
	case <-ctx.Done():
		kill()
		werr = <-done
		note = "[interrupted]"
	}

	b, _ := os.ReadFile(outFile)
	text := truncateMiddle(string(b), maxOutputChars, outFile)
	code := 0
	if werr != nil {
		if ee, ok := werr.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			code = -1
		}
	}
	if note != "" {
		text += "\n" + note
	}
	return strings.TrimRight(text, "\n") + fmt.Sprintf("\n[exit %d]", code), false
}

func truncateMiddle(s string, limit int, path string) string {
	if len(s) <= limit {
		return s
	}
	half := limit / 2
	return s[:half] + fmt.Sprintf("\n[... %d bytes cut; full output in %s ...]\n", len(s)-limit, path) + s[len(s)-half:]
}
