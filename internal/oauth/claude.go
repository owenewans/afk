package oauth

import (
	"context"
	"errors"
	"net/url"

	"github.com/owenewans/afk/internal/auth"
	"github.com/owenewans/afk/internal/llm"
)

// Constants from CLIProxyAPI internal/auth/claude/anthropic_auth.go
// (ClientID, ClaudeOAuthScope, claudeOAuthAuthorizeScope, RedirectURI,
// AuthURL, TokenURL).
const (
	claudeClientID = "9d1c250a-e61b-44d9-88ed-5944d1962f5e"
	claudeScope    = "user:profile user:inference user:sessions:claude_code user:mcp_servers user:file_upload"
)

// claudeExchange is the authorization-code body. Field order is significant:
// it mirrors the key order of native Claude Code on the wire
// (authorizationCodeExchangeRequest in anthropic_auth.go).
type claudeExchange struct {
	GrantType    string `json:"grant_type"`
	Code         string `json:"code"`
	RedirectURI  string `json:"redirect_uri"`
	ClientID     string `json:"client_id"`
	CodeVerifier string `json:"code_verifier"`
	State        string `json:"state"`
}

// claudeRefreshBody keeps CLIProxyAPI's refreshTokensSingleFlight key order
// (client_id, grant_type, refresh_token, scope).
type claudeRefreshBody struct {
	ClientID     string `json:"client_id"`
	GrantType    string `json:"grant_type"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

// claudeTokenResp adds the account the token belongs to; its uuid is
// metadata.user_id.account_uuid in every request (tokenResponse in
// anthropic_auth.go, ClaudeCredentialAccountUUID).
type claudeTokenResp struct {
	tokenResp
	Account struct {
		UUID string `json:"uuid"`
	} `json:"account"`
}

func (t claudeTokenResp) credential() auth.Credential {
	c := t.tokenResp.credential()
	if t.Account.UUID != "" {
		c.Extra = map[string]string{"account_uuid": t.Account.UUID}
	}
	return c
}

func init() {
	register(&Provider{ID: "anthropic", Key: "anthropic", Name: "Claude", Start: claudeStart, Refresh: claudeRefresh})
}

func claudeStart(ctx context.Context) (*Flow, error) {
	pk, state := newPKCE(), randomString(32)
	cb, redirect, err := listenCallback(ClaudePort, "/callback", state)
	if err != nil {
		return nil, err
	}
	q := url.Values{
		"code": {"true"}, "client_id": {claudeClientID}, "response_type": {"code"},
		"redirect_uri": {redirect}, "scope": {"org:create_api_key " + claudeScope},
		"code_challenge": {pk.challenge}, "code_challenge_method": {"S256"}, "state": {state},
	}
	return &Flow{
		URL:    ClaudeAuthURL + "?" + q.Encode(),
		cancel: cb.close,
		wait: func(ctx context.Context) (auth.Credential, error) {
			code, err := cb.wait(ctx)
			if err != nil {
				return auth.Credential{}, err
			}
			var t claudeTokenResp
			err = postJSON(ctx, ClaudeTokenURL, llm.ClaudeOAuthTokenUA, claudeExchange{
				GrantType: "authorization_code", Code: code, RedirectURI: redirect,
				ClientID: claudeClientID, CodeVerifier: pk.verifier, State: state,
			}, &t)
			if err != nil {
				return auth.Credential{}, err
			}
			if t.Access == "" {
				return auth.Credential{}, errors.New("claude: no access token in reply")
			}
			return t.credential(), nil
		},
	}, nil
}

func claudeRefresh(ctx context.Context, c auth.Credential) (auth.Credential, error) {
	if c.Refresh == "" {
		return c, errors.New("no refresh token")
	}
	var t claudeTokenResp
	err := postJSON(ctx, ClaudeTokenURL, llm.ClaudeOAuthTokenUA, claudeRefreshBody{
		ClientID: claudeClientID, GrantType: "refresh_token", RefreshToken: c.Refresh, Scope: claudeScope,
	}, &t)
	if err != nil {
		return c, err
	}
	if t.Access == "" {
		return c, errors.New("no access token in refresh reply")
	}
	return keepRefresh(t.credential(), c), nil
}
