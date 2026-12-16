package usage

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/owenewans/afk/internal/auth"
	"github.com/owenewans/afk/internal/catalog"
	"github.com/owenewans/afk/internal/llm"
	"github.com/owenewans/afk/internal/proto"
)

var (
	fixedNow    = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC) // a Tuesday
	origSources = maps.Clone(keySources)
	loadCatalog = sync.OnceValues(func() (*catalog.Catalog, error) { return catalog.LoadWith("", "") })
)

const testKey = "sk-test"

// setup isolates a test: a temp auth.json, no provider key in the
// environment, a fixed clock, and every endpoint pointed at a server that
// fails the test when it is called.
func setup(t *testing.T) (*auth.Store, *catalog.Catalog) {
	t.Helper()
	cat, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for id := range keySources {
		if p := cat.Provider(id); p != nil {
			for _, e := range p.Env {
				t.Setenv(e, "")
			}
		}
	}
	guard := serve(t)
	urls := []*string{&claudeUsageURL, &claudeProfileURL, &codexUsageURL, &copilotUserURL, &antigravityURL}
	saved := make([]string, len(urls))
	for i, p := range urls {
		saved[i], *p = *p, guard.URL+"/unexpected"
	}
	for id, s := range keySources {
		s.base = guard.URL + "/unexpected/" + id
		keySources[id] = s
	}
	now = func() time.Time { return fixedNow }
	t.Cleanup(func() {
		for i, p := range urls {
			*p = saved[i]
		}
		keySources = maps.Clone(origSources)
		now = time.Now
	})
	return auth.NewStore(filepath.Join(t.TempDir(), "auth.json")), cat
}

// route is one fake endpoint: the request it must get and what it answers.
type route struct {
	method, path string
	header       map[string]string // required values; "" = must be absent
	body         string            // JSON request body it must get
	status       int
	reply        string
}

func serve(t *testing.T, routes ...route) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, rt := range routes {
			if r.URL.Path != rt.path {
				continue
			}
			if r.Method != rt.method {
				t.Errorf("%s: method %s, want %s", rt.path, r.Method, rt.method)
			}
			if r.URL.RawQuery != "" {
				t.Errorf("%s: unexpected query %q", rt.path, r.URL.RawQuery)
			}
			for k, v := range rt.header {
				if got := r.Header.Get(k); got != v {
					t.Errorf("%s: header %s = %q, want %q", rt.path, k, got, v)
				}
			}
			b, _ := io.ReadAll(r.Body)
			if rt.body != "" && !sameJSON(string(b), rt.body) {
				t.Errorf("%s: body %s, want %s", rt.path, b, rt.body)
			}
			if rt.body == "" && len(b) > 0 {
				t.Errorf("%s: unexpected body %s", rt.path, b)
			}
			w.WriteHeader(cmp.Or(rt.status, 200))
			io.WriteString(w, rt.reply)
			return
		}
		t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(599)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func sameJSON(a, b string) bool {
	var x, y any
	return json.Unmarshal([]byte(a), &x) == nil && json.Unmarshal([]byte(b), &y) == nil && reflect.DeepEqual(x, y)
}

func unix(s string) int64 {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		panic(err)
	}
	return t.Unix()
}

func check(t *testing.T, got, want []proto.UsageInfo) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		g, _ := json.MarshalIndent(got, "", "  ")
		w, _ := json.MarshalIndent(want, "", "  ")
		t.Fatalf("got\n%s\nwant\n%s", g, w)
	}
}

func set(t *testing.T, s *auth.Store, id string, c auth.Credential) {
	t.Helper()
	if err := s.Set(id, c); err != nil {
		t.Fatal(err)
	}
}

