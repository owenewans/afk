package usage

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/owenewans/afk/internal/proto"
)

// fetcher reads one API-key provider's limits or balance; base is the
// keySource base URL.
type fetcher func(ctx context.Context, base, key string) (plan string, ws []proto.UsageWindow, err error)

type keySource struct {
	base  string
	fetch fetcher
}

// keySources are the API-key providers with a documented usage or balance
// endpoint, by catalog id. Ids that share an environment variable each ask
// their own host; a key the host rejects is skipped (see Fetch).
var keySources = map[string]keySource{
	"deepseek":               {"https://api.deepseek.com", deepseek},
	"kimi-code-plan-cn":      {"https://api.kimi.com/coding/v1", kimi},
	"kimi-code-plan-global":  {"https://api.kimi.ai/coding/v1", kimi},
	"minimax-cn-coding-plan": {"https://api.minimax.cn", minimax},
	"minimax-coding-plan":    {"https://api.minimax.io", minimax},
	"moonshotai":             {"https://api.moonshot.ai/v1", moonshot("$")},
	"moonshotai-cn":          {"https://api.moonshot.cn/v1", moonshot("¥")},
	"nano-gpt":               {"https://nano-gpt.com/api", nanogpt},
	"novita-ai":              {"https://api.novita.ai", novita},
	"ollama-cloud":           {"https://ollama.com", ollama},
	"openrouter":             {"https://openrouter.ai/api/v1", openrouter},
	"poe":                    {"https://api.poe.com", poe},
	"siliconflow":            {"https://api.siliconflow.com/v1", siliconflow("$")},
	"siliconflow-cn":         {"https://api.siliconflow.cn/v1", siliconflow("¥")},
	"stepfun":                {"https://api.stepfun.com/v1", stepfun("¥")},
	"stepfun-ai":             {"https://api.stepfun.ai/v1", stepfun("$")},
	"synthetic":              {"https://api.synthetic.new", synthetic},
	"venice":                 {"https://api.venice.ai/api/v1", venice},
	"vercel":                 {"https://ai-gateway.vercel.sh/v1", vercel},
	"zai-coding-plan":        {"https://api.z.ai", zai},
	"zhipuai-coding-plan":    {"https://open.bigmodel.cn", zai},
}

// OpenRouter: the key's own cap, budget and free-model allowance (/key), and
// the account credits when the key may read them (/credits).
func openrouter(ctx context.Context, base, key string) (string, []proto.UsageWindow, error) {
	b, err := call(ctx, "GET", base+"/key", bearer(key), nil)
	if err != nil {
		return "", nil, err
	}
	d := b.sub("data")
	var ws []proto.UsageWindow
	if limit := d.f("limit"); limit > 0 {
		used := d.f("usage")
		if left, ok := d.num("limit_remaining"); ok {
			used = limit - left
		}
		period := d.str("limit_reset")
		label := map[string]string{"daily": "day", "weekly": "week", "monthly": "month"}[period]
		ws = append(ws, proto.UsageWindow{Label: cmp.Or(label, "key limit"), UsedPct: ratio(used, limit), Used: used, Limit: limit,
			Unit: "$", Resets: nextPeriod(period)})
	}
	// The budget layer that blocks first. When that is the key's own limit
	// (scope key_limit), the row above already shows it.
	if e := d.sub("effective_budget"); e.f("limit_usd") > 0 && !(e.str("scope") == "key_limit" && len(ws) > 0) {
		used, limit := e.f("spend_usd"), e.f("limit_usd")
		label := "budget"
		switch e.str("scope") {
		case "workspace":
			label = "workspace budget"
		case "workspace_default_member", "workspace_default_key", "member", "api_key":
			label = "guardrail"
		}
		ws = append(ws, proto.UsageWindow{Label: label, UsedPct: ratio(used, limit), Used: used, Limit: limit, Unit: "$",
			Resets: e.stamp("resets_at")})
	}
	if f := d.sub("free_model_daily_requests"); f.f("limit") > 0 {
		used, limit := f.f("used"), f.f("limit")
		ws = append(ws, proto.UsageWindow{Label: "free/day", UsedPct: ratio(used, limit), Used: used, Limit: limit, Unit: "requests",
			Resets: nextPeriod("daily")})
	}
	// Needs a management key; others get 403, which is not worth showing.
	if c, err := call(ctx, "GET", base+"/credits", bearer(key), nil); err == nil {
		if cd := c.sub("data"); cd.f("total_credits") > 0 {
			used, total := cd.f("total_usage"), cd.f("total_credits")
			ws = append(ws, proto.UsageWindow{Label: "credits", UsedPct: ratio(used, total), Used: used, Limit: total, Unit: "$"})
		}
	}
	plan := ""
	if d.is("is_free_tier") {
		plan = "Free tier"
	}
	return plan, ws, nil
}

