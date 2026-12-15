// Package oauth signs in with a vendor subscription (Claude, ChatGPT/Codex,
// Antigravity, Copilot) and keeps the tokens fresh. It is deliberately apart
// from the API-key path: every flow here uses the vendor's own client
// identity, which the user must confirm in the UI first.
package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/owenewans/afk/internal/auth"
)

// Provider is one subscription login. ID is the login id used by the UI,
// Key the name the credential is stored under in auth.json.
type Provider struct {
	ID, Key, Name string
	Start         func(ctx context.Context) (*Flow, error)
	Refresh       auth.Refresher
}

// Flow is a login in progress. Show URL (and Code for device flows) to the
// user, then call Wait.
type Flow struct {
	URL, Code string
	wait      func(ctx context.Context) (auth.Credential, error)
	cancel    func()
}

func (f *Flow) Wait(ctx context.Context) (auth.Credential, error) { return f.wait(ctx) }

func (f *Flow) Cancel() {
	if f.cancel != nil {
		f.cancel()
	}
}

var providers = map[string]*Provider{}

func register(p *Provider) {
	providers[p.ID] = p
	auth.RegisterRefresher(p.Key, p.Refresh)
}

// Get returns the provider for a login id ("anthropic", "openai",
// "antigravity", "copilot").
func Get(id string) (*Provider, bool) { p, ok := providers[id]; return p, ok }

// HTTP is the client used for every request (tests may replace it).
var HTTP = &http.Client{Timeout: 30 * time.Second}

// Overridable endpoints (tests point them at fake servers).
var (
	ClaudeAuthURL  = "https://claude.ai/oauth/authorize"
	ClaudeTokenURL = "https://platform.claude.com/v1/oauth/token"
	ClaudePort     = 54545

	CodexAuthURL  = "https://auth.openai.com/oauth/authorize"
	CodexTokenURL = "https://auth.openai.com/oauth/token"
	CodexPort     = 1455

	GoogleAuthURL   = "https://accounts.google.com/o/oauth2/v2/auth"
	GoogleTokenURL  = "https://oauth2.googleapis.com/token"
	CloudCodeURL    = "https://daily-cloudcode-pa.googleapis.com" // DailyAPIEndpoint
	AntigravityPort = 51121

	GitHubURL    = "https://github.com"
	GitHubAPIURL = "https://api.github.com"
)

type pkce struct{ verifier, challenge string }

func newPKCE() pkce {
	v := randomString(48)
	sum := sha256.Sum256([]byte(v))
	return pkce{v, base64.RawURLEncoding.EncodeToString(sum[:])}
}

func randomString(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)[:n]
}

// callback listens on 127.0.0.1:port for the browser redirect and delivers
// the authorization code.
type callback struct {
	srv   *http.Server
	ln    net.Listener
	state string
	res   chan callbackResult
}

type callbackResult struct {
	code string
	err  error
}

func listenCallback(port int, path, state string) (*callback, string, error) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, "", fmt.Errorf("callback port %d: %w", port, err)
	}
	cb := &callback{ln: ln, state: state, res: make(chan callbackResult, 1)}
	mux := http.NewServeMux()
	mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		var res callbackResult
		switch {
		case q.Get("error") != "":
			res.err = fmt.Errorf("sign-in refused: %s", q.Get("error"))
		case q.Get("state") != state:
			res.err = errors.New("sign-in state mismatch")
		case q.Get("code") == "":
			res.err = errors.New("no code in callback")
		default:
			res.code = q.Get("code")
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if res.err != nil {
			w.WriteHeader(400)
			io.WriteString(w, "Sign-in failed. You can close this tab.")
		} else {
			io.WriteString(w, "Signed in. You can close this tab.")
		}
		select {
		case cb.res <- res:
		default:
		}
	})
	cb.srv = &http.Server{Handler: mux}
	go cb.srv.Serve(ln)
	return cb, fmt.Sprintf("http://localhost:%d%s", ln.Addr().(*net.TCPAddr).Port, path), nil
}

// close lets the in-flight reply reach the browser before the port is freed.
func (c *callback) close() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if c.srv.Shutdown(ctx) != nil {
			c.srv.Close()
		}
	}()
}

func (c *callback) wait(ctx context.Context) (string, error) {
	defer c.close()
	select {
	case r := <-c.res:
		return r.code, r.err
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(10 * time.Minute):
		return "", errors.New("sign-in timed out")
	}
}

type tokenResp struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	IDToken string `json:"id_token"`
	Expires int    `json:"expires_in"`
	Error   any    `json:"error"`
	Desc    string `json:"error_description"`
}

func (t tokenResp) credential() auth.Credential {
	c := auth.Credential{Type: "oauth", Access: t.Access, Refresh: t.Refresh}
	if t.Expires > 0 {
		c.Expires = time.Now().Add(time.Duration(t.Expires) * time.Second)
	}
	return c
}

// do sends a request and decodes a JSON reply, turning non-2xx into errors.
func do(ctx context.Context, req *http.Request, out any) error {
	req = req.WithContext(ctx)
	resp, err := HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s: HTTP %d: %s", req.URL.Host, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(b, out)
}

func postForm(ctx context.Context, u string, v url.Values, out any) error {
	return postFormUA(ctx, "", u, v, out)
}

func postFormUA(ctx context.Context, ua, u string, v url.Values, out any) error {
	req, _ := http.NewRequest("POST", u, strings.NewReader(v.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if ua != "" {
		req.Header.Set("User-Agent", ua)
	}
	return do(ctx, req, out)
}

func postJSON(ctx context.Context, u, ua string, body any, out any) error {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", u, strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/plain, */*") // applyClaudeOAuthAxiosHeaders
	if ua != "" {
		req.Header.Set("User-Agent", ua)
	}
	return do(ctx, req, out)
}

// keepRefresh carries over fields a refresh response may omit.
func keepRefresh(nc, old auth.Credential) auth.Credential {
	if nc.Refresh == "" {
		nc.Refresh = old.Refresh
	}
	if nc.Extra == nil {
		nc.Extra = old.Extra
	}
	return nc
}

func newJSONRequest(u, bearer string, body any) (*http.Request, error) {
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest("POST", u, strings.NewReader(string(b)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+bearer)
	return req, nil
}
