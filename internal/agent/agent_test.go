package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/owenewans/afk/internal/llm"
)

// scripted is a fake model: each call pops the next reply.
type scripted struct {
	mu    sync.Mutex
	steps []func(llm.Request) llm.Message
	reqs  []llm.Request
}

func (s *scripted) Stream(ctx context.Context, m llm.Model, a llm.Auth, r llm.Request) iter.Seq[llm.Event] {
	return func(yield func(llm.Event) bool) {
		s.mu.Lock()
		s.reqs = append(s.reqs, r)
		var f func(llm.Request) llm.Message
		if len(s.steps) > 0 {
			f, s.steps = s.steps[0], s.steps[1:]
		}
		s.mu.Unlock()
		if f == nil {
			msg := llm.Message{Role: llm.Assistant, Stop: llm.StopError, Err: "script exhausted"}
			yield(llm.Event{Type: llm.EvError, Message: &msg})
			return
		}
		msg := f(r)
		msg.Role = llm.Assistant
		msg.Origin = m.Origin()
		yield(llm.Event{Type: llm.EvDone, Message: &msg})
	}
}

func say(text string) func(llm.Request) llm.Message {
	return func(llm.Request) llm.Message {
		return llm.Message{Stop: llm.StopEnd, Parts: []llm.Part{{Kind: llm.Text, Text: text}},
			Usage: llm.Usage{Input: 100, CacheRead: 900, Output: 10}}
	}
}

func bash(id, cmd string) func(llm.Request) llm.Message {
	return func(llm.Request) llm.Message {
		args, _ := json.Marshal(map[string]any{"command": cmd})
		return llm.Message{Stop: llm.StopTool, Parts: []llm.Part{{Kind: llm.ToolCall, ID: id, Name: "bash", Args: args}},
			Usage: llm.Usage{Input: 100, CacheRead: 900, Output: 10}}
	}
}

