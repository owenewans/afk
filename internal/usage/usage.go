// Package usage asks providers how much of their limits is used.
//
// Each source is one or two HTTP requests made with the credential afk
// already holds. A window with UsedPct -1 and no Limit is an amount without a
// cap, and the label says what it is: usually a balance ("balance",
// "credits") whose Used is what is left, or "extra spent" for uncapped spend.
package usage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/owenewans/afk/internal/auth"
	"github.com/owenewans/afk/internal/catalog"
	"github.com/owenewans/afk/internal/proto"
)

// HTTP sends every usage request. Redirects are not followed, so a
// credential never reaches another host.
var HTTP = &http.Client{
	Timeout:       15 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

var now = time.Now // tests pin the clock

const maxBody = 1 << 20

// accounts are the subscription sign-ins, in display order.
var accounts = []struct {
	id, name string
	fetch    func(ctx context.Context, store *auth.Store, cat *catalog.Catalog, c auth.Credential) proto.UsageInfo
}{
	{"anthropic", "Claude", claude},
	{"openai-codex", "ChatGPT", codex},
	{"antigravity", "Antigravity", antigravity},
	{"github-copilot", "Copilot", copilot},
}

type job struct {
	id, name string
	run      func() (u proto.UsageInfo, keep bool)
}

// Fetch returns the limits of every provider with a credential that reports
// them. Providers without a usage source are left out.
func Fetch(ctx context.Context, store *auth.Store, cat *catalog.Catalog) []proto.UsageInfo {
	stored, _ := store.All()
	var jobs []job
	for _, a := range accounts {
		c, ok := stored[a.id]
		if !ok || c.Type != "oauth" {
			continue
		}
		jobs = append(jobs, job{a.id, a.name, func() (proto.UsageInfo, bool) { return a.fetch(ctx, store, cat, c), true }})
	}
	for _, id := range slices.Sorted(maps.Keys(keySources)) {
		var p *catalog.Provider
		if cat != nil {
			p = cat.Provider(id)
		}
		if p == nil {
			continue
		}
		c, inFile := stored[id]
		if inFile && c.Type != "api_key" {
			continue
		}
		env, src := p.Env, keySources[id]
		if !inFile && !envSet(env) {
			continue
		}
		jobs = append(jobs, job{id, p.Name, func() (proto.UsageInfo, bool) {
			var u proto.UsageInfo
			a, err := store.Resolve(ctx, id, env)
			if err == nil && a.APIKey == "" {
				err = errors.New("no API key")
			}
			if err == nil {
				u.Plan, u.Windows, err = src.fetch(ctx, src.base, a.APIKey)
				// Nothing to meter, e.g. Kimi's {} for a key without a plan.
				if err == nil && len(u.Windows) == 0 {
					err = errNoPlan
				}
			}
			if err != nil {
				// A shared environment key is often meant for the other
				// region or a plain (non-plan) account: say nothing.
				if !inFile && rejected(err) {
					return u, false
				}
				u = proto.UsageInfo{Error: errText(err)}
			}
			return u, true
		}})
	}

	out := make([]proto.UsageInfo, len(jobs))
	keep := make([]bool, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Go(func() {
			defer func() {
				if r := recover(); r != nil {
					out[i], keep[i] = proto.UsageInfo{Error: fmt.Sprint("internal error: ", r)}, true
				}
				out[i].Provider, out[i].Name = j.id, j.name
			}()
			out[i], keep[i] = j.run()
		})
	}
	wg.Wait()
	var res []proto.UsageInfo
	for i, u := range out {
		if keep[i] {
			res = append(res, u)
		}
	}
	return res
}

func envSet(env []string) bool {
	for _, e := range env {
		if os.Getenv(e) != "" {
			return true
		}
	}
	return false
}

// ---- requests ----------------------------------------------------------------

// errHTTP is a reply outside 2xx; body is its JSON object, if any.
type errHTTP struct {
	code int
	body obj
}

func (e *errHTTP) Error() string { return fmt.Sprintf("HTTP %d", e.code) }

var (
	errMalformed = errors.New("malformed usage response")
	// errNoPlan: the key works, but this host has no plan or quota for it.
	errNoPlan = errors.New("no usage data for this key")
)

// call sends one request (body, if any, as JSON) and decodes the JSON object
// it gets back.
func call(ctx context.Context, method, u string, hdr map[string]string, body any) (obj, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, err
	}
	var o obj
	jerr := json.Unmarshal(raw, &o)
	if resp.StatusCode/100 != 2 {
		return nil, &errHTTP{code: resp.StatusCode, body: o}
	}
	if jerr != nil {
		return nil, errMalformed
	}
	return o, nil
}

func bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

