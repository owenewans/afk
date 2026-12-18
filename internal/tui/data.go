package tui

import (
	"github.com/owenewans/afk/internal/agent"
	"github.com/owenewans/afk/internal/daemon"
)

type kind int

const (
	kUser      kind = iota
	kWork           // everything the agent does between a prompt and its answer
	kThinking       // only inside a kWork
	kBash           // only inside a kWork
	kNarr           // text the model wrote before a tool call; only inside a kWork
	kAssistant      // the answer
	kNotice
	kError
)

type item struct {
	kind  kind
	text  string   // message text, thinking text, or the bash command
	id    string   // tool call id (kBash)
	out   []string // bash output
	secs  float64  // duration of a kWork
	start int64    // unix nanoseconds a kWork began
	kids  []item   // contents of a kWork
}

type command struct{ name, hint string }

var commands = []command{
	{"/login", "sign in with an API key or an account"},
	{"/model", "switch model"},
	{"/thinking", "set thinking level"},
	{"/theme", "change theme"},
	{"/compact", "ask the model to compact its context"},
	{"/sessions", "switch to another session"},
	{"/usage", "subscription limits"},
	{"/clear", "clear the screen"},
}

var defaultLevels = []string{"off", "minimal", "low", "medium", "high", "xhigh"}

const compactAsk = "Your context is being compacted: write what must survive into a summary file and run `afk compact --summary FILE --keep N`."

// Nerd Font glyphs for the icon keys the daemon's namer can choose.
var iconGlyphs = map[string]string{
	"code": "", "bug": "", "db": "", "terminal": "", "bolt": "",
	"flask": "", "cog": "", "globe": "", "lock": "", "send": "",
}

var _ = daemon.IconKeys // the key list lives with the namer

type menuItem struct {
	id, label, hint string
	icon            string // a glyph, already resolved
	header          bool
	raw             string       // a ready line that is shown, never selected
	active          bool         // configured (login)
	unseen          bool         // finished without being viewed (sessions)
	meter           *agent.Meter // shown in the meter line while hovered (sessions)
	busy            int          // >0: shimmering, ticks left
}

func plainMenu(ss ...string) []menuItem {
	out := make([]menuItem, len(ss))
	for i, s := range ss {
		out[i] = menuItem{id: s, label: s}
	}
	return out
}

func themeMenu() []menuItem {
	var names []string
	for _, t := range themes {
		names = append(names, t.Name)
	}
	return plainMenu(names...)
}
