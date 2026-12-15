// Package config reads ~/.afk/config.toml and knows where afk keeps things.
package config

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

type Config struct {
	Theme      string `toml:"theme"`
	AutoAttach bool   `toml:"auto_attach"` // the client starts afkd when it is not running
	Icons      bool   `toml:"icons"`       // Nerd Font glyphs for session icons
	Model      string `toml:"model"`       // "provider/model" for new sessions
	Thinking   string `toml:"thinking"`

	Context struct {
		NudgePct  int `toml:"nudge_pct"`  // tell the model to compact
		StopPct   int `toml:"stop_pct"`   // stop the loop
		MaxTokens int `toml:"max_tokens"` // absolute cap, whichever comes first (0 = off)
	} `toml:"context"`

	Catalog struct {
		Refresh bool `toml:"refresh"` // update the model catalog from models.dev once a day
	} `toml:"catalog"`
}

func Default() Config {
	c := Config{Theme: "dark", AutoAttach: true, Icons: true, Thinking: "medium"}
	c.Context.NudgePct = 80
	c.Context.StopPct = 95
	c.Catalog.Refresh = true
	return c
}

// Paths are the files afk uses. Everything lives under Home.
type Paths struct{ Home string }

func NewPaths() Paths {
	if h := os.Getenv("AFK_HOME"); h != "" {
		return Paths{Home: h}
	}
	u, err := os.UserHomeDir()
	if err != nil {
		u = "."
	}
	return Paths{Home: filepath.Join(u, ".afk")}
}

func (p Paths) Config() string       { return filepath.Join(p.Home, "config.toml") }
func (p Paths) Auth() string         { return filepath.Join(p.Home, "auth.json") }
func (p Paths) Models() string       { return filepath.Join(p.Home, "models.json") }
func (p Paths) Sessions() string     { return filepath.Join(p.Home, "sessions") }
func (p Paths) Socket() string       { return filepath.Join(p.Home, "afkd.sock") }
func (p Paths) CatalogCache() string { return filepath.Join(p.Home, "cache", "catalog.json") }
func (p Paths) Log() string          { return filepath.Join(p.Home, "afkd.log") }

// Load reads the config file over the defaults; a missing file is fine.
func Load(p Paths) (Config, error) {
	c := Default()
	b, err := os.ReadFile(p.Config())
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	return c, toml.Unmarshal(b, &c)
}

// Set writes one top-level string key to config.toml, leaving everything else
// (comments, tables, other keys) as it was. The file is created if missing.
func Set(p Paths, key, value string) error {
	b, err := os.ReadFile(p.Config())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	line := key + " = " + strconv.Quote(value)
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(b) == 0 {
		lines = nil
	}
	done, table := false, len(lines)
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "[") {
			table = i
			break
		}
		if k, _, ok := strings.Cut(t, "="); ok && strings.TrimSpace(k) == key {
			lines[i], done = line, true
			break
		}
	}
	if !done {
		for table > 0 && table < len(lines) && strings.TrimSpace(lines[table-1]) == "" {
			table-- // keep the blank line that separates the table
		}
		lines = append(lines[:table], append([]string{line}, lines[table:]...)...)
	}
	if err := os.MkdirAll(filepath.Dir(p.Config()), 0o755); err != nil {
		return err
	}
	tmp := p.Config() + ".tmp"
	if err := os.WriteFile(tmp, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p.Config())
}
