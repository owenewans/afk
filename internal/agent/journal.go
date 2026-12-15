package agent

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/owenewans/afk/internal/llm"
)

// The journal is an append-only log of everything that happened. It is never
// rewritten: a compaction is one more line, and the live context is rebuilt
// by replaying the lines.
type entry struct {
	T       string       `json:"t"` // msg | compact
	M       *llm.Message `json:"m,omitempty"`
	Summary string       `json:"summary,omitempty"`
	Keep    int          `json:"keep,omitempty"`
	At      time.Time    `json:"at"`
}

type journal struct {
	mu sync.Mutex
	f  *os.File
}

func openJournal(path string) (*journal, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &journal{f: f}, nil
}

func (j *journal) write(e entry) error {
	e.At = time.Now()
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	_, err = j.f.Write(append(b, '\n'))
	return err
}

func (j *journal) close() error { return j.f.Close() }

// replay rebuilds the live context from a journal file.
func replay(path string) ([]llm.Message, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var msgs []llm.Message
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	for sc.Scan() {
		var e entry
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue // a torn last line after a crash
		}
		switch e.T {
		case "msg":
			if e.M != nil {
				msgs = append(msgs, *e.M)
			}
		case "compact":
			if n, err := compactMsgs(msgs, e.Summary, e.Keep); err == nil {
				msgs = n
			}
		}
	}
	return msgs, sc.Err()
}

const maxSummaryChars = 20_000

// compactMsgs replaces everything before the last `keep` assistant turns
// with a summary message. The cut is always at an assistant message, so a
// tool call is never separated from its results.
func compactMsgs(msgs []llm.Message, summary string, keep int) ([]llm.Message, error) {
	if len(summary) == 0 || len(summary) > maxSummaryChars {
		return nil, fmt.Errorf("summary must be 1..%d characters, got %d", maxSummaryChars, len(summary))
	}
	keep = max(keep, 1)
	var idx []int
	for i, m := range msgs {
		if m.Role == llm.Assistant {
			idx = append(idx, i)
		}
	}
	if len(idx) <= keep {
		return nil, fmt.Errorf("nothing to compact: only %d assistant turns, keeping %d", len(idx), keep)
	}
	cut := idx[len(idx)-keep]
	head := llm.UserText("[afk] The earlier conversation was compacted. Your summary of it:\n\n" + summary)
	return append([]llm.Message{head}, msgs[cut:]...), nil
}
