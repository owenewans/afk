package tui

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"github.com/owenewans/afk/internal/agent"
	"github.com/owenewans/afk/internal/llm"
)

// commandOf pulls the shell command out of a bash tool call's arguments.
func commandOf(args string) string {
	var a struct{ Command string }
	if json.Unmarshal([]byte(args), &a) == nil && a.Command != "" {
		return a.Command
	}
	return args
}

// outputLines is a tool result as shown to the user: the harness's own
// meter line is for the model and is dropped here.
func outputLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(l, "[afk] ") {
			continue
		}
		out = append(out, l)
	}
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	return out
}

// itemsFromMessages rebuilds what the screen shows from a stored history.
func itemsFromMessages(msgs []llm.Message) []item {
	var out []item
	wi := -1
	newWork := func(at time.Time) {
		out = append(out, item{kind: kWork, start: at.UnixNano()})
		wi = len(out) - 1
	}
	bump := func(at time.Time) {
		if wi >= 0 && out[wi].start > 0 && !at.IsZero() {
			out[wi].secs = float64(at.UnixNano()-out[wi].start) / 1e9
		}
	}
	for _, m := range msgs {
		switch m.Role {
		case llm.User:
			if strings.HasPrefix(m.Text(), "[afk]") {
				out = append(out, item{kind: kNotice, text: "earlier conversation compacted"})
				wi = -1
				continue
			}
			var files []string
			for _, p := range m.Parts {
				if p.Kind == llm.File {
					files = append(files, p.Text)
				}
			}
			out = append(out, item{kind: kUser, text: withFileNames(m.Text(), files)})
			newWork(m.At)

		case llm.Assistant:
			if wi < 0 {
				newWork(m.At)
			}
			var narr string
			calls := false
			for _, p := range m.Parts {
				switch p.Kind {
				case llm.Thinking:
					if !p.Redacted && p.Text != "" {
						out[wi].kids = append(out[wi].kids, item{kind: kThinking, text: p.Text})
					}
				case llm.Text:
					narr += p.Text
				case llm.ToolCall:
					calls = true
					out[wi].kids = append(out[wi].kids, item{kind: kBash, id: p.ID, text: commandOf(string(p.Args))})
				}
			}
			switch {
			case calls && strings.TrimSpace(narr) != "":
				// narration goes before the calls it introduces
				kids := out[wi].kids
				idx := len(kids)
				for idx > 0 && kids[idx-1].kind == kBash && kids[idx-1].out == nil {
					idx--
				}
				kids = append(kids[:idx:idx], append([]item{{kind: kNarr, text: narr}}, kids[idx:]...)...)
				out[wi].kids = kids
			case !calls && strings.TrimSpace(narr) != "":
				out = append(out, item{kind: kAssistant, text: narr})
			}
			if m.Stop == llm.StopError && m.Err != "" {
				out = append(out, item{kind: kError, text: m.Err})
			}
			bump(m.At)

		case llm.Tool:
			if wi < 0 {
				continue
			}
			for i := range out[wi].kids {
				if k := &out[wi].kids[i]; k.kind == kBash && k.id == m.ToolCallID {
					k.out = outputLines(m.Text())
					if k.out == nil {
						k.out = []string{}
					}
				}
			}
			bump(m.At)
		}
	}
	return out
}

func withFileNames(text string, files []string) string {
	for _, f := range files {
		text += "\n+ " + filepath.Base(f)
	}
	return strings.TrimPrefix(text, "\n")
}

// lastWork is the index of the newest kWork item, or -1.
func lastWork(items []item) int {
	for i := len(items) - 1; i >= 0; i-- {
		if items[i].kind == kWork {
			return i
		}
	}
	return -1
}

// applyEvent folds one live event from the daemon into the screen state.
func (m Model) applyEvent(e agent.Event) Model {
	switch e.Type {
	case "user":
		m.items = append(m.items, item{kind: kUser, text: withFileNames(e.Text, e.Files)}, item{kind: kWork, start: time.Now().UnixNano()})
		m.workIdx = len(m.items) - 1
		if animate {
			m.freshIdx, m.fresh = m.workIdx-1, freshTicks
		}
		m.running = true
		m.off = 0

	case "thinking":
		w := m.work()
		if w == nil {
			return m
		}
		if n := len(w.kids); n > 0 && w.kids[n-1].kind == kThinking {
			w.kids[n-1].text += e.Text
		} else {
			w.kids = append(w.kids, item{kind: kThinking, text: e.Text})
		}

	case "text":
		if n := len(m.items); n == 0 || m.items[n-1].kind != kAssistant || n-1 <= m.workIdx {
			m.items = append(m.items, item{kind: kAssistant})
		}
		m.items[len(m.items)-1].text += e.Text

	case "tool":
		w := m.work()
		if w == nil {
			return m
		}
		// text written before a tool call was narration, not the answer
		if n := len(m.items); n-1 > m.workIdx && m.items[n-1].kind == kAssistant {
			w.kids = append(w.kids, item{kind: kNarr, text: m.items[n-1].text})
			m.items = m.items[:n-1]
		}
		w.kids = append(w.kids, item{kind: kBash, id: e.ID, text: commandOf(e.Text)})

	case "tool_result":
		if w := m.work(); w != nil {
			for i := range w.kids {
				if k := &w.kids[i]; k.kind == kBash && k.id == e.ID {
					k.out = outputLines(e.Text)
					if k.out == nil {
						k.out = []string{}
					}
				}
			}
		}

	case "meter":
		if e.Meter != nil {
			m.mtr, m.mtrAt = *e.Meter, time.Now()
		}

	case "notice":
		m.items = append(m.items, item{kind: kNotice, text: e.Text})

	case "error":
		m.items = append(m.items, item{kind: kError, text: e.Text})

	case "idle":
		m.running = false
		m.info.Unseen = true
		m.retryPictures()
		if w := m.work(); w != nil && w.start > 0 {
			w.secs = float64(time.Now().UnixNano()-w.start) / 1e9
		}
		if e.Meter != nil {
			m.mtr, m.mtrAt = *e.Meter, time.Now()
		}
	}
	return m
}

// work is the kWork item of the turn in progress.
func (m *Model) work() *item {
	if m.workIdx < 0 || m.workIdx >= len(m.items) || m.items[m.workIdx].kind != kWork {
		return nil
	}
	return &m.items[m.workIdx]
}
