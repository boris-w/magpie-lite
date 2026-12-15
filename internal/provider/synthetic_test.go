package provider

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/agentenv"
)

func TestReadSyntheticPlan(t *testing.T) {
	// Source lookup for both Chat and Anthropic bases.
	for _, p := range []Provider{
		{Chat: "https://api.synthetic.new/openai/v1"},
		{Anthropic: "https://api.synthetic.new/anthropic"},
	} {
		src, ok := planQuotaSourceOf(p)
		if !ok || src.url != "https://api.synthetic.new/v2/quotas" || !src.bearer || src.sure {
			t.Fatalf("planQuotaSourceOf(%+v) = %+v, ok=%v", p, src, ok)
		}
	}

	// Current planWeeklyLimit: percentage points (including < 1%), ignores retired subscription counter.
	_, ws, err := readSyntheticPlan([]byte(`{
		"planWeeklyLimit": {"nextRegenAt": "2026-11-22T00:00:00Z", "percentRemaining": 0.5, "nextRegenPercent": 12.5},
		"subscription": {"limit": 135, "requests": 10, "renewsAt": "2026-11-21T10:00:00Z"},
		"search": {"hourly": {"limit": 250, "requests": 25, "renewsAt": "2026-11-21T08:00:00Z"}}
	}`))
	if err != nil || len(ws) != 2 {
		t.Fatalf("planWeeklyLimit: err=%v ws=%+v", err, ws)
	}
	if w := ws[0]; w.Name != "7 days" || w.Span != 7*24*time.Hour || math.Abs(w.Used-99.5) > 1e-9 || w.ResetsAt == nil || w.ResetsAt.Day() != 22 || w.Aside {
		t.Errorf("weekly: %+v", w)
	}
	if w := ws[1]; w.Name != "Search · 1 hour" || w.Span != time.Hour || math.Abs(w.Used-10) > 1e-9 || w.Amount != 25 || w.Limit != 250 || w.Unit != "searches" || !w.Aside || w.ResetsAt == nil {
		t.Errorf("search: %+v", w)
	}

	// Idle planWeeklyLimit (100% remaining) omits nextRegenAt.
	_, ws, err = readSyntheticPlan([]byte(`{"planWeeklyLimit":{"nextRegenAt":"2026-11-22T00:00:00Z","percentRemaining":100,"nextRegenPercent":10}}`))
	if err != nil || len(ws) != 1 || ws[0].Used != 0 || ws[0].ResetsAt != nil {
		t.Fatalf("idle weekly: err=%v ws=%+v", err, ws)
	}

	// Previous-generation rollingFiveHourLimit + weeklyTokenLimit.
	_, ws, err = readSyntheticPlan([]byte(`{
		"rollingFiveHourLimit": {"remaining": 27, "max": 135, "nextTickAt": "2026-11-21T10:30:00Z", "tickPercent": 0.1},
		"weeklyTokenLimit": {"nextRegenAt": "2026-11-25T00:00:00Z", "percentRemaining": 75, "maxCredits": "$100.00", "remainingCredits": "$75.00"}
	}`))
	if err != nil || len(ws) != 2 {
		t.Fatalf("rolling+weekly: err=%v ws=%+v", err, ws)
	}
	if w := ws[0]; w.Name != "5 hours" || w.Span != 5*time.Hour || math.Abs(w.Used-80) > 1e-9 || w.ResetsAt == nil {
		t.Errorf("5h rolling: %+v", w)
	}
	if w := ws[1]; w.Name != "7 days" || w.Span != 7*24*time.Hour || math.Abs(w.Used-25) > 1e-9 || w.ResetsAt == nil {
		t.Errorf("weeklyTokenLimit: %+v", w)
	}

	// rollingFiveHourLimit marked limited: true reads as 100% used.
	_, ws, err = readSyntheticPlan([]byte(`{"rollingFiveHourLimit":{"remaining":5,"max":135,"nextTickAt":"2026-11-21T10:30:00Z","limited":true}}`))
	if err != nil || len(ws) != 1 || ws[0].Used != 100 {
		t.Fatalf("limited rolling: err=%v ws=%+v", err, ws)
	}

	// Documented subscription response (dev.synthetic.new/docs/synthetic/quotas).
	_, ws, err = readSyntheticPlan([]byte(`{"subscription":{"limit":135,"requests":27,"renewsAt":"2025-09-21T14:36:14.288Z"}}`))
	if err != nil || len(ws) != 1 {
		t.Fatalf("subscription: err=%v ws=%+v", err, ws)
	}
	if w := ws[0]; w.Name != "5 hours" || w.Span != 5*time.Hour || math.Abs(w.Used-20) > 1e-9 || w.Amount != 27 || w.Limit != 135 || w.Unit != "requests" || w.ResetsAt == nil || w.ResetsAt.Year() != 2025 {
		t.Errorf("subscription window: %+v", w)
	}

	// Usage-based-only key: no active subscription limit returns no windows (no card).
	for _, empty := range []string{`{}`, `{"subscription":{"limit":0,"requests":0}}`} {
		if _, ws, err := readSyntheticPlan([]byte(empty)); err != nil || len(ws) != 0 {
			t.Errorf("empty %s: err=%v ws=%+v", empty, err, ws)
		}
	}

	// Invalid JSON, null, or error payload must return an error.
	for _, bad := range []string{`null`, `not-json`, `{"error":"Invalid API Key."}`} {
		if _, _, err := readSyntheticPlan([]byte(bad)); err == nil {
			t.Errorf("bad payload %s should error", bad)
		}
	}
}

func TestSyntheticPlanQuotas(t *testing.T) {
	isolate(t)
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	t.Setenv("PATH", h)
	for _, v := range agentenv.Vars {
		t.Setenv(v, "")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("X-Host") + r.URL.Path + " " + r.Header.Get("Authorization") {
		case "api.synthetic.new/v2/quotas Bearer syn-sub":
			w.Write([]byte(`{"planWeeklyLimit":{"nextRegenAt":"2026-11-28T00:00:00Z","percentRemaining":60,"nextRegenPercent":10}}`))
		case "api.synthetic.new/v2/quotas Bearer syn-payg":
			w.Write([]byte(`{}`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":"Invalid API Key."}`))
		}
	}))
	defer srv.Close()
	old := http.DefaultClient.Transport
	http.DefaultClient.Transport = rewrite{srv}
	t.Cleanup(func() { http.DefaultClient.Transport = old })

	sub, err := FromPreset("synthetic")
	if err != nil {
		t.Fatal(err)
	}
	sub.Key = "syn-sub"
	if err := Save(sub); err != nil {
		t.Fatal(err)
	}
	payg := sub
	payg.ID = "synthetic-payg"
	payg.Key = "syn-payg"
	if err := Save(payg); err != nil {
		t.Fatal(err)
	}

	got := map[string]SubscriptionQuota{}
	for _, q := range PlanQuotas(context.Background()) {
		got[q.Provider] = q
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 Synthetic plan card, got %+v", got)
	}
	q := got["synthetic"]
	if q.Icon != "synthetic" || len(q.Windows) != 1 || q.Windows[0].Name != "7 days" || math.Abs(q.Windows[0].Used-40) > 1e-9 {
		t.Fatalf("synthetic quota card: %+v", q)
	}
}