func TestNothingSignedIn(t *testing.T) {
	store, cat := setup(t)
	set(t, store, "anthropic", auth.Credential{Type: "api_key", Key: "sk-ant"}) // an API key has no plan usage
	set(t, store, "openai", auth.Credential{Type: "api_key", Key: "sk-oai"})    // no usage source
	t.Setenv("ANTHROPIC_API_KEY", "sk-env")
	if got := Fetch(context.Background(), store, cat); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestClaude(t *testing.T) {
	store, cat := setup(t)
	set(t, store, "anthropic", auth.Credential{Type: "oauth", Access: "at-1", Refresh: "rt-1", Expires: fixedNow.Add(1000 * time.Hour)})
	hdr := map[string]string{
		"Authorization": "Bearer at-1", "anthropic-beta": "oauth-2025-04-20", "Accept": "application/json",
		"User-Agent": llm.ClaudeCLIUserAgent, "x-api-key": "", "anthropic-version": "",
	}
	srv := serve(t,
		route{method: "GET", path: "/api/oauth/usage", header: hdr, reply: `{
			"five_hour": {"utilization": 37.5, "resets_at": "2026-12-15T18:00:00.123456+00:00"},
			"seven_day": {"utilization": 112, "resets_at": 1797238800000},
			"seven_day_opus": null,
			"seven_day_sonnet": {"utilization": "4", "resets_at": 1797238800},
			"seven_day_omelette": {"utilization": 9},
			"limits": [
				{"kind": "session", "percent": 99},
				{"kind": "weekly_scoped", "group": "weekly", "percent": 50, "scope": {"model": {"display_name": "Sonnet"}}},
				{"kind": "weekly_scoped", "group": "weekly", "percent": 20, "resets_at": "2026-12-20T09:00:00Z", "scope": {"model": {"display_name": "Fable"}}}
			],
			"model_scoped": [{"display_name": "Haiku", "utilization": 1}],
			"extra_usage": {"is_enabled": true, "monthly_limit": 5000, "used_credits": 1234, "utilization": null}
		}`},
		route{method: "GET", path: "/api/oauth/profile", header: hdr,
			reply: `{"account": {"email": "a@example.com", "has_claude_max": true, "has_claude_pro": false, "rate_limit_tier": "default_claude_max_20x"}}`},
	)
	claudeUsageURL, claudeProfileURL = srv.URL+"/api/oauth/usage", srv.URL+"/api/oauth/profile"
	check(t, Fetch(context.Background(), store, cat), []proto.UsageInfo{{Provider: "anthropic", Name: "Claude", Plan: "Max 20x",
		Windows: []proto.UsageWindow{
			{Label: "5h", UsedPct: 37.5, Resets: unix("2026-12-15T18:00:00Z")},
			{Label: "week", UsedPct: 100, Resets: 1797238800},
			{Label: "sonnet week", UsedPct: 4, Resets: 1797238800},
			{Label: "omelette week", UsedPct: 9},
			{Label: "fable week", UsedPct: 20, Resets: unix("2026-12-20T09:00:00Z")},
			{Label: "extra", UsedPct: 24.68, Used: 12.34, Limit: 50, Unit: "$"},
		}}})
}

func TestClaudeWindowsFallbacks(t *testing.T) {
	var b obj
	json.Unmarshal([]byte(`{
		"five_hour": null,
		"limits": [{"kind": "session", "percent": 40, "resets_at": 1797238800}, {"kind": "weekly_all", "percent": "10"}],
		"model_scoped": [{"display_name": "Opus", "utilization": 5}],
		"extra_usage": {"is_enabled": false, "used_credits": 100}
	}`), &b)
	want := []proto.UsageWindow{{Label: "5h", UsedPct: 40, Resets: 1797238800}, {Label: "week", UsedPct: 10}, {Label: "opus week", UsedPct: 5}}
	if got := claudeWindows(b); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	if got := claudeWindows(obj{"five_hour": json.RawMessage("null")}); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
	// Extra usage: no cap is spend, not a balance; decimal_places and currency count.
	for in, want := range map[string][]proto.UsageWindow{
		`{"extra_usage": {"is_enabled": true, "monthly_limit": null, "used_credits": 6123, "utilization": null}}`: {
			{Label: "extra spent", UsedPct: -1, Used: 61.23, Unit: "$"}},
		`{"extra_usage": {"is_enabled": true, "monthly_limit": null, "used_credits": null, "utilization": null}}`: nil,
		`{"extra_usage": {"is_enabled": true, "monthly_limit": 50000, "used_credits": 12345, "decimal_places": 3, "currency": "eur"}}`: {
			{Label: "extra", UsedPct: 24.69, Used: 12.345, Limit: 50, Unit: "EUR"}},
	} {
		var b obj
		json.Unmarshal([]byte(in), &b)
		if got := claudeWindows(b); !reflect.DeepEqual(got, want) {
			t.Errorf("claudeWindows(%s) = %+v, want %+v", in, got, want)
		}
	}
	for in, want := range map[string]string{
		`{"account": {"has_claude_pro": true}}`:                                                      "Pro",
		`{"account": {"subscription_type": "team"}}`:                                                 "Team",
		`{"organization": {"organization_type": "claude_enterprise", "rate_limit_tier": "default"}}`: "Enterprise",
		`{}`: "",
	} {
		var p obj
		json.Unmarshal([]byte(in), &p)
		if got := claudePlan(p); got != want {
			t.Errorf("claudePlan(%s) = %q, want %q", in, got, want)
		}
	}
}

func TestClaudeErrors(t *testing.T) {
	store, cat := setup(t)
	set(t, store, "anthropic", auth.Credential{Type: "oauth", Access: "revoked"})
	srv := serve(t,
		route{method: "GET", path: "/usage", status: 401, reply: `{"type":"error"}`},
		route{method: "GET", path: "/profile", status: 401},
	)
	claudeUsageURL, claudeProfileURL = srv.URL+"/usage", srv.URL+"/profile"
	check(t, Fetch(context.Background(), store, cat), []proto.UsageInfo{{Provider: "anthropic", Name: "Claude", Error: "sign in again (/login)"}})
}

func TestCodex(t *testing.T) {
	hdr := map[string]string{
		"Authorization": "Bearer cx-tok", "chatgpt-account-id": "acct-1", "originator": llm.CodexOriginator,
		"User-Agent": llm.CodexUserAgent, "Accept": "application/json", "x-openai-codex-luna-reserve": "",
	}
	for _, tc := range []struct {
		name, reply string
		status      int
		want        proto.UsageInfo
	}{
		{name: "full", reply: `{
			"plan_type": "plus",
			"rate_limit": {"allowed": true, "limit_reached": false,
				"primary_window": {"used_percent": 12, "limit_window_seconds": 18000, "reset_after_seconds": 9000, "reset_at": 1787231961},
				"secondary_window": {"used_percent": 48, "limit_window_seconds": 604800, "reset_after_seconds": 523210}},
			"credits": {"has_credits": true, "unlimited": false, "balance": "12.5"},
			"spend_control": {"reached": false, "individual_limit": {"unit": "usd", "limit": "100", "used": "12.5", "used_percent": 12, "reset_at": 1787290791}},
			"additional_rate_limits": [{"limit_name": "GPT-5.3-Codex-Spark", "metered_feature": "codex_bengalfox",
				"rate_limit": {"primary_window": {"used_percent": 3, "limit_window_seconds": 18000, "reset_at": 1787231961}, "secondary_window": null}}]
		}`, want: proto.UsageInfo{Plan: "Plus", Windows: []proto.UsageWindow{
			{Label: "5h", UsedPct: 12, Resets: 1787231961},
			{Label: "week", UsedPct: 48, Resets: fixedNow.Unix() + 523210},
			{Label: "gpt-5.3-codex-spark 5h", UsedPct: 3, Resets: 1787231961},
			{Label: "credits", UsedPct: -1, Used: 12.5},
			{Label: "spend limit", UsedPct: 12, Used: 12.5, Limit: 100, Unit: "$", Resets: 1787290791},
		}}},
		{name: "weekly only", reply: `{
			"plan_type": "prolite",
			"rate_limit": {"primary_window": {"used_percent": 107, "limit_window_seconds": 604800, "reset_at": 1785269351}, "secondary_window": null},
			"credits": {"has_credits": false, "unlimited": false, "balance": "0"}
		}`, want: proto.UsageInfo{Plan: "Pro Lite", Windows: []proto.UsageWindow{{Label: "week", UsedPct: 100, Resets: 1785269351}}}},
		{name: "revoked", status: 401, reply: `{"detail": "x"}`,
			want: proto.UsageInfo{Error: "ChatGPT sign-in expired or revoked: run /login"}},
		{name: "broken", reply: `not json`, want: proto.UsageInfo{Error: "malformed usage response"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, cat := setup(t)
			set(t, store, "openai-codex", auth.Credential{Type: "oauth", Access: "cx-tok", Extra: map[string]string{"account_id": "acct-1"}})
			srv := serve(t, route{method: "GET", path: "/backend-api/wham/usage", header: hdr, status: tc.status, reply: tc.reply})
			codexUsageURL = srv.URL + "/backend-api/wham/usage"
			tc.want.Provider, tc.want.Name = "openai-codex", "ChatGPT"
			check(t, Fetch(context.Background(), store, cat), []proto.UsageInfo{tc.want})
		})
	}
}

func TestCodexURL(t *testing.T) {
	saved := codexUsageURL
	t.Cleanup(func() { codexUsageURL = saved })
	codexUsageURL = ""
	cat, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		base string
		cat  *catalog.Catalog
		want string
	}{
		{"", cat, "https://chatgpt.com/backend-api/wham/usage"},
		{"", nil, "https://chatgpt.com/backend-api/wham/usage"},
		{"https://chatgpt.com/", nil, "https://chatgpt.com/backend-api/wham/usage"},
		{"https://chat.openai.com", nil, "https://chat.openai.com/backend-api/wham/usage"},
		{"https://proxy.example/backend-api/", cat, "https://proxy.example/backend-api/wham/usage"},
		{"http://127.0.0.1:8080", cat, "http://127.0.0.1:8080/api/codex/usage"},
	} {
		if got := codexURL(tc.base, tc.cat); got != tc.want {
			t.Errorf("codexURL(%q) = %q, want %q", tc.base, got, tc.want)
		}
	}
}

