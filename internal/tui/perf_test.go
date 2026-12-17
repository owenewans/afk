package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/owenewans/afk/internal/agent"
)

func buildLargeConversation() Model {
	m := New(Options{})
	m.conn, m.w, m.h = connected, 120, 36
	m.sid = "large-session"
	m.info.Model = "claude-opus-4-6"
	m.info.Provider = "anthropic"
	m.info.Thinking = "xhigh"

	codeBlock := "```go\n" + strings.Repeat("func processItem(ctx context.Context, items []string) error {\n\tfor i, v := range items {\n\t\tif len(v) > 0 {\n\t\t\tfmt.Println(i, v)\n\t\t}\n\t}\n\treturn nil\n}\n", 12) + "```"
	prose := "Here is a detailed analysis with **bold text**, *italic notes*, `inline_code_identifiers`, [documentation](https://example.com/docs), and bullet points:\n- First item with some explanation that wraps across terminal columns cleanly\n- Second item with `path/to/some/file.go` and **important** details\n\n" + codeBlock

	var toolOut []string
	for j := 0; j < 120; j++ {
		toolOut = append(toolOut, fmt.Sprintf("internal/pkg/file_%03d.go:%d: matched symbol in long repository search output line", j, j*7+1))
	}

	for turn := 0; turn < 80; turn++ {
		m.items = append(m.items, item{
			kind: kUser,
			text: fmt.Sprintf("Turn %d: please inspect the codebase and optimize rendering & scrolling", turn),
		})
		w := item{kind: kWork, start: int64(turn+1) * 1e9, secs: 14.2}
		for k := 0; k < 4; k++ {
			w.kids = append(w.kids,
				item{kind: kThinking, text: "Let me check the layout pipeline and profile allocations across turns and tool outputs."},
				item{kind: kBash, id: fmt.Sprintf("t-%d-%d", turn, k), text: "rg -n 'render|scroll' internal/", out: toolOut},
			)
		}
		m.items = append(m.items, w, item{kind: kAssistant, text: prose})
	}
	m.workIdx = len(m.items) - 2
	return m
}

func TestLargeConversationScrollAndStreamSpeed(t *testing.T) {
	m := buildLargeConversation()
	// Cold frame (collapsed)
	_ = m.View()

	// Expand all 80 turns (320 bash outputs * 120 lines = ~40,000 lines!)
	m.expand = true
	m.reveal = revealAll
	_ = m.View() // populate expanded cache once

	start := time.Now()
	// Simulate 60 wheel scroll steps up and down + 60 live streaming events & shimmer ticks
	for i := 0; i < 30; i++ {
		next, _ := m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp})
		m = next.(Model)
		_ = m.View()
	}
	for i := 0; i < 30; i++ {
		next, _ := m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
		m = next.(Model)
		_ = m.View()
	}
	m.running = true
	m.items = append(m.items, item{kind: kWork, start: time.Now().UnixNano()})
	m.workIdx = len(m.items) - 1
	for i := 0; i < 40; i++ {
		m = m.applyEvent(agent.Event{Type: "thinking", Text: " analyzing frame time and line cache performance..."})
		m.spin++
		_ = m.View()
	}
	for i := 0; i < 40; i++ {
		m = m.applyEvent(agent.Event{Type: "text", Text: "Streaming **fast** markdown response token by token with `code` spans.\n"})
		m.spin++
		_ = m.View()
	}
	elapsed := time.Since(start)
	t.Logf("140 TUI frames (scroll + expanded 40k-line work + live streaming) took %v (%.3f ms/frame)", elapsed, float64(elapsed.Microseconds())/1000.0/140.0)
	if elapsed > 250*time.Millisecond {
		t.Fatalf("large conversation TUI rendering too slow: %v for 140 frames", elapsed)
	}
}