func newSession(t *testing.T, steps ...func(llm.Request) llm.Message) (*Session, *scripted) {
	t.Helper()
	fake := &scripted{steps: steps}
	cfg := Config{
		Dir: t.TempDir(), Workdir: t.TempDir(),
		Model:    llm.Model{ID: "fake", Provider: "t", API: "fake", Window: 10_000, Price: llm.Price{Input: 1, Output: 2}},
		Drivers:  map[string]llm.Driver{"fake": fake},
		Auth:     func(context.Context, string) (llm.Auth, error) { return llm.Auth{}, nil },
		NudgePct: 80, StopPct: 95,
	}
	s, err := Open(cfg, "t1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, fake
}

func runTurn(t *testing.T, s *Session, text string) []Event {
	t.Helper()
	ch, unsub := s.Subscribe()
	defer unsub()
	if err := s.Send(text); err != nil {
		t.Fatal(err)
	}
	var evs []Event
	timeout := time.After(20 * time.Second)
	for {
		select {
		case e := <-ch:
			evs = append(evs, e)
			if e.Type == "idle" {
				return evs
			}
		case <-timeout:
			t.Fatalf("turn did not finish; events: %+v", evs)
		}
	}
}

func lastToolResult(s *Session) llm.Message {
	msgs := s.Messages()
	for i := len(msgs) - 1; i >= 0; i-- {
		if msgs[i].Role == llm.Tool {
			return msgs[i]
		}
	}
	return llm.Message{}
}

func TestLoopRunsBashAndAppendsMeter(t *testing.T) {
	s, fake := newSession(t, bash("c1", "echo hello; echo oops >&2; exit 3"), say("done"))
	evs := runTurn(t, s, "go")

	res := lastToolResult(s).Text()
	for _, want := range []string{"hello", "oops", "[exit 3]", "[afk] turn 1", "cache 90%"} {
		if !strings.Contains(res, want) {
			t.Errorf("tool result missing %q:\n%s", want, res)
		}
	}
	if len(fake.reqs) != 2 || len(fake.reqs[1].Messages) != 3 {
		t.Fatalf("second request should carry user, assistant, tool result; got %d messages", len(fake.reqs[1].Messages))
	}
	if !strings.Contains(fake.reqs[0].System, s.JournalPath()) {
		t.Error("system prompt must name the journal path")
	}
	var types []string
	for _, e := range evs {
		types = append(types, e.Type)
	}
	t.Log(strings.Join(types, " "))
	m := s.Meter()
	if m.Turn != 2 || m.Cost <= 0 {
		t.Fatalf("meter = %+v", m)
	}
}

func TestBashArgumentErrorsAreReturnedToTheModel(t *testing.T) {
	s, _ := newSession(t, func(llm.Request) llm.Message {
		return llm.Message{Stop: llm.StopTool, Parts: []llm.Part{{Kind: llm.ToolCall, ID: "c1", Name: "bash", Args: json.RawMessage(`{"cmd":"ls"}`)}}}
	}, say("ok"))
	runTurn(t, s, "go")
	r := lastToolResult(s)
	if !r.IsError || !strings.Contains(r.Text(), "was not run") {
		t.Fatalf("result = %+v", r)
	}
}

func TestTimeoutKillsTheProcessGroup(t *testing.T) {
	s, _ := newSession(t, bash("c1", "sleep 30 & sleep 30"), say("ok"))
	// the schema allows timeout_s; patch the first call to use it
	steps := s.cfg.Drivers["fake"].(*scripted)
	steps.steps[0] = func(llm.Request) llm.Message {
		return llm.Message{Stop: llm.StopTool, Parts: []llm.Part{{Kind: llm.ToolCall, ID: "c1", Name: "bash",
			Args: json.RawMessage(`{"command":"sleep 30 & sleep 30","timeout_s":1}`)}}}
	}
	start := time.Now()
	runTurn(t, s, "go")
	if time.Since(start) > 10*time.Second || !strings.Contains(lastToolResult(s).Text(), "killed after 1s") {
		t.Fatalf("took %v: %s", time.Since(start), lastToolResult(s).Text())
	}
}

func TestInterruptStopsARunningCommand(t *testing.T) {
	s, _ := newSession(t, bash("c1", "sleep 30"))
	ch, unsub := s.Subscribe()
	defer unsub()
	s.Send("go")
	for e := range ch {
		if e.Type == "tool" {
			break
		}
	}
	time.Sleep(200 * time.Millisecond)
	s.Interrupt()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case e := <-ch:
			if e.Type == "idle" {
				if !strings.Contains(lastToolResult(s).Text(), "[interrupted]") {
					t.Fatalf("result = %q", lastToolResult(s).Text())
				}
				return
			}
		case <-deadline:
			t.Fatal("interrupt did not stop the turn")
		}
	}
}

func TestLongOutputIsCutInTheMiddle(t *testing.T) {
	s, _ := newSession(t, bash("c1", "seq 1 20000"), say("ok"))
	runTurn(t, s, "go")
	r := lastToolResult(s).Text()
	if !strings.Contains(r, "bytes cut; full output in") || !strings.HasPrefix(r, "1\n2\n") || !strings.Contains(r, "20000\n") {
		t.Fatalf("unexpected result: %.200s", r)
	}
}

func TestCompactionKeepsToolPairsAndSurvivesReload(t *testing.T) {
	compactCall := func(llm.Request) llm.Message { return llm.Message{} }
	_ = compactCall
	s, _ := newSession(t,
		bash("a", "echo 1"), bash("b", "echo 2"), bash("c", "echo 3"), say("end of first task"))
	runTurn(t, s, "task one")

	if err := s.RequestCompact("worked on task one: echoed 1,2,3", 1); err != nil {
		t.Fatal(err)
	}
	msgs := s.Messages()
	if msgs[0].Role != llm.User || !strings.Contains(msgs[0].Text(), "worked on task one") {
		t.Fatalf("first message should be the summary: %+v", msgs[0])
	}
	if len(msgs) != 2 || msgs[1].Role != llm.Assistant {
		t.Fatalf("keep=1 leaves summary + the last assistant turn, got %d messages", len(msgs))
	}

	// reload from the journal: same context, full history still on disk
	path := s.JournalPath()
	s.Close()
	s2, err := Open(s.cfg, "t1")
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if got := s2.Messages(); len(got) != len(msgs) || got[0].Text() != msgs[0].Text() {
		t.Fatalf("replay differs: %d vs %d messages", len(got), len(msgs))
	}
	raw := fmt.Sprint(readFile(t, path))
	if !strings.Contains(raw, `"echo 1"`) && !strings.Contains(raw, "echo 1") {
		t.Fatal("journal must still contain the compacted history")
	}
}

