// Package config reads ~/.afk/config.toml and knows where afk keeps things.
package config

import (
	"errors"
	"os"
	"path/filepath"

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
