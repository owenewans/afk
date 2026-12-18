// Package daemon is afkd: it owns the sessions, keeps them running while no
// client is attached, and serves clients over a unix socket.
package daemon

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/owenewans/afk/internal/agent"
	"github.com/owenewans/afk/internal/auth"
	"github.com/owenewans/afk/internal/catalog"
	"github.com/owenewans/afk/internal/config"
	"github.com/owenewans/afk/internal/llm"
	"github.com/owenewans/afk/internal/notes"
	"github.com/owenewans/afk/internal/oauth"
	"github.com/owenewans/afk/internal/phone"
	"github.com/owenewans/afk/internal/proto"
	"github.com/owenewans/afk/internal/rpc"
	"github.com/owenewans/afk/internal/usage"
)

type Meta struct {
	Name      string      `json:"name"`
	Icon      string      `json:"icon"`
	Workdir   string      `json:"workdir"`
	Provider  string      `json:"provider"`
	Model     string      `json:"model"`
	Thinking  string      `json:"thinking"`
	Created   time.Time   `json:"created"`
	Updated   time.Time   `json:"updated"`
	LastMeter agent.Meter `json:"last_meter"`
	Plain     bool        `json:"plain,omitempty"` // no tools, not listed, not named
	Pinned    bool        `json:"pinned,omitempty"`
	Unseen    bool        `json:"unseen,omitempty"`
}

type live struct {
	s      *agent.Session
	mu     sync.Mutex // guards meta and naming
	meta   Meta
	naming bool
}

type Daemon struct {
	Paths   config.Paths
	Cfg     config.Config
	Cat     *catalog.Catalog
	Store   *auth.Store
	Drivers map[string]llm.Driver
	Build   string // identifies the afkd binary, see client.BuildID
	Phone   *phone.Server

	mu    sync.Mutex
	live  map[string]*live
	peers map[*rpc.Peer]bool

	oauth oauthFlows
}

func New(p config.Paths, cfg config.Config, cat *catalog.Catalog, store *auth.Store, drivers map[string]llm.Driver) *Daemon {
	return &Daemon{Phone: phone.New(p), Paths: p, Cfg: cfg, Cat: cat, Store: store, Drivers: drivers, live: map[string]*live{}, peers: map[*rpc.Peer]bool{}}
}

func (d *Daemon) haveDriver(api string) bool { _, ok := d.Drivers[api]; return ok }

// ---- sessions --------------------------------------------------------------

func (d *Daemon) metaPath(id string) string {
	return filepath.Join(d.Paths.Sessions(), id, "meta.json")
}

func (d *Daemon) readMeta(id string) (Meta, error) {
	var m Meta
	b, err := os.ReadFile(d.metaPath(id))
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(b, &m)
}

