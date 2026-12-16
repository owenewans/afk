package usage

import (
	"cmp"
	"context"

	"github.com/owenewans/afk/internal/auth"
	"github.com/owenewans/afk/internal/catalog"
	"github.com/owenewans/afk/internal/llm"
	"github.com/owenewans/afk/internal/proto"
)

// GitHub Copilot quotas from the endpoint VS Code reads. It wants the GitHub
// OAuth token (stored as the refresh token), not the short-lived Copilot one.
var copilotUserURL = "https://api.github.com/copilot_internal/user"

// Plan names as VS Code's getChatEntitlement picks them: the access SKU
// first (a Free account reports copilot_plan "individual" too), then the plan.
var (
	copilotSKUs  = map[string]string{"free_limited_copilot": "Free", "free_educational_quota": "Education"}
	copilotPlans = map[string]string{"individual_edu": "Education", "individual": "Pro", "individual_pro": "Pro+", "individual_max": "Max"}
)

func copilot(ctx context.Context, _ *auth.Store, _ *catalog.Catalog, c auth.Credential) proto.UsageInfo {
	if c.Refresh == "" {
		return proto.UsageInfo{Error: "no GitHub token: sign in again with /login"}
	}
	hdr := bearer(c.Refresh)
	hdr["User-Agent"] = llm.CopilotUserAgent()
	b, err := call(ctx, "GET", copilotUserURL, hdr, nil)
	if err != nil {
		const none = "no Copilot access for this account"
		return proto.UsageInfo{Error: errFor(err, map[int]string{401: "GitHub sign-in expired: run /login", 403: none, 404: none})}
	}
	plan := b.str("copilot_plan")
	u := proto.UsageInfo{Plan: cmp.Or(copilotSKUs[b.str("access_type_sku")], copilotPlans[plan], title(plan))}
	reset := b.stamp("quota_reset_date_utc", "quota_reset_date", "limited_user_reset_date")
	snaps := b.sub("quota_snapshots")
	// The legacy Free payload has no snapshots: monthly_quotas is the
	// allowance, limited_user_quotas what is left of it.
	monthly, remain := b.sub("monthly_quotas"), b.sub("limited_user_quotas")
	for _, q := range []struct{ key, label string }{{"premium_interactions", "premium"}, {"chat", "chat"}, {"completions", "completions"}} {
		s := snaps.sub(q.key)
		if s == nil {
			if ent := monthly.f(q.key); ent > 0 {
				if rem, ok := remain.num(q.key); ok {
					used := max(0, ent-rem)
					u.Windows = append(u.Windows, proto.UsageWindow{Label: q.label, UsedPct: ratio(used, ent), Used: used, Limit: ent,
						Unit: "requests", Resets: reset})
				}
			}
			continue
		}
		ent := s.f("entitlement")
		if s.is("unlimited") || ent <= 0 {
			continue
		}
		w := proto.UsageWindow{Label: q.label, Limit: ent, Unit: "requests", Resets: cmp.Or(s.stamp("quota_reset_at"), reset)}
		left, hasPct := s.num("percent_remaining")
		if hasPct {
			w.UsedPct, w.Used = pct(100-left), max(0, ent*(1-left/100))
		}
		if rem, ok := s.num("remaining", "quota_remaining"); ok {
			w.Used = max(0, ent-rem)
		}
		if !hasPct {
			w.UsedPct = ratio(w.Used, ent)
		}
		if o := s.f("overage_count"); o > 0 {
			w.Used, w.UsedPct = ent+o, 100
		}
		u.Windows = append(u.Windows, w)
	}
	return u
}