func TestCopilot(t *testing.T) {
	store, cat := setup(t)
	set(t, store, "github-copilot", auth.Credential{Type: "oauth", Access: "tid=1;exp=2;proxy-ep=proxy.individual.githubcopilot.com",
		Refresh: "gho_test", Extra: map[string]string{"api": "https://api.individual.githubcopilot.com"}})
	srv := serve(t, route{method: "GET", path: "/copilot_internal/user",
		header: map[string]string{"Authorization": "Bearer gho_test", "User-Agent": llm.CopilotUserAgent(), "Accept": "application/json"},
		reply: `{
			"login": "octocat", "copilot_plan": "individual_pro", "quota_reset_date": "2027-01-01",
			"quota_snapshots": {
				"premium_interactions": {"entitlement": 300, "remaining": 120.5, "percent_remaining": 40.2, "unlimited": false, "overage_count": 0},
				"chat": {"entitlement": 0, "remaining": 0, "percent_remaining": 100, "unlimited": true},
				"completions": {"entitlement": 2000, "remaining": 0, "percent_remaining": 0, "unlimited": false, "overage_count": 5}
			}
		}`})
	copilotUserURL = srv.URL + "/copilot_internal/user"
	reset := unix("2027-01-01T00:00:00Z")
	check(t, Fetch(context.Background(), store, cat), []proto.UsageInfo{{Provider: "github-copilot", Name: "Copilot", Plan: "Pro+",
		Windows: []proto.UsageWindow{
			{Label: "premium", UsedPct: 59.8, Used: 179.5, Limit: 300, Unit: "requests", Resets: reset},
			{Label: "completions", UsedPct: 100, Used: 2005, Limit: 2000, Unit: "requests", Resets: reset},
		}}})

	// Free and education accounts say "individual" too; the legacy Free
	// payload has no snapshots.
	srv = serve(t,
		route{method: "GET", path: "/free", reply: `{"access_type_sku": "free_limited_copilot", "copilot_plan": "individual",
			"limited_user_quotas": {"chat": 20, "completions": 1500}, "monthly_quotas": {"chat": 50, "completions": 2000},
			"limited_user_reset_date": "2027-01-05"}`},
		route{method: "GET", path: "/edu", reply: `{"access_type_sku": "free_educational_quota", "copilot_plan": "individual",
			"quota_reset_date_utc": "2027-01-01T00:00:00.000Z", "quota_reset_date": "2026-12-31",
			"quota_snapshots": {"premium_interactions": {"entitlement": 300, "percent_remaining": 50, "quota_reset_at": 1798000000}}}`},
	)
	copilotUserURL = srv.URL + "/free"
	check(t, Fetch(context.Background(), store, cat), []proto.UsageInfo{{Provider: "github-copilot", Name: "Copilot", Plan: "Free",
		Windows: []proto.UsageWindow{
			{Label: "chat", UsedPct: 60, Used: 30, Limit: 50, Unit: "requests", Resets: unix("2027-01-05T00:00:00Z")},
			{Label: "completions", UsedPct: 25, Used: 500, Limit: 2000, Unit: "requests", Resets: unix("2027-01-05T00:00:00Z")},
		}}})
	copilotUserURL = srv.URL + "/edu"
	check(t, Fetch(context.Background(), store, cat), []proto.UsageInfo{{Provider: "github-copilot", Name: "Copilot", Plan: "Education",
		Windows: []proto.UsageWindow{{Label: "premium", UsedPct: 50, Used: 150, Limit: 300, Unit: "requests", Resets: 1798000000}}}})

	srv = serve(t, route{method: "GET", path: "/u", status: 404})
	copilotUserURL = srv.URL + "/u"
	check(t, Fetch(context.Background(), store, cat), []proto.UsageInfo{{Provider: "github-copilot", Name: "Copilot",
		Error: "no Copilot access for this account"}})
}

