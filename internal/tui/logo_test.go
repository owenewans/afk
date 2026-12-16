package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestLogoIsASpinner(t *testing.T) {
	m := New(Options{})
	var seen []string
	for f := 0; f < 2*len(spinner); f += 2 {
		l := m.logoLines(f, true)
		if len(l) != 1 || ansi.StringWidth(l[0]) != 1 {
			t.Fatal("logo must be one cell")
		}
		seen = append(seen, ansi.Strip(l[0]))
	}
	if strings.Join(seen, " ") != "⠋ ⠙ ⠹ ⠸ ⠼ ⠴ ⠦ ⠧ ⠇ ⠏" {
		t.Fatalf("frames = %v", seen)
	}
	if strings.Join(m.logoLines(0, false), "") != strings.Join(m.logoLines(10, false), "") {
		t.Fatal("idle logo must stand still")
	}
}

func TestLogoStaysPinnedWhenScrolling(t *testing.T) {
	m := New(Options{})
	m.conn, m.w, m.h = connected, 80, 24
	for i := 0; i < 100; i++ {
		m.items = append(m.items, item{kind: kNotice, text: "line"})
	}
	head := ansi.Strip(strings.Join(m.header(), "\n"))
	for _, off := range []int{0, 10, 1000} {
		m.off = off
		top := strings.Split(ansi.Strip(m.View().Content), "\n")[:len(m.header())]
		if strings.Join(top, "\n") != head {
			t.Fatalf("off %d: logo is not on top:\n%s", off, strings.Join(top, "\n"))
		}
	}
}
