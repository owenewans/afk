package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestLogoIsSmallAndBubbles(t *testing.T) {
	m := New(Options{})
	a := m.logoLines(0, true)
	if len(a) != 3 || ansi.StringWidth(a[0]) != logoW || ansi.StringWidth(a[1]) != logoW {
		t.Fatalf("logo must be 3 lines of %d cells", logoW)
	}
	if strings.Join(a, "") == strings.Join(m.logoLines(10, true), "") {
		t.Fatal("alive logo must change between frames")
	}
	if strings.Join(m.logoLines(0, false), "") != strings.Join(m.logoLines(10, false), "") {
		t.Fatal("idle logo must be static")
	}
	t.Log("\n" + ansi.Strip(a[0]) + "\n" + ansi.Strip(a[1]))
}
