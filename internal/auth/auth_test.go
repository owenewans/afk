package auth

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestStoredKeyBeatsEnvAndFilesArePrivate(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "sub", "auth.json"))
	t.Setenv("P_KEY", "from-env")

	a, err := s.Resolve(context.Background(), "p", []string{"P_KEY"})
	if err != nil || a.APIKey != "from-env" {
		t.Fatalf("env fallback: %+v %v", a, err)
	}
	if err := s.Set("p", Credential{Type: "api_key", Key: "stored"}); err != nil {
		t.Fatal(err)
	}
	if a, _ := s.Resolve(context.Background(), "p", []string{"P_KEY"}); a.APIKey != "stored" {
		t.Fatalf("a stored key must win: %+v", a)
	}
	st, err := os.Stat(s.path)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("auth.json must be 0600: %v %v", st, err)
	}
	if err := s.Delete("p"); err != nil {
		t.Fatal(err)
	}
	if a, _ := s.Resolve(context.Background(), "p", []string{"P_KEY"}); a.APIKey != "from-env" {
		t.Fatal("after delete the env var applies again")
	}
	if _, err := s.Resolve(context.Background(), "q", []string{"NOPE_KEY"}); err == nil || s.Has("q", []string{"NOPE_KEY"}) {
		t.Fatal("no credentials must be an error")
	}
}

func TestOAuthCredentialBecomesBearer(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "auth.json"))
	s.Set("anthropic", Credential{Type: "oauth", Access: "tok", Refresh: "r"})
	if a, _ := s.Resolve(context.Background(), "anthropic", nil); a.Bearer != "tok" || a.APIKey != "" {
		t.Fatalf("auth = %+v", a)
	}
}

// Updates from many goroutines must not lose each other (the file lock path).
func TestConcurrentUpdatesDoNotLoseWrites(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "auth.json"))
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.Update("p"+fmt.Sprint(i), func(c Credential) (Credential, error) { return Credential{Type: "api_key", Key: "k"}, nil })
		}()
	}
	wg.Wait()
	all, err := s.All()
	if err != nil || len(all) != 20 {
		t.Fatalf("got %d credentials, err %v", len(all), err)
	}
}

func TestCodexLoginCarriesAccountHeader(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "auth.json"))
	s.Set("openai-codex", Credential{Type: "oauth", Access: "tok", Extra: map[string]string{"account_id": "acc_1"}})
	a, err := s.Resolve(context.Background(), "openai-codex", nil)
	if err != nil || a.Bearer != "tok" || a.Header["chatgpt-account-id"] != "acc_1" {
		t.Fatalf("auth = %+v %v", a, err)
	}
}
