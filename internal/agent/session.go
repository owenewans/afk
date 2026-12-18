// Package agent runs the loop: send the conversation, execute the bash calls
// the model makes, append the results. Policy lives in the model, not here.
package agent

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/owenewans/afk/internal/llm"
)

//go:embed prompt.md
var promptTmpl string

type Config struct {
	Dir      string // sessions root; the session lives in Dir/<id>/
	Workdir  string
	Socket   string // exported to bash as AFK_SOCK
	Model    llm.Model
	Thinking llm.Level
	Drivers  map[string]llm.Driver
	Auth     func(ctx context.Context, provider string) (llm.Auth, error)
	Notes    string // index of notes, appended to the system prompt

	NudgePct  int  // tell the model to compact
	StopPct   int  // stop the loop
	MaxTokens int  // absolute context cap in tokens, 0 = window only
	NoTools   bool // answer in text only: the model gets no bash
}

// Event is what a client sees of a running session.
type Event struct {
	Type  string   `json:"type"` // user text thinking tool tool_result notice error meter idle
	Text  string   `json:"text,omitempty"`
	Files []string `json:"files,omitempty"` // user: attached paths
	Name  string   `json:"name,omitempty"`
	ID    string   `json:"id,omitempty"`
	Meter *Meter   `json:"meter,omitempty"`
	Secs  float64  `json:"secs,omitempty"`
}

var ErrBusy = errors.New("session is busy")

type Session struct {
	ID  string
	dir string
	cfg Config

	mu       sync.Mutex
	model    llm.Model
	thinking llm.Level
	msgs     []llm.Message
	jr       *journal
	usage    llm.Usage // totals over the whole session
	cost     float64
	lastCtx  int // context size seen by the model on its latest call
	turn     int
	started  time.Time
	running  bool
	cancel   context.CancelFunc
	pending  *compactReq
	subs     map[int]chan Event
	nextSub  int
}

type compactReq struct {
	summary string
	keep    int
}

// Open loads a session, or creates it if the journal is empty.
func Open(cfg Config, id string) (*Session, error) {
	dir := filepath.Join(cfg.Dir, id)
	msgs, err := replay(filepath.Join(dir, "journal.jsonl"))
	if err != nil {
		return nil, err
	}
	jr, err := openJournal(filepath.Join(dir, "journal.jsonl"))
	if err != nil {
		return nil, err
	}
	s := &Session{ID: id, dir: dir, cfg: cfg, model: cfg.Model, thinking: cfg.Thinking, msgs: msgs, jr: jr, started: time.Now(), subs: map[int]chan Event{}}
	for _, m := range msgs {
		if m.Role == llm.Assistant {
			s.turn++
			s.usage.Add(m.Usage)
			s.cost += m.Cost
			s.lastCtx = m.Usage.Context() + m.Usage.Output
		}
	}
	return s, nil
}

func NewID() string { return time.Now().Format("20060102-150405") }

func (s *Session) Close() error { return s.jr.close() }

// JournalPath is where the full history lives.
func (s *Session) JournalPath() string { return filepath.Join(s.dir, "journal.jsonl") }

func (s *Session) System() string {
	notes := ""
	if s.cfg.Notes != "" {
		notes = "\n" + s.cfg.Notes + "\n"
	}
	r := strings.NewReplacer("{workdir}", s.cfg.Workdir, "{journal}", s.JournalPath(), "{notes}", notes)
	return r.Replace(promptTmpl)
}

// ---- events ----------------------------------------------------------------

// Subscribe returns a stream of events. A subscriber that stops reading is
// dropped (its channel closes); it can resync from Messages.
func (s *Session) Subscribe() (<-chan Event, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.nextSub
	s.nextSub++
	ch := make(chan Event, 512)
	s.subs[id] = ch
	return ch, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if c, ok := s.subs[id]; ok {
			delete(s.subs, id)
			close(c)
		}
	}
}

func (s *Session) emit(e Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emitLocked(e)
}

func (s *Session) emitLocked(e Event) {
	for id, c := range s.subs {
		select {
		case c <- e:
		default:
			delete(s.subs, id)
			close(c)
		}
	}
}

