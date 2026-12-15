package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

func TestUntilShort(t *testing.T) {
	for d, want := range map[time.Duration]string{
		-time.Minute:                  "now",
		45 * time.Minute:              "45m",
		2*time.Hour + 13*time.Minute:  "2h13m",
		76*time.Hour + 30*time.Minute: "3d4h",
	} {
		if got := untilShort(d); got != want {
			t.Errorf("%v: %q, want %q", d, got, want)
		}
	}
}

func TestQuotaCell(t *testing.T) {
	// a fixed now, so the reset reads the same day whenever the test runs
	now := time.Date(2026, 9, 30, 12, 0, 0, 0, time.Local)
	at := now.Add(2*time.Hour + 13*time.Minute + 30*time.Second)
	got := quotaCell(quotaSpan{Name: "5 hours", Used: 42, ResetsAt: &at}, now)
	if !strings.HasPrefix(got, "5h 42%") || !strings.Contains(got, "↻2h13m 14:13") {
		t.Fatalf("%q", got)
	}
	// a reset on the next day reads "tomorrow" against the same now
	next := now.Add(14*time.Hour + 13*time.Minute + 30*time.Second)
	if got := quotaCell(quotaSpan{Name: "7 days", Used: 42, ResetsAt: &next}, now); !strings.Contains(got, "↻14h13m tomorrow 02:13") {
		t.Fatalf("tomorrow: %q", got)
	}
	// a pool's own window comes in named with its pool (PooledWindows) and
	// reads compactly, without the " · "
	pooled := quotaCell(quotaSpan{Name: "Gemini · 7 days", Pool: "Gemini", Used: 80}, now)
	if !strings.HasPrefix(pooled, "Gemini 7d 80%") {
		t.Fatalf("pooled: %q", pooled)
	}
	// a window with no cap says so, not 0% (#1547)
	if got := quotaCell(quotaSpan{Name: "Limit", Unlimited: true}, now); got != "Limit unlimited" {
		t.Fatalf("unlimited: %q", got)
	}
	// a plugin's row of text alone is its text, not 0% (its used 0)
	if got := quotaCell(quotaSpan{Name: "积分余额", Display: "1,234 积分", Text: true}, now); got != "积分余额 1,234 积分" {
		t.Fatalf("text: %q", got)
	}
	// and the status line's cell too
	if got := provider.StatuslineCard(provider.Quota{Provider: "autoclaw-plugin", Windows: []provider.QuotaSpan{{Name: "积分余额", Display: "1,234 积分", Text: true}, {Name: "5 hours", Used: 40}}}, now); got != "autoclaw-plugin 积分余额 1,234 积分 5h 40%" {
		t.Fatalf("status line: %q", got)
	}
	// a window counted in amounts says its count: a ChatGPT seat's spend
	// limit in USD (#8431), and a vendor's own display as before
	if got := quotaCell(quotaSpan{Name: "Spending limit", Used: 12.34, Amount: 12.34, Limit: 100, Unit: "USD"}, now); got != "Spending limit 12% (12.34 / 100 USD)" {
		t.Fatalf("spend limit: %q", got)
	}
	if got := quotaCell(quotaSpan{Name: "Credits", Used: 10, Display: "50 / 500"}, now); got != "Credits 10% (50 / 500)" {
		t.Fatalf("display: %q", got)
	}
	// a wallet's balance is its figure in its unit, not 0% (#3950)
	bal := 6291.0
	if got := quotaCell(quotaSpan{Name: "积分", Balance: &bal, Unit: "积分"}, now); got != "积分 6,291 积分 left" {
		t.Fatalf("balance: %q", got)
	}
	if got := provider.StatuslineCard(provider.Quota{Provider: "magicrew-plugin", Windows: []provider.QuotaSpan{{Name: "Wallet", Balance: &bal, Unit: "积分"}}}, now); got != "magicrew-plugin Wallet 6,291 积分 left" {
		t.Fatalf("status line balance: %q", got)
	}
	// one the plugin words itself says its words (#9532)
	if got := quotaCell(quotaSpan{Name: "积分", Balance: &bal, Unit: "积分", BalanceText: "6,291"}, now); got != "积分 6,291" {
		t.Fatalf("worded balance: %q", got)
	}
	for b, want := range map[float64]string{0: "0 pts left", 1234567.5: "1,234,567.5 pts left", 12.345: "12.35 pts left"} {
		if got := provider.BalanceText(b, "pts"); got != want {
			t.Errorf("BalanceText(%v): %q, want %q", b, got, want)
		}
	}
}

// plugins#1923: a kept window that has reset since its reading says so,
// never "0%", and the line says the allowance is unknown
func TestQuotaCellNotReadSince(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)
	reset := now.Add(-30 * time.Minute)
	got := quotaCell(quotaSpan{Name: "5 hours", NotReadSince: &reset}, now)
	if !strings.HasPrefix(got, "5h ") || !strings.Contains(got, "reset Dec 4 11:30, not read since") || strings.Contains(got, "%") {
		t.Fatalf("%q", got)
	}
	asOf := now.Add(-time.Hour)
	if got := quotaReadingCell(&asOf, nil, []quotaSpan{{Name: "5 hours", NotReadSince: &reset}}); !strings.Contains(got, "current allowance unknown") {
		t.Fatalf("reading cell: %q", got)
	}
}
