package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestLogoIsSmallAndBubbles(t *testing.T) {
	m := New(Options{})
	a := m.logoLines(0, true)
	if len(a) != 2 || ansi.StringWidth(a[0]) != 4 || ansi.StringWidth(a[1]) != 4 || ansi.Strip(a[1]) != "⠙⢿⠟⠁" {
		t.Fatal("logo must be the 2x4 braille star")
	}
	if strings.Join(a, "") == strings.Join(m.logoLines(10, true), "") {
		t.Fatal("alive logo must change between frames")
	}
	if strings.Join(m.logoLines(0, false), "") != strings.Join(m.logoLines(10, false), "") {
		t.Fatal("idle logo must be static")
	}
	t.Log("\n" + ansi.Strip(strings.Join(a, "\n")))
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
