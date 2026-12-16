package tui

import (
	"image"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestPictures(t *testing.T) {
	defer func(v bool) { animate = v }(animate)
	animate = false
	m := New(Options{})
	m.w, m.h, m.sid = 80, 40, "s"
	m.cellW, m.cellH = 10, 20
	m.pics[m.picKey("/tmp/a b.png")] = picture{img: image.NewRGBA(image.Rect(0, 0, 200, 100))}
	m.items = []item{{kind: kAssistant, text: "before\n![chart](</tmp/a b.png>)\nafter\n```\n![no](/tmp/a%20b.png)\n```\n![gone](/nope.png)"}}

	rows := m.itemLines(0)
	images := m.placePictures(rows)
	if len(images) != 1 {
		t.Fatalf("got %d pictures, want 1: %q", len(images), rows)
	}
	im := images[0]
	if im.Width != 20 || im.Height != 5 || im.Y != 2 || im.Clip.Min.Y != 2 || im.Clip.Max.Y != 7 {
		t.Fatalf("placed %+v clip %v", im, im.Clip)
	}
	text := ansi.Strip(strings.Join(rows, "\n"))
	for _, want := range []string{"before", "after", "gone", "![no]"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q is missing from %q", want, text)
		}
	}
	if strings.Contains(text, "chart") || strings.Contains(text, "\x00") {
		t.Errorf("a shown picture must replace its markdown: %q", text)
	}

	// scrolled so that only its last two rows are visible
	win := m.itemLines(0)[5:7]
	images = m.placePictures(win)
	if len(images) != 1 || images[0].Y != -3 || images[0].Clip.Min.Y != 0 || images[0].Clip.Max.Y != 2 {
		t.Fatalf("scrolled: %+v", images)
	}
}

func TestImagePaths(t *testing.T) {
	got := imagePaths("![a](x.png) and ![b](https://e.com/y.png) and ![c](~/z%20w.jpg) [not](k.png)")
	if strings.Join(got, "|") != "x.png|~/z w.jpg" {
		t.Fatalf("%q", got)
	}
}
