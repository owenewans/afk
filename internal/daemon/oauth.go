package daemon

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/owenewans/afk/internal/oauth"
	"github.com/owenewans/afk/internal/proto"
)

// oauthFlows holds the subscription sign-ins in progress, one per login id.
type oauthFlows struct {
	mu sync.Mutex
	m  map[string]context.CancelFunc
}

func (d *Daemon) handleOAuth(method string, raw json.RawMessage) (any, error) {
	a, err := decode[proto.ProviderParams](raw)
	if err != nil {
		return nil, err
	}
	f := &d.oauth
	f.mu.Lock()
	if f.m == nil {
		f.m = map[string]context.CancelFunc{}
	}
	if cancel := f.m[a.Provider]; cancel != nil {
		cancel()
		delete(f.m, a.Provider)
	}
	f.mu.Unlock()
	if method == proto.MOAuthCancel {
		return nil, nil
	}

	prov, ok := oauth.Get(a.Provider)
	if !ok {
		return nil, fmt.Errorf("no account sign-in for %q", a.Provider)
	}
	ctx, cancel := context.WithCancel(context.Background())
	flow, err := prov.Start(ctx)
	if err != nil {
		cancel()
		return nil, err
	}
	f.mu.Lock()
	f.m[a.Provider] = cancel
	f.mu.Unlock()

	go func() {
		defer cancel()
		cred, err := flow.Wait(ctx)
		if ctx.Err() != nil {
			flow.Cancel()
			return // cancelled or replaced: stay silent
		}
		if err == nil {
			err = d.Store.Set(prov.Key, cred)
		}
		done := proto.OAuthDone{Provider: a.Provider}
		if err != nil {
			done.Error = err.Error()
		}
		f.mu.Lock()
		delete(f.m, a.Provider)
		f.mu.Unlock()
		d.notifyAll(proto.NOAuth, done)
	}()
	return proto.OAuthStartResult{URL: flow.URL, Code: flow.Code}, nil
}

func (d *Daemon) notifyAll(method string, v any) {
	d.mu.Lock()
	peers := make([]interface{ Notify(string, any) error }, 0, len(d.peers))
	for p := range d.peers {
		peers = append(peers, p)
	}
	d.mu.Unlock()
	for _, p := range peers {
		p.Notify(method, v)
	}
}