// nextPeriod is when an OpenRouter limit_reset period ends (UTC; weeks start
// on Monday).
func nextPeriod(period string) int64 {
	t := now().UTC()
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	switch period {
	case "daily":
		return day.AddDate(0, 0, 1).Unix()
	case "weekly":
		d := (8 - int(day.Weekday())) % 7
		if d == 0 {
			d = 7
		}
		return day.AddDate(0, 0, d).Unix()
	case "monthly":
		return time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, time.UTC).Unix()
	}
	return 0
}

func deepseek(ctx context.Context, base, key string) (string, []proto.UsageWindow, error) {
	b, err := call(ctx, "GET", base+"/user/balance", bearer(key), nil)
	if err != nil {
		return "", nil, err
	}
	if b.has("is_available") && !b.is("is_available") {
		return "", nil, errors.New("insufficient balance")
	}
	infos := b.list("balance_infos")
	var ws []proto.UsageWindow
	for _, in := range infos {
		cur := in.str("currency")
		label := "balance"
		if len(infos) > 1 {
			label += " " + strings.ToLower(cur)
		}
		if v, ok := in.num("total_balance"); ok {
			ws = append(ws, balance(label, v, currency(cur)))
		}
	}
	return "", ws, nil
}

func currency(code string) string {
	switch code {
	case "CNY":
		return "¥"
	case "USD":
		return "$"
	}
	return code
}

// moonshot reads the Moonshot balance; the .ai platform bills in USD, the
// .cn one in CNY.
func moonshot(unit string) fetcher {
	return func(ctx context.Context, base, key string) (string, []proto.UsageWindow, error) {
		b, err := call(ctx, "GET", base+"/users/me/balance", bearer(key), nil)
		if err != nil {
			return "", nil, err
		}
		if c := b.f("code"); c != 0 || (b.has("status") && !b.is("status")) {
			return "", nil, fmt.Errorf("balance request failed (code %v)", c)
		}
		v, ok := b.sub("data").num("available_balance")
		if !ok {
			return "", nil, errMalformed
		}
		return "", []proto.UsageWindow{balance("balance", v, unit)}, nil
	}
}

// siliconflow reads /user/info. The docs give no currency: USD is assumed
// for .com and CNY for .cn.
func siliconflow(unit string) fetcher {
	return func(ctx context.Context, base, key string) (string, []proto.UsageWindow, error) {
		b, err := call(ctx, "GET", base+"/user/info", bearer(key), nil)
		if err != nil {
			return "", nil, err
		}
		if c, ok := b.num("code"); (ok && c != 20000) || (b.has("status") && !b.is("status")) {
			return "", nil, fmt.Errorf("balance request failed (code %v)", c)
		}
		v, ok := b.sub("data").num("totalBalance")
		if !ok {
			return "", nil, errMalformed
		}
		return "", []proto.UsageWindow{balance("balance", v, unit)}, nil
	}
}

// zai reads the GLM Coding Plan quota (Z.ai and Zhipu share the API), as the
// official usage-query plugin does: the raw key, no "Bearer".
func zai(ctx context.Context, base, key string) (string, []proto.UsageWindow, error) {
	b, err := call(ctx, "GET", base+"/api/monitor/usage/quota/limit",
		map[string]string{"Authorization": key, "Accept-Language": "en-US,en", "Content-Type": "application/json"}, nil)
	if err != nil {
		return "", nil, err
	}
	d := b.sub("data")
	if d == nil {
		d = b
	}
	if (b.has("success") && !b.is("success")) || !d.has("limits") {
		return "", nil, errNoPlan
	}
	var ws []proto.UsageWindow
	at := map[string]int{} // label -> index in ws
	for _, l := range d.list("limits") {
		win := zaiSpan(l.f("unit"), l.f("number"))
		var label, unit string
		switch l.str("type") {
		case "TOKENS_LIMIT":
			label, unit = cmp.Or(win, "limit"), "tokens"
		case "CREDIT_LIMIT":
			label, unit = cmp.Or(win, "limit"), "credits"
		case "TIME_LIMIT": // MCP tool calls, monthly
			label, unit = strings.TrimSpace("mcp "+win), "calls"
		default:
			continue
		}
		w, ok := zaiWindow(l, unit == "credits")
		if !ok {
			continue
		}
		w.Label, w.Resets = label, l.stamp("nextResetTime")
		if w.Limit > 0 {
			w.Unit = unit
		}
		// Plans metered in both tokens and credits repeat a window: keep the
		// one that binds first.
		if i, dup := at[label]; dup {
			if w.UsedPct > ws[i].UsedPct {
				ws[i] = w
			}
			continue
		}
		at[label] = len(ws)
		ws = append(ws, w)
	}
	return title(d.str("planName", "plan", "plan_type", "packageName", "level")), ws, nil
}

