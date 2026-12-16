package usage

import (
	"cmp"
	"context"
	"strings"

	"github.com/owenewans/afk/internal/auth"
	"github.com/owenewans/afk/internal/catalog"
	"github.com/owenewans/afk/internal/llm"
	"github.com/owenewans/afk/internal/proto"
)

// ChatGPT (Codex) limits: the rate-limit status the official client reads
// from {base}/wham/usage (codex-rs backend-client), base being the endpoint
// chat goes to.
const codexBase = "https://chatgpt.com/backend-api"

// codexUsageURL, when set, is used as is (tests).
var codexUsageURL string

const maxCodexExtra = 8 // per-model meters shown (CLIProxyAPI's cap)

var codexPlans = map[string]string{"edu": "Education", "prolite": "Pro Lite", "promax": "Pro Max"}

func codex(ctx context.Context, store *auth.Store, cat *catalog.Catalog, _ auth.Credential) proto.UsageInfo {
	a, err := store.Resolve(ctx, "openai-codex", nil)
	if err != nil {
		return proto.UsageInfo{Error: err.Error()}
	}
	hdr := bearer(a.Bearer)
	hdr["User-Agent"] = llm.CodexUserAgent
	hdr["originator"] = llm.CodexOriginator
	for k, v := range a.Header { // chatgpt-account-id
		if v != "" {
			hdr[k] = v
		}
	}
	b, err := call(ctx, "GET", codexURL(a.BaseURL, cat), hdr, nil)
	if err != nil {
		const expired = "ChatGPT sign-in expired or revoked: run /login"
		return proto.UsageInfo{Error: errFor(err, map[int]string{401: expired, 403: expired})}
	}
	plan := b.str("plan_type")
	u := proto.UsageInfo{Plan: cmp.Or(codexPlans[plan], title(plan))}
	u.Windows = codexWindows("", b.sub("rate_limit"))
	for i, x := range b.list("additional_rate_limits") {
		if i == maxCodexExtra {
			break
		}
		name := strings.ToLower(cmp.Or(x.str("limit_name"), x.str("metered_feature")))
		u.Windows = append(u.Windows, codexWindows(name, x.sub("rate_limit"))...)
	}
	// Purchased credits: a balance.
	if c := b.sub("credits"); c != nil && !c.is("unlimited") {
		if v, ok := c.num("balance"); ok && (c.is("has_credits") || v > 0) {
			u.Windows = append(u.Windows, balance("credits", v, ""))
		}
	}
	// Workspace spend cap; codex-rs drops units other than credit and usd.
	if l := b.sub("spend_control").sub("individual_limit"); l != nil {
		if unit := l.str("unit"); unit == "" || unit == "credit" || unit == "usd" {
			used, limit := l.f("used"), l.f("limit")
			p, ok := l.num("used_percent")
			if ok {
				p = pct(p)
			} else {
				p = ratio(used, limit)
			}
			cur := "credits"
			if unit == "usd" {
				cur = "$"
			}
			u.Windows = append(u.Windows, proto.UsageWindow{Label: "spend limit", UsedPct: p, Used: used, Limit: limit, Unit: cur,
				Resets: l.until([]string{"reset_at"}, []string{"reset_after_seconds"})})
		}
	}
	return u
}

// codexURL is the usage URL for the login's base URL, else the first
// openai-codex endpoint in the catalog (a user override included), with the
// codex-rs rules: a bare chatgpt.com or chat.openai.com base gains
// /backend-api; a base with /backend-api uses /wham/usage, any other
// /api/codex/usage.
func codexURL(base string, cat *catalog.Catalog) string {
	if codexUsageURL != "" {
		return codexUsageURL
	}
	if base == "" && cat != nil {
		if p := cat.Provider("openai-codex"); p != nil {
		find:
			for _, m := range p.Models {
				for _, e := range m.Endpoints {
					if e.API == "openai-codex" && e.BaseURL != "" {
						base = e.BaseURL
						break find
					}
				}
			}
		}
	}
	base = strings.TrimRight(cmp.Or(strings.TrimSpace(base), codexBase), "/")
	if (strings.HasPrefix(base, "https://chatgpt.com") || strings.HasPrefix(base, "https://chat.openai.com")) &&
		!strings.Contains(base, "/backend-api") {
		base += "/backend-api"
	}
	if strings.Contains(base, "/backend-api") {
		return base + "/wham/usage"
	}
	return base + "/api/codex/usage"
}

// codexWindows maps primary_window and secondary_window. The window length
// names them: a primary window is not always 5h.
func codexWindows(prefix string, rl obj) []proto.UsageWindow {
	var ws []proto.UsageWindow
	for _, w := range []obj{rl.sub("primary_window"), rl.sub("secondary_window")} {
		used, ok := w.num("used_percent")
		if !ok {
			continue
		}
		secs := w.f("limit_window_seconds")
		resets := w.until([]string{"reset_at"}, []string{"reset_after_seconds"})
		if secs <= 0 && resets == 0 {
			continue
		}
		label := cmp.Or(span(secs), "limit")
		if prefix != "" {
			label = prefix + " " + label
		}
		ws = append(ws, proto.UsageWindow{Label: label, UsedPct: pct(used), Resets: resets})
	}
	return ws
}