func (d *Daemon) writeMeta(id string, m Meta) error {
	if err := os.MkdirAll(filepath.Dir(d.metaPath(id)), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	return os.WriteFile(d.metaPath(id), b, 0o600)
}

func (d *Daemon) agentConfig(id string, m Meta) (agent.Config, error) {
	model, err := d.Cat.Resolve(m.Provider, m.Model, d.haveDriver)
	if err != nil {
		return agent.Config{}, err
	}
	return agent.Config{
		Dir: d.Paths.Sessions(), Workdir: m.Workdir, Socket: d.Paths.Socket(),
		Model: model, Thinking: llm.Level(m.Thinking), Drivers: d.Drivers,
		Auth: func(ctx context.Context, provider string) (llm.Auth, error) {
			var env []string
			if p := d.Cat.Provider(provider); p != nil {
				env = p.Env
			}
			return d.Store.Resolve(ctx, provider, env)
		},
		Notes:    notes.Index(notes.Find(d.Paths.Home, m.Workdir)),
		NoTools:  m.Plain,
		NudgePct: d.Cfg.Context.NudgePct, StopPct: d.Cfg.Context.StopPct, MaxTokens: d.Cfg.Context.MaxTokens,
	}, nil
}

func (d *Daemon) get(id string) (*live, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if l := d.live[id]; l != nil {
		return l, nil
	}
	m, err := d.readMeta(id)
	if err != nil {
		return nil, fmt.Errorf("no such session %q", id)
	}
	cfg, err := d.agentConfig(id, m)
	if err != nil {
		return nil, err
	}
	s, err := agent.Open(cfg, id)
	if err != nil {
		return nil, err
	}
	l := &live{s: s, meta: m}
	d.live[id] = l
	go d.watch(id, l)
	return l, nil
}

func (l *live) info(id string) proto.SessionInfo {
	l.mu.Lock()
	defer l.mu.Unlock()
	mt := l.meta.LastMeter
	if l.s != nil {
		mt = l.s.Meter()
	}
	return proto.SessionInfo{
		ID: id, Name: l.meta.Name, Icon: l.meta.Icon, Workdir: l.meta.Workdir, Running: l.s != nil && l.s.Running(), Naming: l.naming,
		Pinned: l.meta.Pinned, Unseen: l.meta.Unseen,
		Updated: l.meta.Updated.Unix(), Provider: l.meta.Provider, Model: l.meta.Model, Thinking: l.meta.Thinking, Meter: mt,
	}
}

func newID() string {
	var b [2]byte
	rand.Read(b[:])
	return agent.NewID() + "-" + hex.EncodeToString(b[:])
}

func (d *Daemon) newSession(p proto.NewParams) (proto.SessionInfo, error) {
	provider, model := p.Provider, p.Model
	if provider == "" || model == "" {
		var ok bool
		if provider, model, ok = strings.Cut(d.Cfg.Model, "/"); !ok {
			return proto.SessionInfo{}, errors.New("no model chosen: pick one with /model or set model in config.toml")
		}
	}
	if _, err := d.Cat.Resolve(provider, model, d.haveDriver); err != nil {
		return proto.SessionInfo{}, err
	}
	wd := p.Workdir
	if wd == "" {
		wd, _ = os.UserHomeDir()
	}
	m := Meta{Workdir: wd, Provider: provider, Model: model, Thinking: d.Cfg.Thinking, Created: time.Now(), Updated: time.Now(), Plain: p.Plain}
	id := newID()
	if err := d.writeMeta(id, m); err != nil {
		return proto.SessionInfo{}, err
	}
	l, err := d.get(id)
	if err != nil {
		return proto.SessionInfo{}, err
	}
	return l.info(id), nil
}

func (d *Daemon) list() []proto.SessionInfo {
	entries, _ := os.ReadDir(d.Paths.Sessions())
	var out []proto.SessionInfo
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		d.mu.Lock()
		l := d.live[e.Name()]
		d.mu.Unlock()
		if l == nil {
			m, err := d.readMeta(e.Name())
			if err != nil {
				continue
			}
			l = &live{meta: m}
		}
		if l.meta.Plain {
			continue
		}
		out = append(out, l.info(e.Name()))
	}
	proto.SortSessions(out)
	return out
}

// seen clears the unread flag on a finished session without opening it.
func (d *Daemon) seen(id string) error {
	d.mu.Lock()
	l := d.live[id]
	if l == nil {
		m, err := d.readMeta(id)
		if err != nil {
			d.mu.Unlock()
			return fmt.Errorf("no such session %q", id)
		}
		if !m.Unseen {
			d.mu.Unlock()
			return nil
		}
		m.Unseen = false
		err = d.writeMeta(id, m)
		d.mu.Unlock()
		if err == nil {
			d.broadcast((&live{meta: m}).info(id))
		}
		return err
	}
	d.mu.Unlock()
	l.mu.Lock()
	if !l.meta.Unseen {
		l.mu.Unlock()
		return nil
	}
	l.meta.Unseen = false
	m := l.meta
	l.mu.Unlock()
	if err := d.writeMeta(id, m); err != nil {
		return err
	}
	d.broadcast(l.info(id))
	return nil
}

