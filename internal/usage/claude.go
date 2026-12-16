package usage

import (
	"cmp"
	"context"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/owenewans/afk/internal/auth"
	"github.com/owenewans/afk/internal/catalog"
	"github.com/owenewans/afk/internal/llm"
	"github.com/owenewans/afk/internal/proto"
)

// Claude Pro/Max limits, as the bb account pool reads them: the OAuth usage
// endpoint, plus the profile for the plan name.
var (
	claudeUsageURL   = "https://api.anthropic.com/api/oauth/usage"
	claudeProfileURL = "https://api.anthropic.com/api/oauth/profile"
)

var claudeKeys = []struct{ key, label string }{
	{"five_hour", "5h"},
	{"seven_day", "week"},
	{"seven_day_opus", "opus week"},
	{"seven_day_sonnet", "sonnet week"},
	{"seven_day_fable", "fable week"},
	{"seven_day_haiku", "haiku week"},
	{"seven_day_oauth_apps", "apps week"},
	{"seven_day_cowork", "cowork week"},
	{"seven_day_overage_included", "overage week"},
}

func claude(ctx context.Context, store *auth.Store, _ *catalog.Catalog, _ auth.Credential) proto.UsageInfo {
	a, err := store.Resolve(ctx, "anthropic", nil)
	if err != nil {
		return proto.UsageInfo{Error: err.Error()}
	}
	hdr := bearer(a.Bearer)
	hdr["anthropic-beta"] = "oauth-2025-04-20"
	hdr["User-Agent"] = llm.ClaudeCLIUserAgent
	plan := make(chan string, 1)
	go func() {
		p, err := call(ctx, "GET", claudeProfileURL, hdr, nil)
		if err != nil {
			plan <- ""
			return
		}
		plan <- claudePlan(p)
	}()
	b, err := call(ctx, "GET", claudeUsageURL, hdr, nil)
	u := proto.UsageInfo{Plan: <-plan}
	if err != nil {
		u.Error = errFor(err, map[int]string{
			401: "sign in again (/login)",
			403: "this sign-in cannot read usage (no user:profile scope)",
			429: "usage endpoint rate-limited, try again later",
		})
		return u
	}
	if u.Windows = claudeWindows(b); len(u.Windows) == 0 {
		u.Error = "no usage data"
	}
	return u
}

func claudeWindows(b obj) []proto.UsageWindow {
	var ws []proto.UsageWindow
	seen := map[string]bool{}
	add := func(label string, w obj) {
		p, ok := w.num("utilization", "used_percentage", "usedPercentage", "percent")
		if !ok || seen[label] {
			return
		}
		seen[label] = true
		ws = append(ws, proto.UsageWindow{Label: label, UsedPct: pct(p), Resets: w.stamp("resets_at", "reset_at", "resetAt")})
	}
	limits := b.list("limits")
	kind := func(k string) obj { // classify limits[] rows on kind, never on a label
		for _, l := range limits {
			if l.str("kind") == k {
				return l
			}
		}
		return nil
	}

	known := map[string]bool{}
	for _, k := range claudeKeys {
		known[k.key] = true
		w := b.sub(k.key)
		if w == nil && k.key == "five_hour" {
			w = kind("session")
		}
		if w == nil && k.key == "seven_day" {
			w = kind("weekly_all")
		}
		add(k.label, w)
	}
	var other []string
	for k := range b {
		if strings.HasPrefix(k, "seven_day_") && !known[k] {
			other = append(other, k)
		}
	}
	sort.Strings(other)
	for _, k := range other {
		add(strings.ReplaceAll(strings.TrimPrefix(k, "seven_day_"), "_", " ")+" week", b.sub(k))
	}

	// Per-model weekly meters; a seven_day_<model> key above wins.
	scoped := false
	for _, l := range limits {
		model := l.sub("scope").sub("model").str("display_name")
		if l.str("kind") == "weekly_scoped" || (l.str("group") == "weekly" && model != "") {
			scoped = true
			if model != "" {
				add(strings.ToLower(model)+" week", l)
			}
		}
	}
	if !scoped {
		for _, m := range b.list("model_scoped") {
			if n := m.str("display_name"); n != "" {
				add(strings.ToLower(n)+" week", m)
			}
		}
	}

	// Paid overage ("usage credits") in minor units (decimal_places, 2 by
	// default); monthly, no reset given. A null monthly_limit is uncapped
	// (Claude Code shows "Unlimited"): only the spend is known.
	if e := b.sub("extra_usage"); e.is("is_enabled") {
		dp, ok := e.num("decimal_places")
		if !ok || dp < 0 || dp > 8 {
			dp = 2
		}
		div, unit := math.Pow(10, math.Round(dp)), "$"
		if c := strings.ToUpper(e.str("currency")); c != "" {
			unit = currency(c)
		}
		used, hasUsed := e.num("used_credits")
		used /= div
		if limit := e.f("monthly_limit") / div; limit > 0 {
			p, ok := e.num("utilization")
			if ok {
				p = pct(p)
			} else {
				p = ratio(used, limit)
			}
			ws = append(ws, proto.UsageWindow{Label: "extra", UsedPct: p, Used: used, Limit: limit, Unit: unit})
		} else if hasUsed {
			ws = append(ws, proto.UsageWindow{Label: "extra spent", UsedPct: -1, Used: used, Unit: unit})
		}
	}
	return ws
}

// claudePlan is bb's rule (Max, Pro, else the subscription or organization
// type) plus the rate-limit tier multiplier: "default_claude_max_20x" gives
// "Max 20x".
func claudePlan(p obj) string {
	acc, org := p.sub("account"), p.sub("organization")
	var plan string
	switch {
	case acc.is("has_claude_max"):
		plan = "max"
	case acc.is("has_claude_pro"):
		plan = "pro"
	default:
		plan = cmp.Or(acc.str("subscription_type"), org.str("organization_type"))
	}
	plan = title(strings.TrimPrefix(strings.ToLower(plan), "claude_"))
	tier := cmp.Or(acc.str("rate_limit_tier"), org.str("rate_limit_tier"))
	if i := strings.LastIndexByte(tier, '_'); plan != "" && i >= 0 {
		if m, ok := strings.CutSuffix(tier[i+1:], "x"); ok {
			if _, err := strconv.Atoi(m); err == nil {
				plan += " " + m + "x"
			}
		}
	}
	return plan
}
