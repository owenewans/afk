package daemon

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"github.com/owenewans/afk/internal/llm"
)

// IconKeys are the icons a session can get. The client maps a key to a glyph.
var IconKeys = []string{"code", "bug", "db", "terminal", "bolt", "flask", "cog", "globe", "lock", "send"}

const namerSystem = `You name coding-agent sessions. Reply with one JSON object and nothing else: {"name": "...", "icon": "..."}.
"name": two to four lowercase words that say what the session is about.
"icon": exactly one of: code bug db terminal bolt flask cog globe lock send.`

// autoName asks the session's own model for a name and an icon, from what
// happened in the session. Failures leave the name as it was.
func (d *Daemon) autoName(id string, l *live) {
	l.mu.Lock()
	if l.naming || l.meta.Plain {
		l.mu.Unlock()
		return
	}
	l.naming = true
	l.mu.Unlock()
	d.broadcast(l.info(id))
	defer func() {
		l.mu.Lock()
		l.naming = false
		l.mu.Unlock()
		d.broadcast(l.info(id))
	}()

	msgs := l.s.Messages()
	var first, last string
	for _, m := range msgs {
		if m.Role == llm.User && first == "" && !strings.HasPrefix(m.Text(), "[afk]") {
			first = m.Text()
			for _, p := range m.Parts {
				if p.Kind == llm.File {
					first = strings.TrimSpace(first + " " + filepath.Base(p.Text))
				}
			}
		}
		if m.Role == llm.Assistant && m.Text() != "" {
			last = m.Text()
		}
	}
	if first == "" {
		return
	}
	cfg, err := d.agentConfig(id, l.meta)
	if err != nil {
		return
	}
	drv := cfg.Drivers[cfg.Model.API]
	if drv == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	a, err := cfg.Auth(ctx, cfg.Model.Provider)
	if err != nil {
		return
	}
	prompt := "First request:\n" + clip(first, 1200) + "\n\nLatest answer:\n" + clip(last, 1200)
	var text string
	for ev := range drv.Stream(ctx, cfg.Model, a, llm.Request{System: namerSystem, Messages: []llm.Message{llm.UserText(prompt)}, MaxTokens: 400, Thinking: llm.LevelOff}) {
		if ev.Type == llm.EvDone {
			text = ev.Message.Text()
		}
		if ev.Type == llm.EvError {
			return
		}
	}
	name, icon, ok := ParseName(text)
	if !ok {
		return
	}
	d.setName(id, l, name, icon)
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// ParseName reads {"name","icon"} out of a model reply, tolerating chatter
// around the JSON and icon keys outside the list.
func ParseName(text string) (name, icon string, ok bool) {
	i, j := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if i < 0 || j < i {
		return "", "", false
	}
	var v struct{ Name, Icon string }
	if json.Unmarshal([]byte(text[i:j+1]), &v) != nil {
		return "", "", false
	}
	name = strings.ToLower(strings.TrimSpace(v.Name))
	if r := []rune(name); len(r) > 40 {
		name = string(r[:40])
	}
	if name == "" {
		return "", "", false
	}
	icon = "cog"
	for _, k := range IconKeys {
		if k == strings.ToLower(strings.TrimSpace(v.Icon)) {
			icon = k
		}
	}
	return name, icon, true
}
