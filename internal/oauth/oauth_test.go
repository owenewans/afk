package oauth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/owenewans/afk/internal/auth"
)

func tokenServer(t *testing.T, h http.HandlerFunc) *httptest.Server {
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return s
}

// finish plays the browser: opens the callback with the code and the state.
func finish(t *testing.T, authURL string) {
	t.Helper()
	u, _ := url.Parse(authURL)
	q := u.Query()
	cb, _ := url.Parse(q.Get("redirect_uri"))
	cb.RawQuery = url.Values{"code": {"the-code"}, "state": {q.Get("state")}}.Encode()
	resp, err := http.Get(cb.String())
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}

func run(t *testing.T, id string) (*Flow, auth.Credential) {
	t.Helper()
	p, _ := Get(id)
	f, err := p.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if p.ID == "copilot" {
		cred, err := f.Wait(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return f, cred
	}
	done := make(chan auth.Credential, 1)
	go func() {
		c, err := f.Wait(context.Background())
		if err != nil {
			t.Error(err)
		}
		done <- c
	}()
	finish(t, f.URL)
	select {
	case c := <-done:
		return f, c
	case <-time.After(5 * time.Second):
		t.Fatal("login did not finish")
	}
	return nil, auth.Credential{}
}

func TestClaudeLoginAndRefresh(t *testing.T) {
	var bodies []map[string]string
	srv := tokenServer(t, func(w http.ResponseWriter, r *http.Request) {
		var b map[string]string
		json.NewDecoder(r.Body).Decode(&b)
		bodies = append(bodies, b)
		w.Write([]byte(`{"access_token":"A1","refresh_token":"R1","expires_in":3600}`))
	})
	ClaudeTokenURL, ClaudePort = srv.URL, 0
	f, c := run(t, "anthropic")
	if !strings.Contains(f.URL, "code_challenge_method=S256") || !strings.Contains(f.URL, "9d1c250a") {
		t.Fatalf("auth url: %s", f.URL)
	}
	if c.Access != "A1" || c.Refresh != "R1" || time.Until(c.Expires) < 59*time.Minute {
		t.Fatalf("cred %+v", c)
	}
	b := bodies[0]
	if b["grant_type"] != "authorization_code" || b["code"] != "the-code" || b["code_verifier"] == "" {
		t.Fatalf("exchange body %v", b)
	}
	p, _ := Get("anthropic")
	nc, err := p.Refresh(context.Background(), auth.Credential{Type: "oauth", Refresh: "R1"})
	if err != nil || nc.Access != "A1" || bodies[1]["grant_type"] != "refresh_token" || bodies[1]["refresh_token"] != "R1" {
		t.Fatalf("refresh: %+v %v %v", nc, err, bodies)
	}
}

func TestStateMismatchRejected(t *testing.T) {
	ClaudePort = 0
	p, _ := Get("anthropic")
	f, err := p.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(f.URL)
	cb := u.Query().Get("redirect_uri") + "?code=x&state=wrong"
	errc := make(chan error, 1)
	go func() { _, err := f.Wait(context.Background()); errc <- err }()
	resp, _ := http.Get(cb)
	resp.Body.Close()
	if err := <-errc; err == nil || !strings.Contains(err.Error(), "state") {
		t.Fatalf("err = %v", err)
	}
}

func TestCodexLoginKeepsAccountID(t *testing.T) {
	claims, _ := json.Marshal(map[string]any{"https://api.openai.com/auth": map[string]string{"chatgpt_account_id": "acc-42"}})
	idt := "h." + base64.RawURLEncoding.EncodeToString(claims) + ".s"
	srv := tokenServer(t, func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("grant_type") != "authorization_code" || r.Form.Get("code_verifier") == "" {
			w.WriteHeader(400)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"access_token": "CA", "refresh_token": "CR", "id_token": idt, "expires_in": 600})
	})
	CodexTokenURL, CodexPort = srv.URL, 0
	_, c := run(t, "openai")
	if c.Access != "CA" || c.Extra["account_id"] != "acc-42" {
		t.Fatalf("cred %+v", c)
	}
}

func TestAntigravityLoginFindsProject(t *testing.T) {
	tok := tokenServer(t, func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("client_secret") == "" || (r.Form.Get("grant_type") == "authorization_code" && r.Form.Get("code") != "the-code") {
			w.WriteHeader(400)
			return
		}
		w.Write([]byte(`{"access_token":"GA","refresh_token":"GR","expires_in":3600}`))
	})
	cc := tokenServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1internal:loadCodeAssist" || r.Header.Get("Authorization") != "Bearer GA" {
			w.WriteHeader(401)
			return
		}
		w.Write([]byte(`{"cloudaicompanionProject":"proj-7"}`))
	})
	GoogleTokenURL, CloudCodeURL, AntigravityPort = tok.URL, cc.URL, 0
	_, c := run(t, "antigravity")
	if c.Access != "GA" || c.Refresh != "GR" || c.Extra["project"] != "proj-7" {
		t.Fatalf("cred %+v", c)
	}
	p, _ := Get("antigravity")
	nc, err := p.Refresh(context.Background(), c)
	if err != nil || nc.Extra["project"] != "proj-7" || nc.Refresh != "GR" {
		t.Fatalf("refresh %+v %v", nc, err)
	}
}