// pin changes a session's pin without opening it: a session that is not
// loaded has only its meta.json touched.
func (d *Daemon) pin(id string, pinned bool) error {
	d.mu.Lock()
	l := d.live[id]
	if l == nil {
		m, err := d.readMeta(id)
		if err != nil {
			d.mu.Unlock()
			return fmt.Errorf("no such session %q", id)
		}
		m.Pinned = pinned
		err = d.writeMeta(id, m)
		d.mu.Unlock()
		if err == nil {
			d.broadcast((&live{meta: m}).info(id))
		}
		return err
	}
	d.mu.Unlock()
	l.mu.Lock()
	l.meta.Pinned = pinned
	m := l.meta
	l.mu.Unlock()
	if err := d.writeMeta(id, m); err != nil {
		return err
	}
	d.broadcast(l.info(id))
	return nil
}

// watch tells everyone when a session starts a turn, and when it goes idle
// saves its state and names it.
func (d *Daemon) watch(id string, l *live) {
	ch, unsub := l.s.Subscribe()
	defer unsub()
	l.mu.Lock()
	plain := l.meta.Plain // nobody lists it, so nobody hears about it either
	l.mu.Unlock()
	for ev := range ch {
		if ev.Type == "user" { // a new turn is activity: the session moves up
			l.mu.Lock()
			l.meta.Updated = time.Now()
			l.meta.Unseen = false
			m := l.meta
			l.mu.Unlock()
			d.writeMeta(id, m)
			if !plain {
				d.broadcast(l.info(id))
			}
		}
		if ev.Type != "idle" {
			continue
		}
		l.mu.Lock()
		l.meta.Updated = time.Now()
		l.meta.LastMeter = l.s.Meter()
		if !plain {
			l.meta.Unseen = true
		}
		needName := l.meta.Name == ""
		m := l.meta
		l.mu.Unlock()
		d.writeMeta(id, m)
		if plain {
			continue
		}
		d.broadcast(l.info(id))
		if needName {
			go d.autoName(id, l)
		}
	}
}

func (d *Daemon) broadcast(info proto.SessionInfo) {
	d.mu.Lock()
	peers := make([]*rpc.Peer, 0, len(d.peers))
	for p := range d.peers {
		peers = append(peers, p)
	}
	d.mu.Unlock()
	for _, p := range peers {
		p.Notify(proto.NChanged, info)
	}
}

func (d *Daemon) setName(id string, l *live, name, icon string) {
	l.mu.Lock()
	l.meta.Name, l.meta.Icon = name, icon
	m := l.meta
	l.mu.Unlock()
	d.writeMeta(id, m)
	d.broadcast(l.info(id))
}

// ---- RPC ---------------------------------------------------------------------

type attachment struct {
	mu    sync.Mutex
	gen   int // counts subscriptions, so an old one can tell it was replaced
	unsub func()
}

func (a *attachment) stop() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.unsub != nil {
		a.gen++
		a.unsub()
		a.unsub = nil
	}
}

func (d *Daemon) OnClose(p *rpc.Peer) {
	d.mu.Lock()
	delete(d.peers, p)
	d.mu.Unlock()
	if a, ok := p.Data.(*attachment); ok {
		a.stop()
	}
}

func decode[T any](raw json.RawMessage) (T, error) {
	var v T
	if len(raw) == 0 {
		return v, nil
	}
	return v, json.Unmarshal(raw, &v)
}