// zaiSpan names a Z.ai window from its unit code and count: 3 hours, 4 days,
// 5 months, 6 the week (whatever the count), as live replies read in
// oh-my-pi; 1 days (CodexBar). An unknown unit gives "".
func zaiSpan(unit, n float64) string {
	if n <= 0 {
		n = 1
	}
	switch unit {
	case 1, 4:
		return span(n * 86400)
	case 3:
		return span(n * 3600)
	case 5:
		if n == 1 {
			return "month"
		}
		return fmt.Sprintf("%gmo", n)
	case 6:
		return "week"
	}
	return ""
}

// zaiWindow reads one limits[] row: usage is the allowance, currentValue the
// spend, percentage a server-rounded integer. Credit rows prefer the exact
// currentValue/usage ratio, the others the percentage; usage minus remaining
// comes last. A row with none of these is left out.
func zaiWindow(l obj, exactFirst bool) (proto.UsageWindow, bool) {
	w := proto.UsageWindow{UsedPct: -1}
	exact := false
	if total := l.f("usage"); total > 0 {
		if cur, ok := l.num("currentValue"); ok {
			w.Used, w.Limit, exact = max(0, cur), total, true
		} else if left, ok := l.num("remaining"); ok {
			w.Used, w.Limit = max(0, total-left), total
		}
	}
	p, hasPct := l.num("percentage")
	switch {
	case exact && exactFirst, w.Limit > 0 && !hasPct:
		w.UsedPct = ratio(w.Used, w.Limit)
	case hasPct:
		w.UsedPct = pct(p)
	default:
		return w, false
	}
	return w, true
}

// minimax reads the Token Plan's 5-hour and weekly quota.
func minimax(ctx context.Context, base, key string) (string, []proto.UsageWindow, error) {
	b, err := call(ctx, "GET", base+"/backend/account/token_plan/remains_percent", bearer(key), nil)
	if err != nil {
		return "", nil, err
	}
	switch r := b.sub("base_resp"); r.f("status_code") {
	case 0:
	case 1016, 1003: // invalid key, not a plan key
		return "", nil, errNoPlan
	default:
		return "", nil, fmt.Errorf("usage request failed (%v: %s)", r.f("status_code"), trunc(r.str("status_msg"), 80))
	}
	models := b.list("model_remains")
	var ws []proto.UsageWindow
	for _, m := range models {
		prefix := ""
		if n := strings.ToLower(m.str("model_name")); len(models) > 1 && n != "" && n != "general" {
			prefix = n + " "
		}
		for _, p := range []struct{ label, key, end string }{
			{"5h", "current_interval", "end_time"},
			{"week", "current_weekly", "weekly_end_time"},
		} {
			used, ok := m.num(p.key + "_used_percent")
			if !ok || m.f(p.key+"_status") == 3 { // 3: no limit
				continue
			}
			total := 100.0
			if t := m.f(p.key + "_total_percent"); t > 0 { // above 100% when boosted
				total = t
			}
			ws = append(ws, proto.UsageWindow{Label: prefix + p.label, UsedPct: pct(used / total * 100), Resets: m.stamp(p.end)})
		}
	}
	return "", ws, nil
}

// kimi reads the Kimi Code plan like kimi-cli's /usage: the weekly quota in
// "usage" and shorter windows in "limits".
func kimi(ctx context.Context, base, key string) (string, []proto.UsageWindow, error) {
	b, err := call(ctx, "GET", base+"/usages", bearer(key), nil)
	if err != nil {
		return "", nil, err
	}
	var ws []proto.UsageWindow
	if w, ok := kimiWindow(b.sub("usage"), "week"); ok {
		ws = append(ws, w)
	}
	for _, l := range b.list("limits") {
		d := l.sub("detail")
		if d == nil {
			d = l
		}
		label := strings.ToLower(l.str("name", "title", "scope"))
		if label == "" {
			win := l.sub("window")
			mult := map[string]float64{"TIME_UNIT_MINUTE": 60, "TIME_UNIT_HOUR": 3600, "TIME_UNIT_DAY": 86400}[win.str("timeUnit", "time_unit")]
			label = span(win.f("duration") * mult)
		}
		if w, ok := kimiWindow(d, cmp.Or(label, "limit")); ok {
			ws = append(ws, w)
		}
	}
	return "", ws, nil
}

