package provider

// Step Plan usage is requested only from the API endpoint of the configured key.
import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// StepFunSite is which of StepFun's platforms the provider's key is for,
// "ai" or "com", or "" for another vendor.
func StepFunSite(p Provider) string {
	for _, base := range []string{p.Chat, p.Anthropic, p.Responses} {
		switch hostOf(base) {
		case "api.stepfun.ai":
			return "ai"
		case "api.stepfun.com":
			return "com"
		}
	}
	return ""
}

// stepFunChatSite is StepFunSite for the provider's Chat endpoint alone,
// by its host name whatever the port or case (#8408).
func stepFunChatSite(p Provider) string {
	switch strings.ToLower(hostnameOf(p.Chat)) {
	case "api.stepfun.ai":
		return "ai"
	case "api.stepfun.com":
		return "com"
	}
	return ""
}
func forgetPlanQuotas() {
	planQuotaCache.Lock()
	planQuotaCache.data = nil
	planQuotaCache.Unlock()
}

// stepfunTime reads a time given in seconds or milliseconds, zero being
// none.
func stepfunTime(v any) (time.Time, bool) {
	f, ok := number(v)
	if !ok || f <= 0 {
		return time.Time{}, false
	}
	if f > 1e12 {
		return time.UnixMilli(int64(f)), true
	}
	return time.Unix(int64(f), 0), true
}

// stepfunAPIs are StepFun's API hosts, by site, which tell a Step Plan
// key its plan's usage (stepPlanByKey).
var stepfunAPIs = map[string]string{
	"ai":  "https://api.stepfun.ai",
	"com": "https://api.stepfun.com",
}

// stepPlanByKey is whether p's Step Plan is asked with its key: a StepFun
// provider at the plan's own endpoints (step_plan/…), with a key, on a
// site whose API tells the plan's usage. A pay-as-you-go provider isn't
// asked: its key may have no plan, and a card saying so would be noise.
func stepPlanByKey(p Provider) bool {
	if p.Key == "" {
		return false
	}
	if _, ok := stepfunAPIs[StepFunSite(p)]; !ok {
		return false
	}
	for _, base := range []string{p.Chat, p.Anthropic, p.Responses} {
		if strings.Contains(base, "/step_plan") {
			return true
		}
	}
	return false
}

// stepPlanKey is one of a provider's keys whose Step Plan is asked with
// it: the provider at that key's plan's endpoints with the key in use
// (p), and the account its cards name it by (user, "" for a provider's
// one key, as PlanQuotas and KeyBalances name them).
type stepPlanKey struct {
	p    Provider
	user string
}

// stepPlanKeys are p's keys in use whose Step Plan is asked with them
// (stepPlanByKey), each at its own plan's endpoints (KeyAccount.Plan), in
// the order requests try them. Each key is an account of its own: StepFun
// tells a key its own account's plan (scope personal_account), so two
// accounts' keys in one provider are two plans, never the first key's
// told twice (laxtiz on X).
func stepPlanKeys(p Provider) []stepPlanKey {
	if p.Key == "" {
		return nil
	}
	keys := cardKeys(p)
	plans := map[string]string{p.Key: p.KeyPlan}
	for _, k := range p.Keys {
		if _, ok := plans[k.Key]; !ok {
			plans[k.Key] = k.Plan
		}
	}
	var out []stepPlanKey
	for _, ck := range keys {
		q := p.atKeyPlan(plans[ck.key])
		q.Key = ck.key
		if stepPlanByKey(q) {
			out = append(out, stepPlanKey{q, ck.user})
		}
	}
	return out
}

var errStepPlanNoQuery = errors.New("StepFun's API here doesn't tell a Step Plan's usage")

// stepPlanUsage is the key's reply to GET step_plan/v1/usage, as
// platform.stepfun.com/docs/zh/step-plan/usage gives it:
//
//	{"schema_version":1,"observed_at_ms":1767196800000,"scope":"personal_account",
//	 "account":{"id":"123456789012345678"},
//	 "plan":{"state":"known","family":"token","name":"Token-Plus-月付-官方原价",
//	   "subscription":{"id":"123456","expires_at_ms":1769875200000}},
//	 "quota":{"state":"known","allowed":true,"reason":null,"windows":[],
//	   "credit_buckets":[{"type":"subscription","total":"1600000000","remaining":"983000000",
//	     "used_percent":38.5625,"resets_at_ms":null,"expires_at_ms":1769875200000}]}}
//
// Credits are integer strings, times Unix milliseconds.
type stepPlanUsage struct {
	Plan struct {
		State        string `json:"state"`
		Family       string `json:"family"`
		Name         string `json:"name"`
		Subscription struct {
			ExpiresAt any `json:"expires_at_ms"`
		} `json:"subscription"`
	} `json:"plan"`
	Quota struct {
		Allowed *bool             `json:"allowed"`
		Reason  any               `json:"reason"`
		Windows []json.RawMessage `json:"windows"`
		Buckets []struct {
			Type      string `json:"type"`
			Total     any    `json:"total"`
			Remaining any    `json:"remaining"`
			Used      any    `json:"used_percent"`
			ResetsAt  any    `json:"resets_at_ms"`
			ExpiresAt any    `json:"expires_at_ms"`
		} `json:"credit_buckets"`
	} `json:"quota"`
}