const agLoadBody = `{"metadata": {"ideType": "ANTIGRAVITY"}, "mode": "FULL_ELIGIBILITY_CHECK", "cloudaicompanionProject": "proj-1"}`

func TestAntigravity(t *testing.T) {
	hdr := map[string]string{"Authorization": "Bearer ya29.test", "User-Agent": llm.AntigravityUserAgent, "Content-Type": "application/json"}
	load := route{method: "POST", path: "/v1internal:loadCodeAssist", header: hdr, body: agLoadBody, reply: `{
		"cloudaicompanionProject": "proj-1",
		"currentTier": {"id": "free-tier", "name": "Free"},
		"paidTier": {"id": "g1-pro-tier", "name": "Google AI Pro", "availableCredits": [
			{"creditType": "GOOGLE_ONE_AI", "creditAmount": "250", "minimumCreditAmountForUsage": "10"},
			{"creditType": "OTHER", "creditAmount": 5}]}
	}`}
	quota := func(status int, reply string) route {
		return route{method: "POST", path: "/v1internal:retrieveUserQuotaSummary", header: hdr, body: `{"project": "proj-1"}`,
			status: status, reply: reply}
	}
	for _, tc := range []struct {
		name   string
		routes []route
		want   proto.UsageInfo
	}{
		{name: "summary", routes: []route{load, quota(200, `{"groups": [
				{"displayName": "Gemini Models", "buckets": [
					{"displayName": "Weekly limit", "window": "weekly", "remainingFraction": 0.9, "resetTime": "2026-12-20T00:00:00Z"},
					{"displayName": "Five hour limit", "window": "5h", "remainingFraction": 0.62, "resetTime": "2026-12-15T18:00:00Z"},
					{"displayName": "Daily", "window": "daily", "remainingFraction": 0.5, "disabled": true}]},
				{"display_name": "Claude and GPT Models", "buckets": [
					{"name": "Weekly limit", "remaining_fraction": "0.25"},
					{"display_name": "Five hour limit", "reset_time": "2026-12-15T17:00:00Z"},
					{"displayName": "No data"}]}
			]}`)},
			want: proto.UsageInfo{Plan: "Google AI Pro", Windows: []proto.UsageWindow{
				{Label: "gemini 5h", UsedPct: 38, Resets: unix("2026-12-15T18:00:00Z")},
				{Label: "gemini week", UsedPct: 10, Resets: unix("2026-12-20T00:00:00Z")},
				{Label: "claude/gpt 5h", UsedPct: 100, Resets: unix("2026-12-15T17:00:00Z")},
				{Label: "claude/gpt week", UsedPct: 75},
				{Label: "credits", UsedPct: -1, Used: 250},
			}}},
		{name: "fallback to models", routes: []route{
			{method: "POST", path: "/v1internal:loadCodeAssist", body: agLoadBody, status: 500},
			quota(404, `{"error": {"code": 404, "message": "not found"}}`),
			{method: "POST", path: "/v1internal:fetchAvailableModels", header: hdr, body: `{"project": "proj-1"}`, reply: `{"models": {
				"gemini-3-pro-high": {"displayName": "Gemini 3 Pro (High)", "quotaInfo": {"remainingFraction": 0.8, "resetTime": "2026-12-15T18:00:00Z"}},
				"gemini-3-flash": {"displayName": "Gemini 3 Flash", "quotaInfo": {"remainingFraction": 0.8, "resetTime": "2026-12-15T18:00:00Z"}},
				"claude-sonnet-4-5": {"displayName": "Claude Sonnet 4.5", "quotaInfo": {"resetTime": "2026-12-15T19:00:00Z"}},
				"chat_internal": {"isInternal": true, "quotaInfo": {"remainingFraction": 0.1, "resetTime": "2026-12-15T19:00:00Z"}},
				"tab_flash": {"displayName": "Tab"}
			}}`}},
			want: proto.UsageInfo{Windows: []proto.UsageWindow{
				{Label: "claude/gpt", UsedPct: 100, Resets: unix("2026-12-15T19:00:00Z")},
				{Label: "gemini", UsedPct: 20, Resets: unix("2026-12-15T18:00:00Z")},
			}}},
		{name: "error in a 200", routes: []route{load,
			quota(200, `{"error": {"code": 403, "status": "PERMISSION_DENIED", "message": "The caller does not have permission"}}`)},
			want: proto.UsageInfo{Plan: "Google AI Pro", Error: "quota request failed (HTTP 403): The caller does not have permission"}},
		{name: "no groups", routes: []route{load, quota(200, `{"groups": []}`)},
			want: proto.UsageInfo{Plan: "Google AI Pro", Error: "no quota data"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, cat := setup(t)
			set(t, store, "antigravity", auth.Credential{Type: "oauth", Access: "ya29.test", Refresh: "1//r", Extra: map[string]string{"project": "proj-1"}})
			antigravityURL = serve(t, tc.routes...).URL
			tc.want.Provider, tc.want.Name = "antigravity", "Antigravity"
			check(t, Fetch(context.Background(), store, cat), []proto.UsageInfo{tc.want})
		})
	}
}

func TestAntigravityWithoutProject(t *testing.T) {
	store, cat := setup(t) // any request would hit the guard server
	set(t, store, "antigravity", auth.Credential{Type: "oauth", Access: "ya29.test"})
	check(t, Fetch(context.Background(), store, cat), []proto.UsageInfo{{Provider: "antigravity", Name: "Antigravity",
		Error: "no Cloud Code project; sign in to Antigravity again"}})
}