// ---- state -----------------------------------------------------------------

func (s *Session) Messages() []llm.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]llm.Message(nil), s.msgs...)
}

func (s *Session) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// SetModel switches the model for the next call; history stays.
func (s *Session) SetModel(m llm.Model) {
	s.mu.Lock()
	s.model = m
	s.mu.Unlock()
}

func (s *Session) SetThinking(l llm.Level) {
	s.mu.Lock()
	s.thinking = l
	s.mu.Unlock()
}

func (s *Session) window() int {
	w := s.model.Window
	if s.cfg.MaxTokens > 0 && (w == 0 || s.cfg.MaxTokens < w) {
		w = s.cfg.MaxTokens
	}
	return w
}

func (s *Session) Meter() Meter {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.meterLocked()
}

func (s *Session) meterLocked() Meter {
	cache := 0
	if t := s.usage.Context(); t > 0 {
		cache = s.usage.CacheRead * 100 / t
	}
	return Meter{
		Turn: s.turn, Ctx: s.lastCtx, Window: s.window(), CachePct: cache,
		In: s.usage.Context(), Out: s.usage.Output, Cost: s.cost, Secs: time.Since(s.started).Seconds(),
	}
}

func (s *Session) add(m llm.Message) {
	s.mu.Lock()
	s.msgs = append(s.msgs, m)
	s.mu.Unlock()
	s.jr.write(entry{T: "msg", M: &m})
}

// ---- running ---------------------------------------------------------------

// Send starts a turn in the background. It fails if one is already running.
// Send starts a turn with a user message and the files attached to it.
func (s *Session) Send(text string, files ...string) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return ErrBusy
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.running, s.cancel = true, cancel
	s.mu.Unlock()
	go func() {
		s.loop(ctx, text, files)
		cancel()
		s.mu.Lock()
		s.running = false
		m := s.meterLocked()
		s.emitLocked(Event{Type: "idle", Meter: &m})
		s.mu.Unlock()
	}()
	return nil
}

func (s *Session) Interrupt() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

func (s *Session) loop(ctx context.Context, text string, files []string) {
	msg := llm.UserText(text)
	for _, f := range files {
		msg.Parts = append(msg.Parts, llm.Part{Kind: llm.File, Text: f})
	}
	s.add(msg)
	s.emit(Event{Type: "user", Text: text, Files: files})

	for {
		if m := s.Meter(); m.Window > 0 && m.Pct() >= s.cfg.StopPct && !s.hasPending() {
			s.emit(Event{Type: "error", Text: fmt.Sprintf("context is %d%% full; ask the model to compact, or start a new session", m.Pct())})
			return
		}
		msg := s.call(ctx)
		s.mu.Lock()
		s.turn++
		s.usage.Add(msg.Usage)
		s.cost += msg.Cost
		if msg.Usage.Context() > 0 {
			s.lastCtx = msg.Usage.Context() + msg.Usage.Output
		}
		s.mu.Unlock()
		s.add(msg)

		switch msg.Stop {
		case llm.StopAborted:
			s.emit(Event{Type: "notice", Text: "interrupted"})
			return
		case llm.StopError:
			s.emit(Event{Type: "error", Text: msg.Err})
			return
		}
		calls := msg.ToolCalls()
		if len(calls) == 0 {
			return
		}

		for i, c := range calls {
			var out string
			var isErr bool
			switch {
			case msg.Stop == llm.StopLength:
				out, isErr = "your reply hit the output limit and this call was cut off; it was not run", true
			case c.Name != "bash":
				out, isErr = fmt.Sprintf("unknown tool %q; the only tool is bash", c.Name), true
			default:
				s.emit(Event{Type: "tool", ID: c.ID, Name: c.Name, Text: string(c.Args)})
				out, isErr = s.runBash(ctx, c.ID, c.Args)
			}
			if i == len(calls)-1 {
				m := s.Meter()
				out += "\n\n" + m.Line(s.cfg.NudgePct > 0 && m.Pct() >= s.cfg.NudgePct)
			}
			s.add(llm.ToolResult(c.ID, out, isErr))
			s.emit(Event{Type: "tool_result", ID: c.ID, Text: out})
		}
		s.applyPending()
		if ctx.Err() != nil {
			s.emit(Event{Type: "notice", Text: "interrupted"})
			return
		}
		m := s.Meter()
		s.emit(Event{Type: "meter", Meter: &m})
	}
}

