package tui

import (
	"encoding/json"
	"os"
	"path/filepath"

	"charm.land/lipgloss/v2"

	"github.com/owenewans/afk/internal/config"
)

// Theme is the whole visual language of the TUI: no borders, only colour.
type Theme struct {
	Name   string
	Bg     string // about the terminal background, to fake transparency
	Fg     string // body text
	Dim    string // secondary text, tool output, footer
	Accent string // user prompt, rules, selection
	Ok     string
	Warn   string
	Danger string
}

var themes = []Theme{
	{Name: "dark", Bg: "#141414", Fg: "#d4d4d8", Dim: "#71717a", Accent: "#a78bfa", Ok: "#86efac", Warn: "#fcd34d", Danger: "#f87171"},
	{Name: "light", Bg: "#fafafa", Fg: "#27272a", Dim: "#71717a", Accent: "#6d28d9", Ok: "#15803d", Warn: "#b45309", Danger: "#b91c1c"},
	{Name: "gray", Bg: "#17181a", Fg: "#c9ccd1", Dim: "#6b7078", Accent: "#98a2b3", Ok: "#9bb5a3", Warn: "#c2b38c", Danger: "#c48d8d"},
	{Name: "mono", Bg: "#111111", Fg: "#e4e4e7", Dim: "#71717a", Accent: "#e4e4e7", Ok: "#e4e4e7", Warn: "#e4e4e7", Danger: "#e4e4e7"},
}

// The desktop can keep its own colours in ~/.afk/theme.json; they show up as
// the theme "system".
func init() {
	b, err := os.ReadFile(filepath.Join(config.NewPaths().Home, "theme.json"))
	if err != nil {
		return
	}
	t := themes[0]
	if json.Unmarshal(b, &t) != nil {
		return
	}
	t.Name = "system"
	themes = append(themes, t)
}

func themeByName(name string) Theme {
	for _, t := range themes {
		if t.Name == name {
			return t
		}
	}
	return themes[0]
}

// styles are derived from a theme once per theme change.
type styles struct {
	fg, dim, accent, ok, warn, danger lipgloss.Style
	bold                              lipgloss.Style
}

func newStyles(t Theme) styles {
	f := func(c string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(c)) }
	return styles{
		fg: f(t.Fg), dim: f(t.Dim), accent: f(t.Accent),
		ok: f(t.Ok), warn: f(t.Warn), danger: f(t.Danger),
		bold: f(t.Fg).Bold(true),
	}
}
