package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func mdPlain(m Model, src string, w int) string {
	var out []string
	for _, l := range m.renderMD(m.markdown(src, w), 0) {
		out = append(out, strings.TrimRight(ansi.Strip(l), " "))
	}
	return strings.Join(out, "\n")
}

func TestMarkdown(t *testing.T) {
	m := New(Options{})
	src := "# Title\n" +
		"Я работаю в `/home/x` через **bash** и *могу* помочь, 2 * 3 = 6, snake_case_name.\n\n" +
		"- **Код:** писать и [docs](https://example.com)\n" +
		"  1. nested\n" +
		"> quoted\n" +
		"---\n" +
		"| a | bb |\n|---|---|\n| 1 | **2** |\n\n" +
		"```go\nfunc main() {}\n```\n" +
		"~~old~~ \\*literal\\*"
	got := mdPlain(m, src, 80)
	t.Log("\n" + got)
	for _, want := range []string{
		" Title",
		"через bash и могу помочь, 2 * 3 = 6, snake_case_name.",
		" - Код: писать и docs",
		"   1. nested",
		" │ quoted",
		" a  bb",
		" 1  2",
		"   func main() {}",
		" old *literal*",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, bad := range []string{"**", "```", "](", "`/home"} {
		if strings.Contains(got, bad) {
			t.Errorf("markup %q left in output", bad)
		}
	}
	// emphasis is real styling, not just removed markers
	raw := strings.Join(m.renderMD(m.markdown("**b**", 80), 0), "")
	if !strings.Contains(raw, "\x1b[1") {
		t.Errorf("bold not styled: %q", raw)
	}
}

func TestMarkdownWrapsWithHangingIndent(t *testing.T) {
	m := New(Options{})
	got := strings.Split(mdPlain(m, "- one two three four five six seven", 16), "\n")
	if len(got) < 2 || !strings.HasPrefix(got[1], "   ") {
		t.Fatalf("list continuation must hang under the text:\n%s", strings.Join(got, "\n"))
	}
	for _, l := range got {
		if ansi.StringWidth(l) > 17 {
			t.Fatalf("line too wide: %q", l)
		}
	}
}

func TestMarkdownStreamingUnclosed(t *testing.T) {
	m := New(Options{})
	got := mdPlain(m, "start **bold that is not closed yet\n```py\nprint(1)", 80)
	if !strings.Contains(got, "**bold") || !strings.Contains(got, "print(1)") {
		t.Fatalf("partial markdown must stay readable:\n%s", got)
	}
}
