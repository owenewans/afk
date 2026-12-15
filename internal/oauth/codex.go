package oauth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"github.com/owenewans/afk/internal/auth"
)

const codexClientID = "app_EMoamEEZ73f0CkXaXp7hrann"

func init() {
	// Stored as "openai-codex" so it never shadows a plain OpenAI API key.
	register(&Provider{ID: "openai", Key: "openai-codex", Name: "ChatGPT Plus/Pro", Start: codexStart, Refresh: codexRefresh})
}

func codexStart(ctx context.Context) (*Flow, error) {
	pk, state := newPKCE(), randomString(32)
	cb, redirect, err := listenCallback(CodexPort, "/auth/callback", state)
	if err != nil {
		return nil, err
	}
	q := url.Values{
		"client_id": {codexClientID}, "response_type": {"code"}, "redirect_uri": {redirect},
		"scope": {"openid email profile offline_access"}, "state": {state},
		"code_challenge": {pk.challenge}, "code_challenge_method": {"S256"},
		"prompt": {"login"}, "id_token_add_organizations": {"true"}, "codex_cli_simplified_flow": {"true"},
	}
	return &Flow{
		URL:    CodexAuthURL + "?" + q.Encode(),
		cancel: cb.close,
		wait: func(ctx context.Context) (auth.Credential, error) {
			code, err := cb.wait(ctx)
			if err != nil {
				return auth.Credential{}, err
			}
			var t tokenResp
			err = postForm(ctx, CodexTokenURL, url.Values{
				"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirect},
				"client_id": {codexClientID}, "code_verifier": {pk.verifier},
			}, &t)
			if err != nil {
				return auth.Credential{}, err
			}
			if t.Access == "" {
				return auth.Credential{}, errors.New("codex: no access token in reply")
			}
			c := t.credential()
			if id := chatgptAccount(t.IDToken); id != "" {
				c.Extra = map[string]string{"account_id": id}
			}
			return c, nil
		},
	}, nil
}

func codexRefresh(ctx context.Context, c auth.Credential) (auth.Credential, error) {
	if c.Refresh == "" {
		return c, errors.New("no refresh token")
	}
	var t tokenResp
	err := postForm(ctx, CodexTokenURL, url.Values{
		"client_id": {codexClientID}, "grant_type": {"refresh_token"},
		"refresh_token": {c.Refresh}, "scope": {"openid profile email"},
	}, &t)
	if err != nil {
		return c, err
	}
	if t.Access == "" {
		return c, errors.New("no access token in refresh reply")
	}
	nc := keepRefresh(t.credential(), c)
	if id := chatgptAccount(t.IDToken); id != "" {
		nc.Extra = map[string]string{"account_id": id}
	}
	return nc, nil
}

// chatgptAccount reads the ChatGPT account id out of the id_token (not
// verified: it only selects a header value, the server validates the access token).
func chatgptAccount(idToken string) string {
	parts := strings.Split(idToken, ".")
	if len(parts) < 2 {
		return ""
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		Auth struct {
			ID string `json:"chatgpt_account_id"`
		} `json:"https://api.openai.com/auth"`
	}
	json.Unmarshal(b, &claims)
	return claims.Auth.ID
}