func (d *Daemon) Handle(p *rpc.Peer, method string, raw json.RawMessage) (any, error) {
	d.mu.Lock()
	if !d.peers[p] {
		d.peers[p] = true
		p.Data = &attachment{}
	}
	d.mu.Unlock()
	att := p.Data.(*attachment)

	switch method {
	case proto.MPing:
		busy := false
		d.mu.Lock()
		for _, l := range d.live {
			busy = busy || l.s.Running()
		}
		d.mu.Unlock()
		return proto.PingResult{Build: d.Build, Busy: busy}, nil

	case proto.MConfig: // read again: clients change it while afkd runs
		return config.Load(d.Paths)

	case proto.MConfigSet:
		a, err := decode[proto.ConfigSetParams](raw)
		if err != nil {
			return nil, err
		}
		switch a.Key {
		case "theme", "model", "thinking":
			return nil, config.Set(d.Paths, a.Key, a.Value)
		}
		return nil, fmt.Errorf("cannot set %q", a.Key)

	case proto.MPhoneGet:
		return d.Phone.State(), nil

	case proto.MPhoneSet:
		a, err := decode[proto.PhoneSetParams](raw)
		if err != nil {
			return nil, err
		}
		return d.Phone.Set(a.On)

	case proto.MSessionList:
		return d.list(), nil

	case proto.MSessionNew:
		a, err := decode[proto.NewParams](raw)
		if err != nil {
			return nil, err
		}
		return d.newSession(a)

	case proto.MSessionAttach:
		a, err := decode[proto.IDParams](raw)
		if err != nil {
			return nil, err
		}
		l, err := d.get(a.ID)
		if err != nil {
			return nil, err
		}
		att.stop()
		ch, unsub := l.s.Subscribe()
		att.mu.Lock()
		att.gen++
		gen := att.gen
		att.unsub = unsub
		att.mu.Unlock()
		go func() {
			for ev := range ch {
				p.Notify(proto.NEvent, proto.EventNote{Session: a.ID, Event: ev})
			}
			att.mu.Lock()
			dropped := att.gen == gen
			att.mu.Unlock()
			if dropped { // we were too slow; the client must reload the session
				p.Notify(proto.NEvent, proto.EventNote{Session: a.ID, Event: agent.Event{Type: "resync"}})
			}
		}()
		return proto.AttachResult{Info: l.info(a.ID), Messages: l.s.Messages()}, nil

	case proto.MSessionDetach:
		att.stop()
		return nil, nil

	case proto.MSend:
		a, err := decode[proto.SendParams](raw)
		if err != nil {
			return nil, err
		}
		l, err := d.get(a.ID)
		if err != nil {
			return nil, err
		}
		return nil, l.s.Send(a.Text, a.Files...)

	case proto.MFilePut:
		a, err := decode[proto.FilePutParams](raw)
		if err != nil {
			return nil, err
		}
		return d.filePut(a)

	case proto.MImage:
		a, err := decode[proto.ImageParams](raw)
		if err != nil {
			return nil, err
		}
		return d.image(a)

	case proto.MInterrupt:
		a, _ := decode[proto.IDParams](raw)
		if l, err := d.get(a.ID); err == nil {
			l.s.Interrupt()
		}
		return nil, nil

	case proto.MCompact:
		a, err := decode[proto.CompactParams](raw)
		if err != nil {
			return nil, err
		}
		l, err := d.get(a.ID)
		if err != nil {
			return nil, err
		}
		return nil, l.s.RequestCompact(a.Summary, a.Keep)

	case proto.MRename:
		a, err := decode[proto.RenameParams](raw)
		if err != nil {
			return nil, err
		}
		l, err := d.get(a.ID)
		if err != nil {
			return nil, err
		}
		d.setName(a.ID, l, a.Name, a.Icon)
		return nil, nil

	case proto.MPin:
		a, err := decode[proto.PinParams](raw)
		if err != nil {
			return nil, err
		}
		return nil, d.pin(a.ID, a.Pinned)

	case proto.MSeen:
		a, err := decode[proto.IDParams](raw)
		if err != nil {
			return nil, err
		}
		return nil, d.seen(a.ID)

	case proto.MRegen:
		a, err := decode[proto.IDParams](raw)
		if err != nil {
			return nil, err
		}
		l, err := d.get(a.ID)
		if err != nil {
			return nil, err
		}
		go d.autoName(a.ID, l)
		return nil, nil

	case proto.MSetModel:
		a, err := decode[proto.ModelParams](raw)
		if err != nil {
			return nil, err
		}
		l, err := d.get(a.ID)
		if err != nil {
			return nil, err
		}
		model, err := d.Cat.Resolve(a.Provider, a.Model, d.haveDriver)
		if err != nil {
			return nil, err
		}
		l.s.SetModel(model)
		l.mu.Lock()
		l.meta.Provider, l.meta.Model = a.Provider, a.Model
		m := l.meta
		l.mu.Unlock()
		d.writeMeta(a.ID, m)
		return nil, nil

	case proto.MSetThinking:
		a, err := decode[proto.ThinkingParams](raw)
		if err != nil {
			return nil, err
		}
		l, err := d.get(a.ID)
		if err != nil {
			return nil, err
		}
		l.s.SetThinking(llm.Level(a.Level))
		l.mu.Lock()
		l.meta.Thinking = a.Level
		m := l.meta
		l.mu.Unlock()
		d.writeMeta(a.ID, m)
		return nil, nil

	case proto.MModels:
		return d.modelsWithAuth(), nil

	case proto.MAuthList:
		return d.authProviders(), nil

	case proto.MUsage:
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return usage.Fetch(ctx, d.Store, d.Cat), nil

	case proto.MAuthSet:
		a, err := decode[proto.AuthSetParams](raw)
		if err != nil {
			return nil, err
		}
		if d.Cat.Provider(a.Provider) == nil || strings.TrimSpace(a.Key) == "" {
			return nil, errors.New("unknown provider or empty key")
		}
		return nil, d.Store.Set(a.Provider, auth.Credential{Type: "api_key", Key: strings.TrimSpace(a.Key)})

	case proto.MOAuthStart, proto.MOAuthCancel:
		return d.handleOAuth(method, raw)

	case proto.MAuthDelete:
		a, _ := decode[proto.ProviderParams](raw)
		return nil, d.Store.Delete(a.Provider)
	}
	return nil, fmt.Errorf("unknown method %q", method)
}