// rejected reports whether the server refused the key or knows no plan for it.
func rejected(err error) bool {
	var h *errHTTP
	if errors.As(err, &h) {
		return h.code == 401 || h.code == 403 || h.code == 404
	}
	return errors.Is(err, errNoPlan)
}

// errText is the short message shown for a failed request.
func errText(err error) string {
	var h *errHTTP
	if errors.As(err, &h) {
		if h.code == 401 || h.code == 403 {
			return fmt.Sprintf("key rejected (HTTP %d)", h.code)
		}
		return fmt.Sprintf("usage request failed (HTTP %d)", h.code)
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		if ue.Timeout() {
			return "timed out"
		}
		err = ue.Err
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timed out"
	}
	return trunc(err.Error(), 160)
}

// errFor is errText with per-status messages.
func errFor(err error, codes map[int]string) string {
	var h *errHTTP
	if errors.As(err, &h) {
		if m, ok := codes[h.code]; ok {
			return m
		}
	}
	return errText(err)
}

// ---- loose JSON --------------------------------------------------------------

// obj is a JSON object read leniently: numbers may come as strings, a
// field may have several spellings, null means absent.
type obj map[string]json.RawMessage

func (o obj) raw(keys ...string) json.RawMessage {
	for _, k := range keys {
		if v, ok := o[k]; ok && !bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
			return v
		}
	}
	return nil
}

func (o obj) has(keys ...string) bool { return o.raw(keys...) != nil }

func (o obj) str(keys ...string) string {
	var s string
	_ = json.Unmarshal(o.raw(keys...), &s)
	return s
}

func (o obj) is(keys ...string) bool {
	var b bool
	_ = json.Unmarshal(o.raw(keys...), &b)
	return b
}

func (o obj) num(keys ...string) (float64, bool) { return toNum(o.raw(keys...)) }

func (o obj) f(keys ...string) float64 { v, _ := o.num(keys...); return v }

func (o obj) sub(keys ...string) obj {
	var m obj
	_ = json.Unmarshal(o.raw(keys...), &m)
	return m
}

func (o obj) list(keys ...string) []obj {
	var l []obj
	_ = json.Unmarshal(o.raw(keys...), &l)
	return l
}

// stamp reads a time as RFC 3339, a date, or unix seconds or milliseconds.
func (o obj) stamp(keys ...string) int64 {
	raw := o.raw(keys...)
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return max(0, t.Unix())
		}
		if t, err := time.ParseInLocation("2006-01-02", s, time.UTC); err == nil {
			return t.Unix()
		}
	}
	v, ok := toNum(raw)
	if !ok || v <= 0 {
		return 0
	}
	if v >= 1e12 {
		v /= 1000
	}
	return int64(v)
}

// until is the reset time from an absolute field, else now plus a
// seconds-from-now field, else 0.
func (o obj) until(abs, rel []string) int64 {
	if t := o.stamp(abs...); t > 0 {
		return t
	}
	if s := o.f(rel...); s > 0 {
		return now().Unix() + int64(s)
	}
	return 0
}

func toNum(raw json.RawMessage) (float64, bool) {
	if raw == nil {
		return 0, false
	}
	var v float64
	if json.Unmarshal(raw, &v) != nil {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			return 0, false
		}
		var err error
		if v, err = strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "%")), 64); err != nil {
			return 0, false
		}
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

// ---- small helpers -----------------------------------------------------------

// pct clamps a percentage to 0..100, rounded to 0.01.
func pct(v float64) float64 { return math.Round(min(100, max(0, v))*100) / 100 }

// ratio is used/limit in percent, or -1 without a limit.
func ratio(used, limit float64) float64 {
	if limit <= 0 {
		return -1
	}
	return pct(used / limit * 100)
}

func balance(label string, left float64, unit string) proto.UsageWindow {
	return proto.UsageWindow{Label: label, UsedPct: -1, Used: left, Unit: unit}
}

// span names a window length: "5h", "day", "week", "30d", "90m".
func span(seconds float64) string {
	m := int64(math.Ceil(seconds / 60))
	switch {
	case m <= 0:
		return ""
	case m == 1440:
		return "day"
	case m == 10080:
		return "week"
	case m%1440 == 0:
		return fmt.Sprintf("%dd", m/1440)
	case m%60 == 0:
		return fmt.Sprintf("%dh", m/60)
	}
	return fmt.Sprintf("%dm", m)
}

// title turns "self_serve-business" into "Self Serve Business".
func title(s string) string {
	f := strings.FieldsFunc(s, func(r rune) bool { return r == '_' || r == '-' || r == ' ' })
	for i, w := range f {
		r, n := utf8.DecodeRuneInString(w)
		f[i] = string(unicode.ToUpper(r)) + w[n:]
	}
	return strings.Join(f, " ")
}

func trunc(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}
