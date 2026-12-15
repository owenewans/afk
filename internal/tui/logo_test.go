package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func plain(lines []string) string {
	var out []string
	for _, l := range lines {
		out = append(out, strings.TrimRight(ansi.Strip(l), " "))
	}
	return strings.Join(out, "\n")
}

func TestLogoTypesItselfInThenBlinks(t *testing.T) {
	m := New(Options{Config: Options{}.Config})
	if got := plain(m.logoLines(0, true)); strings.TrimSpace(got) != "" {
		t.Fatalf("frame 0 must be empty:\n%s", got)
	}
	a, b := plain(m.logoLines(20, true)), plain(m.logoLines(introTicks, true))
	if a == b || strings.TrimSpace(a) == "" {
		t.Fatalf("the logo must grow between frames:\n%s\n--\n%s", a, b)
	}
	// the cursor blinks in loop mode and stays in static mode
	on, off := plain(m.logoLines(logoCursor, true)), plain(m.logoLines(logoCursor+logoBlink, true))
	if on == off {
		t.Fatal("cursor must blink")
	}
	if plain(m.logoLines(logoCursor+logoBlink, false)) != on {
		t.Fatal("the static logo keeps its cursor")
	}
	t.Log("\n" + on)
}
