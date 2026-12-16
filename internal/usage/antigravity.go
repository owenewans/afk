package usage

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/owenewans/afk/internal/auth"
	"github.com/owenewans/afk/internal/catalog"
	"github.com/owenewans/afk/internal/llm"
	"github.com/owenewans/afk/internal/proto"
)

// Antigravity quotas from Cloud Code: retrieveUserQuotaSummary for the
// windows (fetchAvailableModels when that is missing), loadCodeAssist for
// the tier and the Google One AI credit balance.
var antigravityURL = "https://daily-cloudcode-pa.googleapis.com"

func antigravity(ctx context.Context, store *auth.Store, _ *catalog.Catalog, _ auth.Credential) proto.UsageInfo {
	a, err := store.Resolve(ctx, "antigravity", nil)
	if err != nil {
		return proto.UsageInfo{Error: err.Error()}
	}
	c, _ := store.Get("antigravity") // Resolve does not pass Extra on
	project := c.Extra["project"]
	if project == "" {
		return proto.UsageInfo{Error: "no Cloud Code project; sign in to Antigravity again"}
	}
	hdr := bearer(a.Bearer)
	hdr["User-Agent"] = llm.AntigravityUserAgent

	type tier struct {
		plan    string
		credits []proto.UsageWindow
	}
	tc := make(chan tier, 1)
	go func() {
		// With the project, as the Hub's second pass: a reply without it can
		// leave out paidTier, so the plan and credits.
		body := map[string]any{"metadata": map[string]string{"ideType": "ANTIGRAVITY"}, "mode": "FULL_ELIGIBILITY_CHECK"}
		if p := agProject(project); p != "" {
			body["cloudaicompanionProject"] = p
		}
		b, err := call(ctx, "POST", antigravityURL+"/v1internal:loadCodeAssist", hdr, body)
		if err != nil {
			tc <- tier{}
			return
		}
		tc <- tier{agPlan(b), agCredits(b)}
	}()

	b, err := call(ctx, "POST", antigravityURL+"/v1internal:retrieveUserQuotaSummary", hdr, map[string]string{"project": project})
	if e := b.sub("error"); err == nil && e != nil { // an error inside a 200
		err = &errHTTP{code: int(e.f("code")), body: b}
	}
	var ws []proto.UsageWindow
	if err == nil {
		if ws = agBuckets(b); len(ws) == 0 {
			err = errors.New("no quota data")
		}
	}
	var h *errHTTP
	if errors.As(err, &h) && h.code == 404 {
		body := map[string]string{}
		if !agLocalProject[project] {
			body["project"] = project
		}
		if m, merr := call(ctx, "POST", antigravityURL+"/v1internal:fetchAvailableModels", hdr, body); merr == nil {
			if mw := agModels(m); len(mw) > 0 {
				ws, err = mw, nil
			}
		}
	}
	t := <-tc
	u := proto.UsageInfo{Plan: t.plan}
	if err != nil {
		u.Error = agErr(err)
		return u
	}
	u.Windows = append(ws, t.credits...)
	return u
}

// agLocalProject are placeholder ids (CLIProxyAPI IsLocalAntigravityProjectID).
var agLocalProject = map[string]bool{"outside-of-project": true, "default-cli-project": true, "agy-sobi-project": true}

// agProject is the project id loadCodeAssist takes (CLIProxyAPI
// NormalizeQuotaProjectID): no "projects/" prefix, "" for a placeholder.
func agProject(id string) string {
	id = strings.TrimSpace(id)
	if len(id) >= len("projects/") && strings.EqualFold(id[:len("projects/")], "projects/") {
		id = id[len("projects/"):]
	}
	if id == "" || agLocalProject[strings.ToLower(id)] || strings.ContainsFunc(id, func(r rune) bool {
		return r == '/' || unicode.IsSpace(r) || unicode.IsControl(r)
	}) {
		return ""
	}
	return id
}

func agErr(err error) string {
	var h *errHTTP
	if !errors.As(err, &h) {
		return errText(err)
	}
	msg := fmt.Sprintf("quota request failed (HTTP %d)", h.code)
	if m := h.body.sub("error").str("message"); m != "" {
		msg += ": " + trunc(m, 200)
	}
	return msg
}