func TestAPIKeySources(t *testing.T) {
	hdr := map[string]string{"Authorization": "Bearer " + testKey, "Accept": "application/json"}
	get := func(path, reply string) route { return route{method: "GET", path: path, header: hdr, reply: reply} }
	midnight := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC).Unix()
	moonshot := `{"code":0,"data":{"available_balance":49.58894,"voucher_balance":46.58893,"cash_balance":3.00001},"scode":"0x0","status":true}`
	silicon := `{"code":20000,"message":"OK","status":true,"data":{"balance":"0.88","chargeBalance":"88.00","totalBalance":"88.88"}}`
	stepfun := `{"object":"account","type":"prepaid","balance":26.0,"total_cash_balance":0.0,"total_voucher_balance":26.0}`
	for _, tc := range []struct {
		id, name string
		routes   []route
		want     proto.UsageInfo
	}{
		{id: "openrouter", name: "key limit", routes: []route{
			get("/api/v1/key", `{"data":{"label":"sk-or-v1-x","limit":100,"limit_reset":"monthly","limit_remaining":74.5,"usage":25.5,
				"is_free_tier":true,"free_model_daily_requests":{"used":1004,"limit":1000,"remaining":0},
				"effective_budget":{"limit_usd":500,"spend_usd":93.4,"remaining_usd":406.6,"resets_at":"2026-12-21T00:00:00.000Z"}}}`),
			{method: "GET", path: "/api/v1/credits", header: hdr, status: 403, reply: `{"error":{"message":"Only management keys can perform this operation"}}`},
		}, want: proto.UsageInfo{Plan: "Free tier", Windows: []proto.UsageWindow{
			{Label: "month", UsedPct: 25.5, Used: 25.5, Limit: 100, Unit: "$", Resets: unix("2027-01-01T00:00:00Z")},
			{Label: "budget", UsedPct: 18.68, Used: 93.4, Limit: 500, Unit: "$", Resets: unix("2026-12-21T00:00:00Z")},
			{Label: "free/day", UsedPct: 100, Used: 1004, Limit: 1000, Unit: "requests", Resets: midnight},
		}}},
		{id: "openrouter", name: "key limit is the budget", routes: []route{
			get("/api/v1/key", `{"data":{"limit":100,"limit_reset":null,"limit_remaining":74.5,"usage":25.5,
				"effective_budget":{"scope":"key_limit","limit_usd":100,"spend_usd":25.5,"remaining_usd":74.5,"reset_interval":null}}}`),
			{method: "GET", path: "/api/v1/credits", header: hdr, status: 403},
		}, want: proto.UsageInfo{Windows: []proto.UsageWindow{{Label: "key limit", UsedPct: 25.5, Used: 25.5, Limit: 100, Unit: "$"}}}},
		{id: "openrouter", name: "workspace budget", routes: []route{
			get("/api/v1/key", `{"data":{"limit":null,"usage":3,
				"effective_budget":{"scope":"workspace","limit_usd":200,"spend_usd":50,"remaining_usd":150,"resets_at":"2027-01-01T00:00:00Z"}}}`),
			{method: "GET", path: "/api/v1/credits", header: hdr, status: 403},
		}, want: proto.UsageInfo{Windows: []proto.UsageWindow{
			{Label: "workspace budget", UsedPct: 25, Used: 50, Limit: 200, Unit: "$", Resets: unix("2027-01-01T00:00:00Z")}}}},
		{id: "openrouter", name: "credits", routes: []route{
			get("/api/v1/key", `{"data":{"limit":null,"limit_reset":null,"usage":3,"is_free_tier":false}}`),
			get("/api/v1/credits", `{"data":{"total_credits":100.5,"total_usage":25.75}}`),
		}, want: proto.UsageInfo{Windows: []proto.UsageWindow{{Label: "credits", UsedPct: 25.62, Used: 25.75, Limit: 100.5, Unit: "$"}}}},
		{id: "deepseek", routes: []route{get("/user/balance",
			`{"is_available":true,"balance_infos":[{"currency":"CNY","total_balance":"110.00","granted_balance":"10.00","topped_up_balance":"100.00"}]}`)},
			want: proto.UsageInfo{Windows: []proto.UsageWindow{{Label: "balance", UsedPct: -1, Used: 110, Unit: "¥"}}}},
		{id: "moonshotai", routes: []route{get("/v1/users/me/balance", moonshot)},
			want: proto.UsageInfo{Windows: []proto.UsageWindow{{Label: "balance", UsedPct: -1, Used: 49.58894, Unit: "$"}}}},
		{id: "moonshotai-cn", routes: []route{get("/v1/users/me/balance", moonshot)},
			want: proto.UsageInfo{Windows: []proto.UsageWindow{{Label: "balance", UsedPct: -1, Used: 49.58894, Unit: "¥"}}}},
		{id: "siliconflow", routes: []route{get("/v1/user/info", silicon)},
			want: proto.UsageInfo{Windows: []proto.UsageWindow{{Label: "balance", UsedPct: -1, Used: 88.88, Unit: "$"}}}},
		{id: "siliconflow-cn", routes: []route{get("/v1/user/info", silicon)},
			want: proto.UsageInfo{Windows: []proto.UsageWindow{{Label: "balance", UsedPct: -1, Used: 88.88, Unit: "¥"}}}},
		{id: "zai-coding-plan", routes: []route{{method: "GET", path: "/api/monitor/usage/quota/limit",
			header: map[string]string{"Authorization": testKey, "Accept-Language": "en-US,en"},
			reply: `{"code":200,"msg":"ok","success":true,"data":{"level":"pro","limits":[
				{"type":"TOKENS_LIMIT","unit":3,"number":5,"percentage":12,"nextResetTime":1765000000000},
				{"type":"TOKENS_LIMIT","unit":6,"number":1,"percentage":30,"nextResetTime":1765500000000},
				{"type":"TIME_LIMIT","unit":5,"number":1,"usage":1000,"currentValue":37,"remaining":963,"percentage":3,"nextResetTime":1767000000000}]}}`}},
			want: proto.UsageInfo{Plan: "Pro", Windows: []proto.UsageWindow{
				{Label: "5h", UsedPct: 12, Resets: 1765000000},
				{Label: "week", UsedPct: 30, Resets: 1765500000},
				{Label: "mcp month", UsedPct: 3, Used: 37, Limit: 1000, Unit: "calls", Resets: 1767000000},
			}}},
		{id: "zai-coding-plan", name: "credits and units", routes: []route{{method: "GET", path: "/api/monitor/usage/quota/limit",
			header: map[string]string{"Authorization": testKey},
			reply: `{"success":true,"data":{"limits":[
				{"type":"TOKENS_LIMIT","unit":3,"number":5,"percentage":82},
				{"type":"CREDIT_LIMIT","unit":3,"number":5,"usage":12000,"currentValue":1438,"remaining":10561,"percentage":11},
				{"type":"CREDIT_LIMIT","unit":6,"number":1,"usage":60000,"currentValue":2254,"percentage":3},
				{"type":"TOKENS_LIMIT","unit":6,"number":7,"percentage":2},
				{"type":"CREDIT_LIMIT","unit":4,"number":1,"usage":100,"remaining":40},
				{"type":"TOKENS_LIMIT","unit":5,"number":1,"percentage":7},
				{"type":"TOKENS_LIMIT","unit":9,"number":1,"percentage":30},
				{"type":"CREDIT_LIMIT","unit":6,"number":1,"remaining":0},
				{"type":"TIME_LIMIT","unit":5,"number":1,"usage":100,"currentValue":0}]}}`}},
			want: proto.UsageInfo{Windows: []proto.UsageWindow{
				{Label: "5h", UsedPct: 82},
				{Label: "week", UsedPct: 3.76, Used: 2254, Limit: 60000, Unit: "credits"},
				{Label: "day", UsedPct: 60, Used: 60, Limit: 100, Unit: "credits"},
				{Label: "month", UsedPct: 7},
				{Label: "limit", UsedPct: 30},
				{Label: "mcp month", UsedPct: 0, Used: 0, Limit: 100, Unit: "calls"},
			}}},
		{id: "zhipuai-coding-plan", name: "no plan, stored", routes: []route{{method: "GET", path: "/api/monitor/usage/quota/limit",
			header: map[string]string{"Authorization": testKey}, reply: `{"code":500,"msg":"no coding plan","success":false}`}},
			want: proto.UsageInfo{Error: "no usage data for this key"}},
		{id: "minimax-coding-plan", routes: []route{get("/backend/account/token_plan/remains_percent", `{"model_remains":[{"model_name":"general",
			"current_interval_used_percent":"8%","current_interval_total_percent":"100%","current_interval_status":1,"end_time":1796731215319,"remains_time":1553506,
			"current_weekly_used_percent":"19%","current_weekly_total_percent":"200%","current_weekly_status":1,"weekly_end_time":1797274352477}],
			"base_resp":{"status_code":0,"status_msg":"success"}}`)},
			want: proto.UsageInfo{Windows: []proto.UsageWindow{{Label: "5h", UsedPct: 8, Resets: 1796731215}, {Label: "week", UsedPct: 9.5, Resets: 1797274352}}}},
		{id: "minimax-cn-coding-plan", name: "unlimited week", routes: []route{get("/backend/account/token_plan/remains_percent", `{"model_remains":[{
			"current_interval_used_percent":"50%","current_interval_total_percent":"100%","current_interval_status":1,"end_time":1796731215319,
			"current_weekly_used_percent":"0%","current_weekly_status":3}],"base_resp":{"status_code":0}}`)},
			want: proto.UsageInfo{Windows: []proto.UsageWindow{{Label: "5h", UsedPct: 50, Resets: 1796731215}}}},
		{id: "kimi-code-plan-cn", routes: []route{get("/coding/v1/usages", `{
			"usage":{"limit":"100","remaining":"74","resetTime":"2025-12-23T05:24:18.443553353Z"},
			"limits":[{"window":{"duration":300,"timeUnit":"TIME_UNIT_MINUTE"},"detail":{"limit":"100","remaining":"90","resetTime":"2025-12-22T10:00:00Z"}}]}`)},
			want: proto.UsageInfo{Windows: []proto.UsageWindow{
				{Label: "week", UsedPct: 26, Used: 26, Limit: 100, Resets: unix("2025-12-23T05:24:18Z")},
				{Label: "5h", UsedPct: 10, Used: 10, Limit: 100, Resets: unix("2025-12-22T10:00:00Z")},
			}}},
		{id: "kimi-code-plan-global", name: "no plan, stored", routes: []route{{method: "GET", path: "/coding/v1/usages", header: hdr, status: 404}},
			want: proto.UsageInfo{Error: "usage request failed (HTTP 404)"}},
		{id: "kimi-code-plan-cn", name: "empty reply", routes: []route{get("/coding/v1/usages", `{}`)},
			want: proto.UsageInfo{Error: "no usage data for this key"}},
		{id: "stepfun-ai", routes: []route{get("/v1/accounts", stepfun)},
			want: proto.UsageInfo{Plan: "Prepaid", Windows: []proto.UsageWindow{{Label: "balance", UsedPct: -1, Used: 26, Unit: "$"}}}},
		{id: "stepfun", routes: []route{get("/v1/accounts", stepfun)},
			want: proto.UsageInfo{Plan: "Prepaid", Windows: []proto.UsageWindow{{Label: "balance", UsedPct: -1, Used: 26, Unit: "¥"}}}},
		{id: "vercel", routes: []route{get("/v1/credits",
			`{"balance":"95.50","token_pass":{"remaining":"12.34","resets_at":"2026-12-01T00:00:00.000Z"},"total_used":"4.50"}`)},
			want: proto.UsageInfo{Windows: []proto.UsageWindow{
				{Label: "credits", UsedPct: -1, Used: 95.5, Unit: "$"},
				{Label: "token pass", UsedPct: -1, Used: 12.34, Unit: "$", Resets: unix("2026-12-01T00:00:00Z")},
			}}},
		{id: "ollama-cloud", routes: []route{get("/api/balance", `{"included":{"balance_usd":72.5,"allowance_usd":100,
			"period":{"from":"2026-11-15T09:30:00Z","until":"2026-12-15T09:30:00Z"}},"purchased":{"balance_usd":25}}`)},
			want: proto.UsageInfo{Windows: []proto.UsageWindow{
				{Label: "month", UsedPct: 27.5, Used: 27.5, Limit: 100, Unit: "$", Resets: unix("2026-12-15T09:30:00Z")},
				{Label: "credits", UsedPct: -1, Used: 25, Unit: "$"},
			}}},
		{id: "ollama-cloud", name: "legacy", routes: []route{get("/api/balance", `{"included":{
			"session":{"remaining_percent":75,"resets_at":"2026-10-01T07:00:00Z"},"weekly":{"remaining_percent":40,"resets_at":"2026-10-05T00:00:00Z"}}}`)},
			want: proto.UsageInfo{Windows: []proto.UsageWindow{
				{Label: "session", UsedPct: 25, Resets: unix("2026-10-01T07:00:00Z")},
				{Label: "week", UsedPct: 60, Resets: unix("2026-10-05T00:00:00Z")},
			}}},
		{id: "poe", routes: []route{get("/usage/current_balance", `{"current_point_balance":1500}`)},
			want: proto.UsageInfo{Windows: []proto.UsageWindow{{Label: "points", UsedPct: -1, Used: 1500}}}},
		{id: "novita-ai", routes: []route{get("/openapi/v1/billing/balance/detail",
			`{"availableBalance":"1000000","cashBalance":"1000000","creditLimit":"0","pendingCharges":"0","outstandingInvoices":"0"}`)},
			want: proto.UsageInfo{Windows: []proto.UsageWindow{{Label: "balance", UsedPct: -1, Used: 100, Unit: "$"}}}},
		{id: "synthetic", routes: []route{get("/v2/quotas", `{"subscription":{"limit":135,"requests":27,"renewsAt":"2025-09-21T14:36:14.288Z"}}`)},
			want: proto.UsageInfo{Windows: []proto.UsageWindow{
				{Label: "subscription", UsedPct: 20, Used: 27, Limit: 135, Unit: "requests", Resets: unix("2025-09-21T14:36:14Z")},
			}}},
		{id: "synthetic", name: "weekly credits", routes: []route{get("/v2/quotas", `{"subscription":{"limit":0,"requests":0},
			"weeklyTokenLimit":{"percentRemaining":12,"nextRegenAt":"2026-12-15T15:22:00Z"},
			"rollingFiveHourLimit":{"remaining":150,"max":200,"limited":false,"nextTickAt":"2026-12-15T12:15:00Z","tickPercent":0.05}}`)},
			want: proto.UsageInfo{Windows: []proto.UsageWindow{
				{Label: "5h", UsedPct: 25, Used: 50, Limit: 200, Unit: "requests", Resets: unix("2026-12-15T12:15:00Z")},
				{Label: "week", UsedPct: 88, Resets: unix("2026-12-15T15:22:00Z")},
			}}},
		{id: "synthetic", name: "plan weekly limit", routes: []route{get("/v2/quotas", `{"planWeeklyLimit":{"percentRemaining":7.615,"nextRegenPercent":2}}`)},
			want: proto.UsageInfo{Windows: []proto.UsageWindow{{Label: "week", UsedPct: 92.39}}}},
		{id: "venice", routes: []route{
			get("/api/v1/api_keys/rate_limits", `{"data":{"accessPermitted":true,"apiTier":{"id":"paid","isCharged":true},
				"balances":{"USD":50.23,"DIEM":100.023},"nextEpochBegins":"2025-05-07T00:00:00.000Z"}}`),
			get("/api/v1/billing/balance", `{"canConsume":true,"consumptionCurrency":"DIEM",
				"balances":{"diem":90.5,"usd":25,"bundledCredits":10,"earnedCredits":5},"diemEpochAllocation":100}`),
		}, want: proto.UsageInfo{Plan: "Paid", Windows: []proto.UsageWindow{
			{Label: "diem epoch", UsedPct: 9.5, Used: 9.5, Limit: 100, Unit: "DIEM", Resets: unix("2025-05-07T00:00:00Z")},
			{Label: "balance", UsedPct: -1, Used: 25, Unit: "$"},
			{Label: "credits", UsedPct: -1, Used: 10, Unit: "$"},
		}}},
		{id: "venice", name: "inference key", routes: []route{
			get("/api/v1/api_keys/rate_limits", `{"data":{"apiTier":{"id":"paid"},"balances":{"USD":50.23}}}`),
			{method: "GET", path: "/api/v1/billing/balance", header: hdr, status: 401},
		}, want: proto.UsageInfo{Plan: "Paid", Windows: []proto.UsageWindow{{Label: "balance", UsedPct: -1, Used: 50.23, Unit: "$"}}}},
		{id: "nano-gpt", routes: []route{
			{method: "POST", path: "/api/check-balance", header: map[string]string{"x-api-key": testKey, "Authorization": ""},
				reply: `{"usd_balance":"129.46956147","nano_balance":"26.71801147","nanoDepositAddress":"nano_x"}`},
			{method: "GET", path: "/api/subscription/v1/usage", header: map[string]string{"x-api-key": testKey}, reply: `{"active":true,"state":"active",
				"limits":{"dailyInputTokens":1000000,"weeklyInputTokens":5000000},
				"dailyInputTokens":{"used":120000,"remaining":880000,"percentUsed":0.12,"resetAt":1765000000000},
				"weeklyInputTokens":{"used":6000000,"remaining":0,"percentUsed":1.2,"resetAt":1765500000000}}`},
		}, want: proto.UsageInfo{Windows: []proto.UsageWindow{
			{Label: "day", UsedPct: 12, Used: 120000, Limit: 1000000, Unit: "tokens", Resets: 1765000000},
			{Label: "week", UsedPct: 100, Used: 6000000, Limit: 5000000, Unit: "tokens", Resets: 1765500000},
			{Label: "balance", UsedPct: -1, Used: 129.46956147, Unit: "$"},
		}}},
		{id: "nano-gpt", name: "degraded", routes: []route{
			{method: "POST", path: "/api/check-balance", reply: `{"usd_balance":"5"}`},
			{method: "GET", path: "/api/subscription/v1/usage", reply: `{"active":true,
				"limits":{"dailyInputTokens":1000000,"weeklyInputTokens":5000000},
				"dailyInputTokens":{"used":null,"remaining":null,"percentUsed":null,"resetAt":null,"degraded":true},
				"weeklyInputTokens":{"used":null,"remaining":null,"percentUsed":0.25,"resetAt":1765500000000}}`},
		}, want: proto.UsageInfo{Windows: []proto.UsageWindow{
			{Label: "week", UsedPct: 25, Used: 1250000, Limit: 5000000, Unit: "tokens", Resets: 1765500000},
			{Label: "balance", UsedPct: -1, Used: 5, Unit: "$"},
		}}},
	} {
		t.Run(cmp.Or(tc.id+" "+tc.name, tc.id), func(t *testing.T) {
			store, cat := setup(t)
			set(t, store, tc.id, credential(testKey))
			u, _ := url.Parse(origSources[tc.id].base)
			s := keySources[tc.id]
			s.base = serve(t, tc.routes...).URL + u.Path
			keySources[tc.id] = s
			tc.want.Provider, tc.want.Name = tc.id, cat.Provider(tc.id).Name
			check(t, Fetch(context.Background(), store, cat), []proto.UsageInfo{tc.want})
		})
	}
}