// call performs one model request and returns the final assistant message.
func (s *Session) call(ctx context.Context) llm.Message {
	s.mu.Lock()
	model, thinking := s.model, s.thinking
	s.mu.Unlock()
	fail := func(err error) llm.Message {
		return llm.Message{Role: llm.Assistant, Origin: model.Origin(), Stop: llm.StopError, Err: err.Error(), At: time.Now()}
	}
	drv := s.cfg.Drivers[model.API]
	if drv == nil {
		return fail(fmt.Errorf("no driver for api %q", model.API))
	}
	auth, err := s.cfg.Auth(ctx, model.Provider)
	if err != nil {
		return fail(err)
	}
	tools := []llm.ToolSpec{bashSpecForModel()}
	if s.cfg.NoTools {
		tools = nil
	}
	req := llm.Request{System: s.System(), Messages: s.Messages(), Tools: tools, Thinking: thinking, SessionID: s.ID}

	var sawText, sawThinking bool
	for ev := range drv.Stream(ctx, model, auth, req) {
		switch ev.Type {
		case llm.EvTextDelta:
			sawText = true
			s.emit(Event{Type: "text", Text: ev.Delta})
		case llm.EvThinkingDelta:
			sawThinking = true
			s.emit(Event{Type: "thinking", Text: ev.Delta})
		case llm.EvDone, llm.EvError:
			m := *ev.Message
			m.Cost = model.Price.Cost(m.Usage)
			// a driver that did not stream still has to show its content
			for _, p := range m.Parts {
				switch {
				case p.Kind == llm.Thinking && !sawThinking && p.Text != "":
					s.emit(Event{Type: "thinking", Text: p.Text})
				case p.Kind == llm.Text && !sawText && p.Text != "":
					s.emit(Event{Type: "text", Text: p.Text})
				}
			}
			return m
		}
	}
	return fail(errors.New("stream ended without a result"))
}

func bashSpecForModel() llm.ToolSpec { return bashSpec }

// ---- compaction ------------------------------------------------------------

func (s *Session) hasPending() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pending != nil
}

// RequestCompact is what `afk compact` reaches. During a turn it is applied
// right after the current tool results are in, so the call that asked for it
// stays whole; when idle it is applied at once.
func (s *Session) RequestCompact(summary string, keep int) error {
	if _, err := compactMsgs(s.Messages(), summary, keep); err != nil {
		return err
	}
	s.mu.Lock()
	s.pending = &compactReq{summary, keep}
	running := s.running
	s.mu.Unlock()
	if running {
		return nil
	}
	return s.applyPending()
}

func (s *Session) applyPending() error {
	s.mu.Lock()
	p := s.pending
	s.pending = nil
	if p == nil {
		s.mu.Unlock()
		return nil
	}
	before := len(s.msgs)
	n, err := compactMsgs(s.msgs, p.summary, p.keep)
	if err != nil {
		s.emitLocked(Event{Type: "notice", Text: "compaction refused: " + err.Error()})
		s.mu.Unlock()
		return err
	}
	s.msgs = n
	s.lastCtx = estimateTokens(n) // the next response reports the real number
	s.emitLocked(Event{Type: "notice", Text: fmt.Sprintf("compacted %d to %d messages", before, len(n))})
	s.mu.Unlock()
	return s.jr.write(entry{T: "compact", Summary: p.summary, Keep: p.keep})
}

// estimateTokens is a rough chars/4 count, used only until a response
// reports the real context size.
func estimateTokens(msgs []llm.Message) int {
	n := 0
	for _, m := range msgs {
		for _, p := range m.Parts {
			n += len(p.Text) + len(p.Args)
		}
	}
	return n / 4
}