// readStepPlanUsage reads the usage query's reply into a card's plan,
// its end and its windows. The credit buckets are one Credits window, the
// plan's and any refill pack's (加油包) together, as StepFun spends them
// together, the one ending soonest first: used is what is gone of all of
// them, its reset the plan's, and when the soonest of what is left runs
// out its RunsOutAt. With calls not allowed (quota.allowed false) the
// account is spent, whatever the buckets say. partial is set when the
// reply lists windows magpie couldn't read: the doc gives no window's
// fields, so one is read as a credit bucket's are (used_percent,
// resets_at_ms), with its span from its name or its own length.
func readStepPlanUsage(b []byte) (plan string, until *time.Time, ws []QuotaWindow, partial bool, err error) {
	var r stepPlanUsage
	if err := json.Unmarshal(b, &r); err != nil {
		return "", nil, nil, false, err
	}
	plan = strings.TrimSpace(r.Plan.Name)
	if t, ok := stepfunTime(r.Plan.Subscription.ExpiresAt); ok {
		until = &t
	}
	for _, raw := range r.Quota.Windows {
		if w, ok := readStepPlanWindow(raw); ok {
			ws = append(ws, w)
		} else {
			partial = true
		}
	}
	var total, left, runsOut float64
	var reset, out *time.Time
	read := false
	for _, k := range r.Quota.Buckets {
		t, tok := number(k.Total)
		l, lok := number(k.Remaining)
		if !tok || !lok {
			// a bucket told as a share alone
			u, uok := number(k.Used)
			if !uok {
				continue
			}
			t, l = 100, 100-max(0, min(100, u))
		}
		read = true
		l = max(0, min(t, l))
		total += t
		left += l
		if at, ok := stepfunTime(k.ResetsAt); ok && (k.Type == "subscription" || reset == nil) {
			reset = &at
		}
		if at, ok := stepfunTime(k.ExpiresAt); ok && l > 0 {
			switch {
			case out == nil || at.Before(*out):
				out, runsOut = &at, l
			case at.Equal(*out):
				runsOut += l
			}
		}
	}
	if read {
		w := QuotaWindow{Name: "Credits", Unit: "credits", Amount: total - left, Limit: total, ResetsAt: reset}
		if total > 0 {
			w.Used = (total - left) / total * 100
		} else {
			w.Used = 100
		}
		if out != nil && (reset == nil || out.Before(*reset)) {
			w.RunsOutAt, w.RunsOut = out, runsOut
		}
		ws = append(ws, w)
	}
	// an account with no plan running is told so (the owner's, 11-29:
	// family "none", name and subscription null, no buckets, allowed
	// false for no_active_subscription): no card's windows, not a refusal
	why, _ := r.Quota.Reason.(string)
	if len(ws) == 0 && (r.Plan.Family == "none" || why == "no_active_subscription") {
		return "", nil, nil, partial, nil
	}
	if r.Quota.Allowed != nil && !*r.Quota.Allowed {
		for i := range ws {
			if !ws[i].Aside {
				ws[i].Used = max(ws[i].Used, 100)
			}
		}
		if len(ws) == 0 {
			return plan, until, nil, partial, fmt.Errorf("StepFun refuses calls on this Step Plan now: %s", cmp.Or(strings.TrimSpace(why), "no reason given"))
		}
	}
	return plan, until, ws, partial, nil
}