func credential(key string) auth.Credential { return auth.Credential{Type: "api_key", Key: key} }

func TestSharedEnvKey(t *testing.T) {
	store, cat := setup(t)
	t.Setenv("MOONSHOT_API_KEY", "sk-env")
	ok := serve(t, route{method: "GET", path: "/v1/users/me/balance", header: map[string]string{"Authorization": "Bearer sk-env"},
		reply: `{"code":0,"data":{"available_balance":5},"status":true}`})
	other := serve(t, route{method: "GET", path: "/v1/users/me/balance", status: 401, reply: `{"error":{"message":"Invalid Authentication"}}`})
	keySources["moonshotai"] = keySource{ok.URL + "/v1", keySources["moonshotai"].fetch}
	keySources["moonshotai-cn"] = keySource{other.URL + "/v1", keySources["moonshotai-cn"].fetch}
	want := proto.UsageInfo{Provider: "moonshotai", Name: "Moonshot AI", Windows: []proto.UsageWindow{{Label: "balance", UsedPct: -1, Used: 5, Unit: "$"}}}
	// The environment key belongs to the .ai platform: the .cn host's refusal is not news.
	check(t, Fetch(context.Background(), store, cat), []proto.UsageInfo{want})

	// A key saved for the .cn platform that the host refuses is.
	set(t, store, "moonshotai-cn", credential("sk-cn"))
	check(t, Fetch(context.Background(), store, cat), []proto.UsageInfo{want,
		{Provider: "moonshotai-cn", Name: "Moonshot AI (China)", Error: "key rejected (HTTP 401)"}})
}