func kimiWindow(d obj, label string) (proto.UsageWindow, bool) {
	limit := d.f("limit")
	used, ok := d.num("used")
	if !ok {
		left, ok2 := d.num("remaining")
		used, ok = limit-left, ok2
	}
	if limit <= 0 || !ok {
		return proto.UsageWindow{}, false
	}
	return proto.UsageWindow{Label: label, UsedPct: ratio(used, limit), Used: used, Limit: limit,
		Resets: d.until([]string{"reset_at", "resetAt", "reset_time", "resetTime"}, []string{"reset_in", "resetIn", "ttl"})}, true
}

// stepfun reads the account balance. No currency is documented: USD is
// assumed for stepfun.ai and CNY for stepfun.com.
func stepfun(unit string) fetcher {
	return func(ctx context.Context, base, key string) (string, []proto.UsageWindow, error) {
		b, err := call(ctx, "GET", base+"/accounts", bearer(key), nil)
		if err != nil {
			return "", nil, err
		}
		v, ok := b.num("balance")
		if !ok {
			return "", nil, errMalformed
		}
		return title(b.str("type")), []proto.UsageWindow{balance("balance", v, unit)}, nil
	}
}

func vercel(ctx context.Context, base, key string) (string, []proto.UsageWindow, error) {
	b, err := call(ctx, "GET", base+"/credits", bearer(key), nil)
	if err != nil {
		return "", nil, err
	}
	var ws []proto.UsageWindow
	if v, ok := b.num("balance"); ok {
		ws = append(ws, balance("credits", v, "$"))
	}
	if tp := b.sub("token_pass"); tp.has("remaining") {
		w := balance("token pass", tp.f("remaining"), "$")
		w.Resets = tp.stamp("resets_at")
		ws = append(ws, w)
	}
	return "", ws, nil
}

// ollama reads the cloud plan: a monthly dollar allowance, or (older plans)
// session and weekly percentages; purchased credits are a balance.
func ollama(ctx context.Context, base, key string) (string, []proto.UsageWindow, error) {
	b, err := call(ctx, "GET", base+"/api/balance", bearer(key), nil)
	if err != nil {
		return "", nil, err
	}
	inc := b.sub("included")
	var ws []proto.UsageWindow
	if limit := inc.f("allowance_usd"); limit > 0 && inc.has("balance_usd") {
		used := limit - inc.f("balance_usd")
		ws = append(ws, proto.UsageWindow{Label: "month", UsedPct: ratio(used, limit), Used: used, Limit: limit, Unit: "$",
			Resets: inc.sub("period").stamp("until")})
	}
	for _, p := range []struct{ key, label string }{{"session", "session"}, {"weekly", "week"}} {
		s := inc.sub(p.key)
		if left, ok := s.num("remaining_percent"); ok {
			ws = append(ws, proto.UsageWindow{Label: p.label, UsedPct: pct(100 - left), Resets: s.stamp("resets_at")})
		}
	}
	if v, ok := b.sub("purchased").num("balance_usd"); ok {
		ws = append(ws, balance("credits", v, "$"))
	}
	return "", ws, nil
}

func poe(ctx context.Context, base, key string) (string, []proto.UsageWindow, error) {
	b, err := call(ctx, "GET", base+"/usage/current_balance", bearer(key), nil)
	if err != nil {
		return "", nil, err
	}
	v, ok := b.num("current_point_balance")
	if !ok {
		return "", nil, errMalformed
	}
	return "", []proto.UsageWindow{balance("points", v, "")}, nil
}

// novita amounts are in 1/10000 USD.
func novita(ctx context.Context, base, key string) (string, []proto.UsageWindow, error) {
	b, err := call(ctx, "GET", base+"/openapi/v1/billing/balance/detail", bearer(key), nil)
	if err != nil {
		return "", nil, err
	}
	v, ok := b.num("availableBalance")
	if !ok {
		return "", nil, errMalformed
	}
	return "", []proto.UsageWindow{balance("balance", v/10000, "$")}, nil
}

