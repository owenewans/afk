// Package auth stores credentials in ~/.afk/auth.json (mode 0600) and turns
// them into request authentication. API keys come from the file or from the
// provider's environment variable; subscription (OAuth) credentials live in
// the same file and are handled by the login packages.
package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/owenewans/afk/internal/llm"
)

type Credential struct {
	Type    string            `json:"type"` // api_key | oauth
	Key     string            `json:"key,omitempty"`
	Access  string            `json:"access,omitempty"`
	Refresh string            `json:"refresh,omitempty"`
	Expires time.Time         `json:"expires,omitempty"`
	Extra   map[string]string `json:"extra,omitempty"`
}

type Store struct {
	path string
	mu   sync.Mutex
}

func NewStore(path string) *Store { return &Store{path: path} }

// modify runs fn on the file contents under an exclusive file lock, so two
// processes never refresh a rotating OAuth token at the same time.
func (s *Store) modify(fn func(map[string]Credential) (changed bool)) (map[string]Credential, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(s.path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)

	all := map[string]Credential{}
	b, err := os.ReadFile(s.path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if len(b) > 0 {
		if err := json.Unmarshal(b, &all); err != nil {
			return nil, fmt.Errorf("%s: %w", s.path, err)
		}
	}
	if fn(all) {
		out, _ := json.MarshalIndent(all, "", "  ")
		tmp := s.path + ".tmp"
		if err := os.WriteFile(tmp, out, 0o600); err != nil {
			return nil, err
		}
		if err := os.Rename(tmp, s.path); err != nil {
			return nil, err
		}
	}
	return all, nil
}

func (s *Store) All() (map[string]Credential, error) {
	return s.modify(func(map[string]Credential) bool { return false })
}

func (s *Store) Get(provider string) (Credential, bool) {
	all, err := s.All()
	if err != nil {
		return Credential{}, false
	}
	c, ok := all[provider]
	return c, ok
}

func (s *Store) Set(provider string, c Credential) error {
	_, err := s.modify(func(m map[string]Credential) bool { m[provider] = c; return true })
	return err
}

func (s *Store) Delete(provider string) error {
	_, err := s.modify(func(m map[string]Credential) bool { delete(m, provider); return true })
	return err
}

// Update atomically changes one credential (used to store a refreshed token).
func (s *Store) Update(provider string, fn func(Credential) (Credential, error)) (Credential, error) {
	var out Credential
	var ferr error
	_, err := s.modify(func(m map[string]Credential) bool {
		out, ferr = fn(m[provider])
		if ferr != nil {
			return false
		}
		m[provider] = out
		return true
	})
	if err != nil {
		return out, err
	}
	return out, ferr
}

// Refresher renews an expired OAuth credential. The login packages register
// one per provider (auth cannot import them: they import auth).
type Refresher func(ctx context.Context, c Credential) (Credential, error)

var (
	refMu      sync.Mutex
	refreshers = map[string]Refresher{}
)

func RegisterRefresher(provider string, fn Refresher) {
	refMu.Lock()
	refreshers[provider] = fn
	refMu.Unlock()
}

// expiring reports whether an OAuth credential needs renewing now.
func expiring(c Credential) bool {
	return c.Type == "oauth" && !c.Expires.IsZero() && time.Until(c.Expires) < time.Minute
}

// Resolve finds authentication for a provider: a stored credential first,
// then the provider's environment variables. Expired OAuth tokens are
// refreshed (under the file lock) when a refresher is registered.
func (s *Store) Resolve(provider string, env []string) (llm.Auth, error) {
	return s.ResolveCtx(context.Background(), provider, env)
}

func (s *Store) ResolveCtx(ctx context.Context, provider string, env []string) (llm.Auth, error) {
	if c, ok := s.Get(provider); ok {
		switch c.Type {
		case "api_key":
			return llm.Auth{APIKey: c.Key}, nil
		case "oauth":
			refMu.Lock()
			rf := refreshers[provider]
			refMu.Unlock()
			if expiring(c) && rf != nil {
				// Re-check inside the lock: another process may have refreshed already.
				nc, err := s.Update(provider, func(cur Credential) (Credential, error) {
					if !expiring(cur) {
						return cur, nil
					}
					return rf(ctx, cur)
				})
				if err != nil {
					return llm.Auth{}, fmt.Errorf("refresh %s login: %w (sign in again with /login)", provider, err)
				}
				c = nc
			}
			a := llm.Auth{Bearer: c.Access}
			if id := c.Extra["account_id"]; id != "" && provider == "openai-codex" {
				a.Header = map[string]string{"chatgpt-account-id": id}
			}
			return a, nil
		}
	}
	for _, name := range env {
		if v := os.Getenv(name); v != "" {
			return llm.Auth{APIKey: v}, nil
		}
	}
	return llm.Auth{}, fmt.Errorf("no credentials for %s: run /login or set %v", provider, env)
}

// Has reports whether a credential exists (without refreshing anything).
func (s *Store) Has(provider string, env []string) bool {
	if c, ok := s.Get(provider); ok && (c.Key != "" || c.Access != "") {
		return true
	}
	for _, name := range env {
		if os.Getenv(name) != "" {
			return true
		}
	}
	return false
}