// popular is the short list shown first when logging in.
var popular = []string{"anthropic", "openai", "google", "openrouter", "deepseek", "xai", "groq", "mistral",
	"moonshotai", "zai", "togetherai", "fireworks-ai", "cerebras", "nvidia", "github-copilot"}

func (d *Daemon) authProviders() []proto.AuthProvider {
	stored, _ := d.Store.All()
	isPop := map[string]bool{}
	for _, id := range popular {
		isPop[id] = true
	}
	var out []proto.AuthProvider
	for _, p := range d.Cat.Providers() {
		if p.Account || len(d.Cat.Usable(p.ID, d.haveDriver)) == 0 {
			continue // account providers sign in under ACCOUNT, not API
		}
		_, st := stored[p.ID]
		has := d.Store.Has(p.ID, p.Env)
		if !isPop[p.ID] && !has {
			continue // the long tail appears once a key exists
		}
		out = append(out, proto.AuthProvider{ID: p.ID, Name: p.Name, Env: p.Env, Has: has, Stored: st, Popular: isPop[p.ID]})
	}
	for _, a := range oauth.All() {
		c, ok := stored[a.Key]
		signed := ok && c.Type == "oauth"
		out = append(out, proto.AuthProvider{ID: a.ID, Name: a.Name, Has: signed, Stored: signed, Account: true})
	}
	return out
}

func (d *Daemon) modelsWithAuth() []proto.ProviderModels {
	var out []proto.ProviderModels
	for _, p := range d.Cat.Providers() {
		if !d.Store.Has(p.ID, p.Env) {
			continue
		}
		pm := proto.ProviderModels{ID: p.ID, Name: p.Name}
		for _, e := range d.Cat.Usable(p.ID, d.haveDriver) {
			if catalog.Outdated(p.ID, e.ID) {
				continue
			}
			pm.Models = append(pm.Models, proto.ModelInfo{ID: e.ID, Name: e.Name, Window: e.Window, Reasoning: e.Reasoning, Efforts: e.Efforts, Price: e.Price})
		}
		if len(pm.Models) > 0 {
			out = append(out, pm)
		}
	}
	return out
}