func synthetic(ctx context.Context, base, key string) (string, []proto.UsageWindow, error) {
	b, err := call(ctx, "GET", base+"/v2/quotas", bearer(key), nil)
	if err != nil {
		return "", nil, err
	}
	var ws []proto.UsageWindow
	// Burst control: requests left in a rolling 5 hours, restored in ticks.
	if r := b.sub("rollingFiveHourLimit"); r.f("max") > 0 && r.has("remaining") {
		limit := r.f("max")
		used := max(0, limit-r.f("remaining"))
		ws = append(ws, proto.UsageWindow{Label: "5h", UsedPct: ratio(used, limit), Used: used, Limit: limit,
			Unit: "requests", Resets: r.stamp("nextTickAt")})
	}
	// The weekly credit pool, regenerated a little every few hours; the reset
	// is the next regeneration.
	if wk := b.sub("weeklyTokenLimit", "planWeeklyLimit"); wk.has("percentRemaining") {
		ws = append(ws, proto.UsageWindow{Label: "week", UsedPct: pct(100 - wk.f("percentRemaining")), Resets: wk.stamp("nextRegenAt")})
	}
	// The legacy request count.
	if s := b.sub("subscription"); s.f("limit") > 0 {
		used, limit := s.f("requests"), s.f("limit")
		ws = append(ws, proto.UsageWindow{Label: "subscription", UsedPct: ratio(used, limit), Used: used, Limit: limit,
			Unit: "requests", Resets: s.stamp("renewsAt")})
	}
	return "", ws, nil
}

// venice reads the billing balance (DIEM epoch allocation, USD, bundled
// credits). The key's rate_limits give the tier and the epoch reset, and
// stand in for the balance when an inference key may not read billing.
func venice(ctx context.Context, base, key string) (string, []proto.UsageWindow, error) {
	rl, rlErr := call(ctx, "GET", base+"/api_keys/rate_limits", bearer(key), nil)
	rd := rl.sub("data")
	b, err := call(ctx, "GET", base+"/billing/balance", bearer(key), nil)
	var ws []proto.UsageWindow
	switch {
	case err == nil:
		bal := b.sub("balances")
		if diem, ok := bal.num("diem"); ok {
			if alloc := b.f("diemEpochAllocation"); alloc > 0 {
				used := alloc - diem
				ws = append(ws, proto.UsageWindow{Label: "diem epoch", UsedPct: ratio(used, alloc), Used: used, Limit: alloc, Unit: "DIEM",
					Resets: rd.stamp("nextEpochBegins")})
			} else {
				ws = append(ws, balance("diem", diem, "DIEM"))
			}
		}
		if v, ok := bal.num("usd"); ok {
			ws = append(ws, balance("balance", v, "$"))
		}
		if v, ok := bal.num("bundledCredits"); ok {
			ws = append(ws, balance("credits", v, "$"))
		}
	case rlErr == nil:
		bal := rd.sub("balances")
		if v, ok := bal.num("DIEM"); ok {
			ws = append(ws, balance("diem", v, "DIEM"))
		}
		if v, ok := bal.num("USD"); ok {
			ws = append(ws, balance("balance", v, "$"))
		}
		if v, ok := bal.num("BUNDLED_CREDITS"); ok {
			ws = append(ws, balance("credits", v, "$"))
		}
	default:
		return "", nil, err
	}
	return title(rd.sub("apiTier").str("id")), ws, nil
}

// nanogpt reads the subscription's daily and weekly token allowance (when
// subscribed) and the USD balance.
func nanogpt(ctx context.Context, base, key string) (string, []proto.UsageWindow, error) {
	hdr := map[string]string{"x-api-key": key}
	b, err := call(ctx, "POST", base+"/check-balance", hdr, nil)
	if err != nil {
		return "", nil, err
	}
	var ws []proto.UsageWindow
	if s, err := call(ctx, "GET", base+"/subscription/v1/usage", hdr, nil); err == nil && s.is("active") {
		for _, p := range []struct{ key, label string }{{"dailyInputTokens", "day"}, {"weeklyInputTokens", "week"}} {
			q := s.sub(p.key)
			// A failed lookup gives null counters and degraded: unknown,
			// not a full allowance.
			if q == nil || q.is("degraded") || (!q.has("used") && !q.has("percentUsed")) {
				continue
			}
			used, limit := q.f("used"), s.sub("limits").f(p.key)
			if limit <= 0 {
				limit = used + q.f("remaining")
			}
			if limit <= 0 {
				continue
			}
			if !q.has("used") {
				used = max(0, q.f("percentUsed")*limit)
			}
			w := proto.UsageWindow{Label: p.label, UsedPct: ratio(used, limit), Used: used, Limit: limit, Unit: "tokens",
				Resets: q.stamp("resetAt")}
			if f, ok := q.num("percentUsed"); ok { // a fraction
				w.UsedPct = pct(f * 100)
			}
			ws = append(ws, w)
		}
	}
	if v, ok := b.num("usd_balance"); ok {
		ws = append(ws, balance("balance", v, "$"))
	}
	return "", ws, nil
}
