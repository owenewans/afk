package oauth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/owenewans/afk/internal/auth"
	"github.com/owenewans/afk/internal/llm"
)

// Constants from CLIProxyAPI internal/auth/copilot/client.go: clientID,
// scope "read:user", defaultAPI, TrustedAPI, Token.API; the token exchange
// goes through RequestJSON/setJSONHeaders (Bearer auth, CLI user agent).
const copilotClientID = "Iv1.b507a08c87ecfe98"

// pollMin is the shortest device-flow polling interval (tests set it to 0).
var pollMin = time.Second

func init() {
	register(&Provider{ID: "copilot", Key: "github-copilot", Name: "GitHub Copilot", Start: copilotStart, Refresh: copilotRefresh})
}

type deviceCode struct {
	DeviceCode string `json:"device_code"`
	UserCode   string `json:"user_code"`
	URI        string `json:"verification_uri"`
	ExpiresIn  int    `json:"expires_in"`
	Interval   int    `json:"interval"`
}

func copilotStart(ctx context.Context) (*Flow, error) {
	var dc deviceCode
	if err := postFormUA(ctx, llm.CopilotUserAgent(), GitHubURL+"/login/device/code", url.Values{"client_id": {copilotClientID}, "scope": {"read:user"}}, &dc); err != nil {
		return nil, err
	}
	if dc.DeviceCode == "" || dc.UserCode == "" {
		return nil, errors.New("copilot: invalid device authorization reply")
	}
	if dc.ExpiresIn <= 0 {
		dc.ExpiresIn = 900
	}
	return &Flow{
		URL: dc.URI, Code: dc.UserCode,
		wait: func(ctx context.Context) (auth.Credential, error) {
			gh, err := pollDevice(ctx, dc)
			if err != nil {
				return auth.Credential{}, err
			}
			return copilotExchange(ctx, gh)
		},
	}, nil
}

func pollDevice(ctx context.Context, dc deviceCode) (string, error) {
	wait := time.Duration(dc.Interval) * time.Second
	if wait < pollMin {
		wait = pollMin
	}
	deadline := time.Now().Add(time.Duration(dc.ExpiresIn) * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(wait):
		}
		var r struct {
			Token string `json:"access_token"`
			Error string `json:"error"`
		}
		err := postFormUA(ctx, llm.CopilotUserAgent(), GitHubURL+"/login/oauth/access_token", url.Values{
			"client_id": {copilotClientID}, "device_code": {dc.DeviceCode},
			"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"},
		}, &r)
		if err != nil {
			return "", err
		}
		switch {
		case r.Token != "":
			return r.Token, nil
		case r.Error == "authorization_pending":
		case r.Error == "slow_down":
			wait += 5 * time.Second
		case r.Error == "access_denied":
			return "", errors.New("copilot: sign-in denied")
		default:
			return "", fmt.Errorf("copilot: sign-in failed (%s)", r.Error)
		}
	}
	return "", errors.New("copilot: sign-in timed out")
}

// copilotExchange trades the long-lived GitHub token for a short-lived
// Copilot token. The GitHub token is kept as the refresh token.
func copilotExchange(ctx context.Context, gh string) (auth.Credential, error) {
	req, _ := http.NewRequest("GET", GitHubAPIURL+"/copilot_internal/v2/token", nil)
	req.Header.Set("Authorization", "Bearer "+gh)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", llm.CopilotUserAgent())
	var t struct {
		Token     string `json:"token"`
		ExpiresAt int64  `json:"expires_at"`
		Endpoints struct {
			API string `json:"api"`
		} `json:"endpoints"`
	}
	if err := do(ctx, req, &t); err != nil {
		return auth.Credential{}, err
	}
	if t.Token == "" {
		return auth.Credential{}, errors.New("copilot: no Copilot token (does this account have Copilot?)")
	}
	api, err := copilotAPI(t.Endpoints.API, t.Token)
	if err != nil {
		return auth.Credential{}, err
	}
	return auth.Credential{Type: "oauth", Access: t.Token, Refresh: gh, Expires: time.Unix(t.ExpiresAt, 0),
		Extra: map[string]string{"api": api}}, nil
}

// copilotAPI mirrors Token.API(): the endpoints.api value if it is a trusted
// Copilot host, else the proxy-ep=proxy.<host> hint inside the token, else
// the individual endpoint. Inference credentials are never sent elsewhere.
func copilotAPI(endpoint, token string) (string, error) {
	if endpoint != "" {
		if !trustedCopilotAPI(endpoint) {
			return "", errors.New("copilot: untrusted API endpoint")
		}
		return strings.TrimRight(endpoint, "/"), nil
	}
	for _, part := range strings.Split(token, ";") {
		if host, ok := strings.CutPrefix(part, "proxy-ep=proxy."); ok {
			base := "https://api." + host
			if !trustedCopilotAPI(base) {
				return "", errors.New("copilot: untrusted proxy endpoint")
			}
			return base, nil
		}
	}
	return llm.CopilotDefaultBase, nil
}

func trustedCopilotAPI(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host != u.Hostname() || u.RawQuery != "" ||
		u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return false
	}
	switch u.Host {
	case "api.githubcopilot.com", "api.individual.githubcopilot.com", "api.business.githubcopilot.com", "api.enterprise.githubcopilot.com":
		return true
	}
	return false
}

func copilotRefresh(ctx context.Context, c auth.Credential) (auth.Credential, error) {
	if c.Refresh == "" {
		return c, errors.New("no GitHub token")
	}
	return copilotExchange(ctx, c.Refresh)
}