func TestEnvKeyWithoutPlan(t *testing.T) {
	store, cat := setup(t)
	var calls atomic.Int32
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		io.WriteString(w, `{}`)
	}))
	defer empty.Close()
	for _, id := range []string{"kimi-code-plan-cn", "kimi-code-plan-global"} {
		env := cat.Provider(id).Env
		if len(env) == 0 {
			t.Fatalf("%s: no key variable", id)
		}
		t.Setenv(env[0], "sk-env")
		keySources[id] = keySource{empty.URL + "/coding/v1", keySources[id].fetch}
	}
	// A key with nothing to meter says nothing when it only comes from the environment.
	check(t, Fetch(context.Background(), store, cat), nil)
	if calls.Load() != 2 {
		t.Fatalf("%d requests, want 2", calls.Load())
	}
}

func TestOrderAndFailures(t *testing.T) {
	store, cat := setup(t)
	set(t, store, "github-copilot", auth.Credential{Type: "oauth", Access: "cop", Refresh: "gho"})
	set(t, store, "poe", credential("p"))
	set(t, store, "anthropic", auth.Credential{Type: "oauth", Access: "at"})
	set(t, store, "openai-codex", credential("sk")) // an API key is not a ChatGPT sign-in
	set(t, store, "deepseek", credential("d"))
	t.Setenv("STEPFUN_API_KEY", "sk-step") // both StepFun hosts fail with 500: shown
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(502) }))
	defer down.Close()
	claudeUsageURL, claudeProfileURL, copilotUserURL = down.URL, down.URL, down.URL
	for id, s := range keySources {
		s.base = down.URL
		keySources[id] = s
	}
	got := Fetch(context.Background(), store, cat)
	fail := "usage request failed (HTTP 502)"
	check(t, got, []proto.UsageInfo{
		{Provider: "anthropic", Name: "Claude", Error: fail},
		{Provider: "github-copilot", Name: "Copilot", Error: fail},
		{Provider: "deepseek", Name: "DeepSeek", Error: fail},
		{Provider: "poe", Name: "Poe", Error: fail},
		{Provider: "stepfun", Name: "StepFun (China)", Error: fail},
		{Provider: "stepfun-ai", Name: "StepFun (Global)", Error: fail},
	})
}

func TestTimeout(t *testing.T) {
	store, cat := setup(t)
	set(t, store, "poe", credential("p"))
	release := make(chan struct{})
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-release }))
	defer slow.Close()
	defer close(release)
	keySources["poe"] = keySource{slow.URL, keySources["poe"].fetch}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	check(t, Fetch(ctx, store, cat), []proto.UsageInfo{{Provider: "poe", Name: "Poe", Error: "timed out"}})
}