// agBuckets makes one window per group bucket, 5h before week in a group.
func agBuckets(b obj) []proto.UsageWindow {
	var ws []proto.UsageWindow
	for _, g := range b.list("groups") {
		group := agGroup(g.str("displayName", "display_name", "name"))
		type ranked struct {
			w    proto.UsageWindow
			rank int
		}
		var gw []ranked
		for _, k := range g.list("buckets") {
			if k == nil || k.is("disabled") {
				continue
			}
			w := proto.UsageWindow{Resets: k.stamp("resetTime", "reset_time")}
			if f, ok := k.num("remainingFraction", "remaining_fraction"); ok {
				w.UsedPct = pct((1 - min(1, max(0, f))) * 100)
			} else if n, ok := k.num("remainingAmount", "remaining_amount"); ok {
				w.UsedPct, w.Used, w.Unit = -1, n, "requests"
			} else if w.Resets > 0 {
				w.UsedPct = 100 // proto3 JSON leaves out a zero fraction
			} else {
				continue
			}
			suffix := agWindow(k.str("window"), k.str("displayName", "display_name", "name"))
			w.Label = group
			if suffix != "" && suffix != group {
				w.Label += " " + suffix
			}
			rank := 2
			switch suffix {
			case "5h":
				rank = 0
			case "week":
				rank = 1
			}
			gw = append(gw, ranked{w, rank})
		}
		sort.SliceStable(gw, func(i, j int) bool { return gw[i].rank < gw[j].rank })
		for _, r := range gw {
			ws = append(ws, r.w)
		}
	}
	return ws
}

// agGroup is agy-pool's shortenGroupName, lowercased.
func agGroup(name string) string {
	l := strings.ToLower(strings.TrimSpace(name))
	switch l {
	case "gemini models":
		return "gemini"
	case "claude and gpt models":
		return "claude/gpt"
	case "gemini 4 argon":
		return "argon"
	case "":
		return "quota"
	}
	return strings.TrimSpace(strings.TrimSuffix(l, " models"))
}

func agWindow(window, name string) string {
	w, n := strings.ToLower(strings.TrimSpace(window)), strings.ToLower(strings.TrimSpace(name))
	switch {
	case w == "5h" || w == "five-hour" || strings.HasPrefix(n, "five hour"):
		return "5h"
	case w == "weekly" || strings.Contains(n, "weekly"):
		return "week"
	case w == "daily":
		return "day"
	case w != "":
		return w
	}
	n = strings.TrimSuffix(strings.TrimSuffix(n, " remaining"), " limit")
	return strings.TrimSpace(n)
}

// agPlan follows agy-pool: paid tier name, current tier name, then their ids.
func agPlan(b obj) string {
	paid, cur := b.sub("paidTier", "paid_tier"), b.sub("currentTier", "current_tier")
	return cmp.Or(paid.str("name"), cur.str("name"), paid.str("id"), cur.str("id"))
}

func agCredits(b obj) []proto.UsageWindow {
	var ws []proto.UsageWindow
	for _, c := range b.sub("paidTier", "paid_tier").list("availableCredits", "available_credits") {
		if !strings.EqualFold(c.str("creditType", "credit_type"), "GOOGLE_ONE_AI") {
			continue
		}
		if v, ok := c.num("creditAmount", "credit_amount"); ok {
			ws = append(ws, balance("credits", v, ""))
		}
	}
	return ws
}

// agModels reads per-model quotaInfo. Models of one family share a quota,
// so equal (family, fraction, reset) collapse into one window.
func agModels(b obj) []proto.UsageWindow {
	models := b.sub("models")
	type key struct {
		label string
		used  float64
		reset int64
	}
	seen := map[key]bool{}
	var ws []proto.UsageWindow
	for _, id := range slices.Sorted(maps.Keys(models)) {
		m := models.sub(id)
		q := m.sub("quotaInfo", "quota_info")
		if q == nil || m.is("disabled") || m.is("isInternal") || (m.has("available") && !m.is("available")) {
			continue
		}
		reset := q.stamp("resetTime", "reset_time")
		f, ok := q.num("remainingFraction", "remaining_fraction")
		if !ok && reset == 0 {
			continue
		}
		k := key{agFamily(id, m.str("displayName")), pct((1 - min(1, max(0, f))) * 100), reset}
		if seen[k] {
			continue
		}
		seen[k] = true
		ws = append(ws, proto.UsageWindow{Label: k.label, UsedPct: k.used, Resets: k.reset})
	}
	sort.SliceStable(ws, func(i, j int) bool { return ws[i].Label < ws[j].Label })
	return ws
}

func agFamily(id, name string) string {
	switch l := strings.ToLower(id); {
	case strings.HasPrefix(l, "gemini"):
		return "gemini"
	case strings.HasPrefix(l, "claude"), strings.HasPrefix(l, "gpt"):
		return "claude/gpt"
	}
	return strings.ToLower(cmp.Or(name, id))
}
