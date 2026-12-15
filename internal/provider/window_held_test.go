package provider

import (
	"testing"
	"time"
)

func TestHeldWindowsOnlyByWhatStopsTheAccount(t *testing.T) {
	now := time.Unix(1_793_620_800, 0)
	at := func(d time.Duration) *time.Time { t := now.Add(d); return &t }
	five := QuotaWindow{Name: "5 hours", Used: 0, ResetsAt: at(time.Hour), Span: 5 * time.Hour}
	for _, c := range []struct {
		why  string
		week QuotaWindow
		user string
		held bool
	}{
		{"a week used up", QuotaWindow{Name: "7 days", Used: 100, ResetsAt: at(48 * time.Hour), Span: 168 * time.Hour}, "", true},
		{"a week used up, its reset not told", QuotaWindow{Name: "7 days", Used: 100}, "", true},
		{"one model's week (Claude's Opus)", QuotaWindow{Name: "7 days Opus", Used: 100, ResetsAt: at(48 * time.Hour), Model: "opus"}, "", false},
		{"money aside", QuotaWindow{Name: "Extra usage", Used: 100, Aside: true}, "", false},
		{"a week whose reset has passed", QuotaWindow{Name: "7 days", Used: 100, ResetsAt: at(-time.Minute)}, "", false},
		{"a week that starts again first", QuotaWindow{Name: "7 days", Used: 100, ResetsAt: at(30 * time.Minute)}, "", false},
		{"a week with room", QuotaWindow{Name: "7 days", Used: 99, ResetsAt: at(48 * time.Hour)}, "", false},
	} {
		q := SubscriptionQuota{Provider: "codex", User: c.user, Windows: []QuotaWindow{five, c.week}}
		got := WithHeldWindows([]SubscriptionQuota{q}, now)[0].Windows[0].HeldBy
		if (got != "") != c.held {
			t.Errorf("%s: 5 hours held by %q, want held %v", c.why, got, c.held)
		}
	}
	// another magpie's card is as it sent it, a failed reading as it was
	q := SubscriptionQuota{Provider: "codex", From: "studio", Windows: []QuotaWindow{five, {Name: "7 days", Used: 100}}}
	if got := WithHeldWindows([]SubscriptionQuota{q}, now)[0].Windows[0].HeldBy; got != "" {
		t.Errorf("another magpie's card held by %q", got)
	}
}