func TestCompactionRequestedMidTurnAppliesAfterResults(t *testing.T) {
	var s *Session
	s, _ = newSession(t,
		bash("a", "echo 1"), bash("b", "echo 2"),
		func(llm.Request) llm.Message { // asks for compaction while its own tool call is pending
			s.RequestCompact("summary", 1)
			args, _ := json.Marshal(map[string]any{"command": "echo compacting"})
			return llm.Message{Stop: llm.StopTool, Parts: []llm.Part{{Kind: llm.ToolCall, ID: "c", Name: "bash", Args: args}}}
		},
		say("done"))
	runTurn(t, s, "go")
	// after compaction: summary, [assistant c, result c], assistant "done"
	msgs := s.Messages()
	var roles []string
	for _, m := range msgs {
		roles = append(roles, string(m.Role))
	}
	if strings.Join(roles, ",") != "user,assistant,tool,assistant" {
		t.Fatalf("roles = %v", roles)
	}
	if msgs[1].ToolCalls()[0].ID != "c" || msgs[2].ToolCallID != "c" {
		t.Fatal("the tool call that requested compaction must stay paired with its result")
	}
}

func TestCompactionRules(t *testing.T) {
	s, _ := newSession(t, say("hi"))
	runTurn(t, s, "go")
	if err := s.RequestCompact("", 1); err == nil {
		t.Error("empty summary must be refused")
	}
	if err := s.RequestCompact(strings.Repeat("x", maxSummaryChars+1), 1); err == nil {
		t.Error("oversized summary must be refused")
	}
	if err := s.RequestCompact("s", 5); err == nil {
		t.Error("compacting more turns than exist must be refused")
	}
}

func TestStopsWhenContextIsFull(t *testing.T) {
	full := func(llm.Request) llm.Message {
		args, _ := json.Marshal(map[string]any{"command": "true"})
		return llm.Message{Stop: llm.StopTool, Parts: []llm.Part{{Kind: llm.ToolCall, ID: "x", Name: "bash", Args: args}},
			Usage: llm.Usage{Input: 9_700, Output: 10}}
	}
	s, fake := newSession(t, full, say("never reached"))
	evs := runTurn(t, s, "go")
	var errText string
	for _, e := range evs {
		if e.Type == "error" {
			errText = e.Text
		}
	}
	if !strings.Contains(errText, "context is 97% full") || len(fake.reqs) != 1 {
		t.Fatalf("error=%q requests=%d", errText, len(fake.reqs))
	}
	if !strings.Contains(lastToolResult(s).Text(), "compact it") {
		t.Fatal("above the nudge threshold the meter line must tell the model to compact")
	}
}

func TestBusySessionRefusesSecondTurn(t *testing.T) {
	s, _ := newSession(t, bash("c1", "sleep 2"), say("ok"))
	s.Send("one")
	if err := s.Send("two"); err != ErrBusy {
		t.Fatalf("err = %v", err)
	}
	s.Interrupt()
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestNotesIndexIsInSystemPromptAndStable(t *testing.T) {
	s, fake := newSession(t, say("a"), say("b"))
	s.cfg.Notes = "Notes:\n/n/x.md - use for x"
	runTurn(t, s, "1")
	runTurn(t, s, "2")
	for i, r := range fake.reqs {
		if !strings.Contains(r.System, "/n/x.md - use for x") || r.System != fake.reqs[0].System {
			t.Fatalf("request %d: system prompt must carry the same notes index", i)
		}
	}
}
