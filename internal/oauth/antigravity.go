package oauth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/owenewans/afk/internal/auth"
	"github.com/owenewans/afk/internal/llm"
)

// The public desktop client of Google's Antigravity IDE
// (internal/auth/antigravity/constants.go: ClientID, ClientSecret, Scopes,
// CallbackPort 51121; auth.go BuildAuthURLWithPKCE for the query).
const (
	agClientID     = "1071006060591-tmhssin2h21lcre235vtolojh4g403ep.apps.googleusercontent.com"
	agClientSecret = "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"
)

var agScopes = []string{
	"https://www.googleapis.com/auth/cloud-platform",
	"https://www.googleapis.com/auth/userinfo.email",
	"https://www.googleapis.com/auth/userinfo.profile",
	"https://www.googleapis.com/auth/aicode",
	"https://www.googleapis.com/auth/cclog",
	"https://www.googleapis.com/auth/experimentsandconfigs",
}

func init() {
	register(&Provider{ID: "antigravity", Key: "antigravity", Name: "Google Antigravity", Start: agStart, Refresh: agRefresh})
}

func agStart(ctx context.Context) (*Flow, error) {
	state := randomString(32)
	cb, redirect, err := listenCallback(AntigravityPort, "/oauth-callback", state)
	if err != nil {
		return nil, err
	}
	q := url.Values{
		"access_type": {"offline"}, "client_id": {agClientID}, "prompt": {"consent"},
		"redirect_uri": {redirect}, "response_type": {"code"},
		"scope": {strings.Join(agScopes, " ")}, "state": {state},
	}
	return &Flow{
		URL:    GoogleAuthURL + "?" + q.Encode(),
		cancel: cb.close,
		wait: func(ctx context.Context) (auth.Credential, error) {
			code, err := cb.wait(ctx)
			if err != nil {
				return auth.Credential{}, err
			}
			var t tokenResp
			err = postForm(ctx, GoogleTokenURL, url.Values{
				"code": {code}, "client_id": {agClientID}, "client_secret": {agClientSecret},
				"redirect_uri": {redirect}, "grant_type": {"authorization_code"},
			}, &t)
			if err != nil {
				return auth.Credential{}, err
			}
			if t.Access == "" {
				return auth.Credential{}, errors.New("antigravity: no access token in reply")
			}
			c := t.credential()
			project, err := agProject(ctx, t.Access)
			if err != nil {
				return auth.Credential{}, err
			}
			c.Extra = map[string]string{"project": project}
			return c, nil
		},
	}, nil
}

// Project discovery follows internal/auth/antigravity/auth.go (fetchProject,
// doLoadCodeAssist, OnboardUser): loadCodeAssist with the Hub User-Agent and
// FULL_ELIGIBILITY_CHECK; when the account has no project yet, onboardUser
// with the default tier and poll the long-running operation until done.
var (
	agPollEvery    = 2 * time.Second // onboardPollingConfig default
	agPollAttempts = 30
)

func agRequest(ctx context.Context, method, u, access string, body any, out *map[string]any) error {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+access)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("User-Agent", llm.AntigravityUserAgent)
	return do(ctx, req, out)
}

// agProjectID is extractCloudaicompanionProject.
func agProjectID(data map[string]any) string {
	for _, key := range []string{"cloudaicompanionProject", "cloudaicompanion_project", "projectId", "project"} {
		switch v := data[key].(type) {
		case string:
			if v = strings.TrimSpace(v); v != "" {
				return v
			}
		case map[string]any:
			if id, _ := v["id"].(string); strings.TrimSpace(id) != "" {
				return strings.TrimSpace(id)
			}
		}
	}
	return ""
}

// agTier is defaultAntigravityTierID.
func agTier(load map[string]any) string {
	if tiers, ok := load["allowedTiers"].([]any); ok {
		for _, t := range tiers {
			tm, _ := t.(map[string]any)
			if def, _ := tm["isDefault"].(bool); def {
				if id, _ := tm["id"].(string); strings.TrimSpace(id) != "" {
					return strings.TrimSpace(id)
				}
			}
		}
	}
	if cur, ok := load["currentTier"].(map[string]any); ok {
		if id, _ := cur["id"].(string); strings.TrimSpace(id) != "" {
			return strings.TrimSpace(id)
		}
	}
	return "free-tier"
}

func agProject(ctx context.Context, access string) (string, error) {
	var load map[string]any
	err := agRequest(ctx, "POST", CloudCodeURL+"/v1internal:loadCodeAssist", access, map[string]any{
		"metadata": map[string]string{"ideType": "ANTIGRAVITY"},
		"mode":     "FULL_ELIGIBILITY_CHECK",
	}, &load)
	if err != nil {
		return "", err
	}
	if id := agProjectID(load); id != "" {
		return id, nil
	}
	return agOnboard(ctx, access, agTier(load))
}

// agOnboard is onboardUserAtBaseURL: POST once, then GET the operation.
func agOnboard(ctx context.Context, access, tier string) (string, error) {
	var op map[string]any
	err := agRequest(ctx, "POST", CloudCodeURL+"/v1internal:onboardUser", access, map[string]any{
		"tierId": tier, "metadata": map[string]string{"ideType": "ANTIGRAVITY"},
	}, &op)
	if err != nil {
		return "", err
	}
	for try := 0; ; try++ {
		if done, _ := op["done"].(bool); done {
			resp, _ := op["response"].(map[string]any)
			if id := agProjectID(resp); id != "" {
				return id, nil
			}
			return "", errors.New("antigravity: onboarding finished without a project id")
		}
		name, _ := op["name"].(string)
		name = strings.TrimPrefix(strings.TrimSpace(name), "/")
		name = strings.TrimPrefix(name, "v1internal/")
		if name == "" || strings.Contains(name, "://") || strings.ContainsAny(name, "?#\\@%") {
			return "", errors.New("antigravity: onboarding returned no usable operation name")
		}
		if try >= agPollAttempts {
			return "", fmt.Errorf("antigravity: onboarding did not finish after %d polls", agPollAttempts)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(agPollEvery):
		}
		op = nil
		if err := agRequest(ctx, "GET", CloudCodeURL+"/v1internal/"+name, access, nil, &op); err != nil {
			return "", err
		}
	}
}

func agRefresh(ctx context.Context, c auth.Credential) (auth.Credential, error) {
	if c.Refresh == "" {
		return c, errors.New("no refresh token")
	}
	var t tokenResp
	err := postForm(ctx, GoogleTokenURL, url.Values{
		"client_id": {agClientID}, "client_secret": {agClientSecret},
		"grant_type": {"refresh_token"}, "refresh_token": {c.Refresh},
	}, &t)
	if err != nil {
		return c, err
	}
	if t.Access == "" {
		return c, errors.New("no access token in refresh reply")
	}
	return keepRefresh(t.credential(), c), nil
}