func TestCopilotDeviceFlow(t *testing.T) {
	var polls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/login/device/code", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"device_code":"dc","user_code":"ABCD-1234","verification_uri":"https://github.com/login/device","expires_in":60,"interval":0}`))
	})
	mux.HandleFunc("/login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		if polls.Add(1) < 2 {
			w.Write([]byte(`{"error":"authorization_pending"}`))
			return
		}
		w.Write([]byte(`{"access_token":"gho_x"}`))
	})
	mux.HandleFunc("/copilot_internal/v2/token", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer gho_x" || !strings.HasPrefix(r.Header.Get("User-Agent"), "copilot/") {
			w.WriteHeader(401)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"token": "cop", "expires_at": time.Now().Add(25 * time.Minute).Unix(),
			"endpoints": map[string]string{"api": "https://api.individual.githubcopilot.com"}})
	})
	s := tokenServer(t, mux.ServeHTTP)
	GitHubURL, GitHubAPIURL, pollMin = s.URL, s.URL, 0
	p, _ := Get("copilot")
	f, err := p.Start(context.Background())
	if err != nil || f.Code != "ABCD-1234" || !strings.Contains(f.URL, "github.com/login/device") {
		t.Fatalf("start %+v %v", f, err)
	}
	c, err := f.Wait(context.Background())
	if err != nil || c.Access != "cop" || c.Refresh != "gho_x" || c.Extra["api"] == "" {
		t.Fatalf("cred %+v %v", c, err)
	}
	if polls.Load() != 2 {
		t.Fatalf("polls = %d", polls.Load())
	}
}

// An expired stored token is refreshed through the registry, once, and saved.
func TestResolveRefreshesExpiredToken(t *testing.T) {
	var n atomic.Int32
	srv := tokenServer(t, func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		w.Write([]byte(`{"access_token":"NEW","refresh_token":"R2","expires_in":3600}`))
	})
	ClaudeTokenURL = srv.URL
	s := auth.NewStore(filepath.Join(t.TempDir(), "auth.json"))
	s.Set("anthropic", auth.Credential{Type: "oauth", Access: "OLD", Refresh: "R1", Expires: time.Now().Add(-time.Minute)})
	for i := 0; i < 2; i++ {
		a, err := s.Resolve(context.Background(), "anthropic", nil)
		if err != nil || a.Bearer != "NEW" {
			t.Fatalf("resolve %d: %+v %v", i, a, err)
		}
	}
	if n.Load() != 1 {
		t.Fatalf("token endpoint hit %d times, want 1", n.Load())
	}
	if c, _ := s.Get("anthropic"); c.Refresh != "R2" {
		t.Fatalf("stored %+v", c)
	}
}

// An account with no project yet is onboarded with its default tier and the
// long-running operation is polled (auth.go: onboardUserAtBaseURL).
func TestAntigravityOnboardsAccountWithoutProject(t *testing.T) {
	var polls atomic.Int32
	var loadBody, onboardBody map[string]any
	var ua string
	mux := http.NewServeMux()
	mux.HandleFunc("/v1internal:loadCodeAssist", func(w http.ResponseWriter, r *http.Request) {
		ua = r.Header.Get("User-Agent")
		json.NewDecoder(r.Body).Decode(&loadBody)
		w.Write([]byte(`{"allowedTiers":[{"id":"legacy-tier"},{"id":"standard-tier","isDefault":true}]}`))
	})
	mux.HandleFunc("/v1internal:onboardUser", func(w http.ResponseWriter, r *http.Request) {
		json.NewDecoder(r.Body).Decode(&onboardBody)
		w.Write([]byte(`{"name":"operations/op-1","done":false}`))
	})
	mux.HandleFunc("/v1internal/operations/op-1", func(w http.ResponseWriter, r *http.Request) {
		if polls.Add(1) < 2 {
			w.Write([]byte(`{"name":"operations/op-1","done":false}`))
			return
		}
		w.Write([]byte(`{"done":true,"response":{"cloudaicompanionProject":{"id":"fresh-9"}}}`))
	})
	cc := httptest.NewServer(mux)
	defer cc.Close()
	old, oldEvery := CloudCodeURL, agPollEvery
	defer func() { CloudCodeURL, agPollEvery = old, oldEvery }()
	CloudCodeURL, agPollEvery = cc.URL, time.Millisecond

	id, err := agProject(context.Background(), "tok")
	if err != nil || id != "fresh-9" {
		t.Fatalf("project %q %v", id, err)
	}
	if loadBody["mode"] != "FULL_ELIGIBILITY_CHECK" || loadBody["metadata"].(map[string]any)["ideType"] != "ANTIGRAVITY" ||
		!strings.HasPrefix(ua, "antigravity/hub/") {
		t.Fatalf("loadCodeAssist body %+v ua %q", loadBody, ua)
	}
	if onboardBody["tierId"] != "standard-tier" {
		t.Fatalf("onboard body %+v", onboardBody)
	}
}
