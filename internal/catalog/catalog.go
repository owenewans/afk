// Package catalog knows which providers and models exist, what they cost and
// which wire protocol to speak. It is built from models.dev (experimental v2
// schema): a snapshot is embedded in the binary so afk works offline, and a
// user file can add or override entries.
package catalog

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"sync"

	"github.com/owenewans/afk/internal/llm"
)

//go:embed data/catalog.json.gz
var snapshot []byte

type Endpoint struct {
	API     string     `json:"api"` // an llm driver name
	BaseURL string     `json:"base_url"`
	Compat  llm.Compat `json:"compat,omitempty"`
}

type Entry struct {
	ID        string     `json:"id"`
	Name      string     `json:"name,omitempty"`
	Window    int        `json:"window,omitempty"`
	MaxOutput int        `json:"max_output,omitempty"`
	Reasoning bool       `json:"reasoning,omitempty"`
	Efforts   []string   `json:"efforts,omitempty"`
	Image     bool       `json:"image,omitempty"`
	Price     llm.Price  `json:"price"`
	Rec       string     `json:"rec,omitempty"` // the protocol models.dev recommends
	Endpoints []Endpoint `json:"endpoints"`
}

type Provider struct {
	ID   string   `json:"id"`
	Name string   `json:"name"`
	Doc  string   `json:"doc,omitempty"`
	Env  []string `json:"env,omitempty"` // API key variables
	// Account marks providers reached by signing in to an account (OAuth),
	// never by an API key.
	Account bool    `json:"account,omitempty"`
	Models  []Entry `json:"models"`
}

type Catalog struct {
	mu        sync.RWMutex
	providers map[string]*Provider
}

func decode(r io.Reader) ([]Provider, error) {
	var ps []Provider
	return ps, json.NewDecoder(r).Decode(&ps)
}

// Snapshot is the embedded catalog.
func Snapshot() ([]Provider, error) {
	zr, err := gzip.NewReader(bytes.NewReader(snapshot))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return decode(zr)
}

// EncodeSnapshot writes providers in the embedded format.
func EncodeSnapshot(w io.Writer, ps []Provider) error {
	zw, err := gzip.NewWriterLevel(w, gzip.BestCompression)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(zw).Encode(ps); err != nil {
		return err
	}
	return zw.Close()
}

// LoadWith builds the catalog from the embedded snapshot, an optional
// refreshed cache and an optional user file (a JSON array of Provider), in
// that order of precedence. User models replace models with the same id; a
// user provider replaces nothing it does not name. A broken cache is ignored.
func LoadWith(userFile, cacheFile string) (*Catalog, error) {
	ps, err := Snapshot()
	if err != nil {
		return nil, fmt.Errorf("embedded catalog: %w", err)
	}
	if cacheFile != "" {
		if cps, _, err := readCache(cacheFile); err == nil && len(cps) > 0 {
			ps = cps
		}
	}
	ps = adaptCopilot(ps)
	c := &Catalog{providers: map[string]*Provider{}}
	for i := range ps {
		c.providers[ps[i].ID] = &ps[i]
	}
	ag := antigravityProvider()
	c.providers[ag.ID] = &ag
	cx := codexProvider()
	c.providers[cx.ID] = &cx
	if userFile == "" {
		return c, nil
	}
	f, err := os.Open(userFile)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	user, err := decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", userFile, err)
	}
	for _, up := range user {
		c.merge(up)
	}
	return c, nil
}

func (c *Catalog) merge(up Provider) {
	p := c.providers[up.ID]
	if p == nil {
		cp := up
		c.providers[up.ID] = &cp
		return
	}
	if up.Name != "" {
		p.Name = up.Name
	}
	if len(up.Env) > 0 {
		p.Env = up.Env
	}
	for _, m := range up.Models {
		replaced := false
		for i := range p.Models {
			if p.Models[i].ID == m.ID {
				p.Models[i], replaced = m, true
			}
		}
		if !replaced {
			p.Models = append(p.Models, m)
		}
	}
}

// Reload rebuilds the catalog in place (after a refresh).
func (c *Catalog) Reload(userFile, cacheFile string) error {
	n, err := LoadWith(userFile, cacheFile)
	if err != nil {
		return err
	}
	c.mu.Lock()
	c.providers = n.providers
	c.mu.Unlock()
	return nil
}

// Providers lists providers sorted by id.
func (c *Catalog) Providers() []*Provider {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]*Provider, 0, len(c.providers))
	for _, p := range c.providers {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (c *Catalog) Provider(id string) *Provider {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.providers[id]
}

// Resolve turns "provider" + "model" into a callable llm.Model. have says
// which protocols have a driver; the recommended protocol wins when it does.
func (c *Catalog) Resolve(provider, model string, have func(api string) bool) (llm.Model, error) {
	c.mu.RLock()
	p := c.providers[provider]
	c.mu.RUnlock()
	if p == nil {
		return llm.Model{}, fmt.Errorf("unknown provider %q", provider)
	}
	for _, e := range p.Models {
		if e.ID != model {
			continue
		}
		ep, ok := e.pick(have)
		if !ok {
			return llm.Model{}, fmt.Errorf("%s/%s: no supported protocol", provider, model)
		}
		return llm.Model{
			ID: e.ID, Provider: provider, API: ep.API, BaseURL: os.ExpandEnv(ep.BaseURL),
			Window: e.Window, MaxOutput: e.MaxOutput, Reasoning: e.Reasoning, Image: e.Image, Efforts: e.Efforts, Price: e.Price, Compat: ep.Compat,
		}, nil
	}
	return llm.Model{}, fmt.Errorf("unknown model %s/%s", provider, model)
}

func (e Entry) pick(have func(string) bool) (Endpoint, bool) {
	for _, ep := range e.Endpoints {
		if ep.API == e.Rec && have(ep.API) {
			return ep, true
		}
	}
	for _, ep := range e.Endpoints {
		if have(ep.API) {
			return ep, true
		}
	}
	return Endpoint{}, false
}

var oldGemini = regexp.MustCompile(`^gemini-([123][.-]|robotics)`)

// Outdated reports whether a model is superseded and should not be offered.
// It still resolves, so a session that already uses it keeps working.
func Outdated(provider, model string) bool {
	switch provider {
	case "google", "google-vertex":
		return oldGemini.MatchString(model)
	}
	return false
}

// Usable lists the models of a provider that afk can actually call.
func (c *Catalog) Usable(provider string, have func(string) bool) []Entry {
	c.mu.RLock()
	p := c.providers[provider]
	c.mu.RUnlock()
	if p == nil {
		return nil
	}
	var out []Entry
	for _, e := range p.Models {
		if _, ok := e.pick(have); ok {
			out = append(out, e)
		}
	}
	return out
}