// readStepPlanWindow reads one of quota.windows, which the doc lists
// without its fields: as a credit bucket is told, what is used as
// used_percent (or what is left of a total) and its reset as
// resets_at_ms; its name from its type or name, its span from that name
// (five_hour, weekly, …) or its own length in seconds or milliseconds.
func readStepPlanWindow(raw json.RawMessage) (QuotaWindow, bool) {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return QuotaWindow{}, false
	}
	var w QuotaWindow
	if u, ok := number(m["used_percent"]); ok {
		w.Used = max(0, min(100, u))
	} else {
		t, tok := number(m["total"])
		l, lok := number(m["remaining"])
		if !tok || !lok || t <= 0 {
			return QuotaWindow{}, false
		}
		w.Used = max(0, min(100, (t-l)/t*100))
	}
	if at, ok := stepfunTime(m["resets_at_ms"]); ok {
		w.ResetsAt = &at
	}
	name, _ := m["type"].(string)
	if n, _ := m["name"].(string); n != "" {
		name = n
	}
	key := strings.ToLower(strings.NewReplacer("-", "_", " ", "_").Replace(name))
	switch {
	case strings.Contains(key, "five_hour") || strings.Contains(key, "5_hour") || key == "5h":
		w.Name, w.Span = "5 hours", 5*time.Hour
	case strings.Contains(key, "week") || key == "7d":
		w.Name, w.Span = "7 days", 7*24*time.Hour
	default:
		w.Name = cmp.Or(strings.TrimSpace(name), "Window")
		for _, f := range []struct {
			key  string
			unit time.Duration
		}{{"window_ms", time.Millisecond}, {"duration_ms", time.Millisecond}, {"window_seconds", time.Second}, {"duration_seconds", time.Second}} {
			if n, ok := number(m[f.key]); ok && n > 0 {
				w.Span = time.Duration(n) * f.unit
				break
			}
		}
	}
	return w, true
}

// stepPlanKeyQuota asks the plan's usage with the provider's key.
func stepPlanKeyQuota(ctx context.Context, p Provider) (plan string, until *time.Time, ws []QuotaWindow, partial bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, stepfunAPIs[StepFunSite(p)]+"/step_plan/v1/usage", nil)
	if err != nil {
		return "", nil, nil, false, err
	}
	req.Header.Set("Authorization", "Bearer "+p.Key)
	req.Header.Set("Accept", "application/json")
	res, err := Keyed(http.DefaultClient).Do(req)
	if err != nil {
		return "", nil, nil, false, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	switch {
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusMethodNotAllowed:
		return "", nil, nil, false, errStepPlanNoQuery
	case res.StatusCode == http.StatusUnauthorized:
		return "", nil, nil, false, fmt.Errorf("StepFun didn't take this key (%s): it was deleted, or is mistyped; paste a current one in the provider's settings", vendorSaid(b, res.Status))
	case res.StatusCode >= 300:
		return "", nil, nil, false, errors.New(vendorSaid(b, res.Status))
	}
	return readStepPlanUsage(b)
}

func stepPlanQuota(ctx context.Context, p Provider) SubscriptionQuota {
	q := SubscriptionQuota{Provider: p.ID, Name: p.Name, Icon: p.Icon, Windows: []QuotaWindow{}}
	plan, until, ws, _, err := stepPlanKeyQuota(ctx, p)
	if err != nil {
		q.Error = err.Error()
		if errors.Is(err, errStepPlanNoQuery) {
			q.Error = "StepFun didn't tell this key its Step Plan"
		}
		return q
	}
	q.Plan, q.Until = plan, until
	q.Windows = append(q.Windows, ws...)
	switch {
	case len(q.Windows) == 0 && q.Plan == "":
		q.Error = "this StepFun account has no Step Plan"
	case q.Plan == "":
		q.Plan = "Step Plan"
	}
	return q
}

func stepPlanQuotas(ctx context.Context) []SubscriptionQuota {
	var jobs []stepPlanKey
	for _, p := range All() {
		if p.Hidden || p.Off || StepFunSite(p) == "" {
			continue
		}
		ks := stepPlanKeys(p)
		for _, k := range ks {
			if wantsCard(ctx, p.ID, k.user) {
				jobs = append(jobs, k)
			}
		}
	}
	got := make([]*SubscriptionQuota, len(jobs))
	var wg sync.WaitGroup
	for i, j := range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			q := stepPlanQuota(ctx, j.p)
			q.User = j.user
			if j.user != "" && q.Error == "this StepFun account has no Step Plan" {
				// a key of several whose account has no plan running (a
				// pay-as-you-go account's): its balance card is its own
				return
			}
			if q.Error == "" {
				// what routing goes by, read just now (KeyAllowance)
				noteKeyAllowance(j.p, q.Windows, time.Now())
			}
			q = keepReading(ctx, q, keyTag("plan", j.p.Key))
			got[i] = &q
		}()
	}
	wg.Wait()
	out := []SubscriptionQuota{}
	for _, q := range got {
		if q != nil {
			out = append(out, *q)
		}
	}
	return out
}
