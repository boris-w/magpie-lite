package usage

import (
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// A balance of its own beside a card's windows (Codex's credits) may
// have paid for its calls, so no window of it is reckoned, and each one
// says so rather than nothing.
func TestWithWindowHoldsSaysABalanceBesideIsWhy(t *testing.T) {
	holdsHome(t)
	now := holdClock(t, time.Date(2026, 12, 7, 6, 5, 0, 0, time.UTC))
	reset := now.Add(3 * time.Hour)
	q := provider.SubscriptionQuota{Provider: "codex", User: "sam@example.com", Balance: "12 credits", ReadAt: &now,
		Windows: []provider.QuotaWindow{{Name: "5 hours", Used: 40, ResetsAt: &reset, Span: 5 * time.Hour}}}
	Append(Record{Time: now.Add(-time.Hour), Provider: "codex", ProviderAccount: "sam@example.com", Model: "gpt-5.5", Input: 1000, Output: 1000, Status: 200})
	// a key's card, its provider's only one, whose spend alone is tried:
	// a ClinePass key with its balance beside its limits
	key := provider.SubscriptionQuota{Provider: "clinepass", Balance: "$4.20", ReadAt: &now,
		Windows: []provider.QuotaWindow{{Name: "Monthly", Used: 40, ResetsAt: &reset, Span: 30 * 24 * time.Hour}}}
	got := WithWindowHolds([]provider.SubscriptionQuota{q, key}, now)
	if w := got[0].Windows[0]; w.Holds != nil || w.Spend != nil || w.HoldsWhy != provider.HoldsBalance || w.SpendWhy != provider.SpendBalance {
		t.Errorf("beside a balance: %+v %+v, holds why %q, spend why %q", w.Holds, w.Spend, w.HoldsWhy, w.SpendWhy)
	}
	if w := got[1].Windows[0]; w.Spend != nil || w.HoldsWhy != "" || w.SpendWhy != provider.SpendBalance {
		t.Errorf("a key's card beside its balance: %+v, holds why %q, spend why %q", w.Spend, w.HoldsWhy, w.SpendWhy)
	}
}

func TestPaidApart(t *testing.T) {
	meoo := []provider.QuotaWindow{{Name: "积分用量", Used: 100, Amount: 5533, Limit: 5533, Unit: "积分"}, {Name: "每日登录", Text: true, Aside: true}}
	pool := []provider.QuotaWindow{{Name: "Pool", Used: 40, Amount: 4000, Limit: 10000, Unit: "credits"}}
	five := []provider.QuotaWindow{{Name: "5 hours", Used: 40}}
	for _, c := range []struct {
		balance string
		windows []provider.QuotaWindow
		apart   bool
	}{
		{"", five, false},
		{"0 积分", meoo, false},          // chen's Meoo: its window's left
		{"6,000 credits", pool, false}, // 10000 − 4000
		{"6k credits", pool, false},
		{"6,050 Credits", pool, false}, // rounded within 1% of the whole
		{"5,000 credits", pool, true},  // another number: a purse beside
		{"6,000 积分", pool, true},       // another unit
		{"12 credits", five, true},     // Codex: windows in percent only
		{"$6000", pool, true},          // money, not the window's credits
		{"credits left", pool, true},   // no number
		{"6000", pool, true},           // no unit to match
	} {
		if got := paidApart(provider.SubscriptionQuota{Balance: c.balance, Windows: c.windows}); got != c.apart {
			t.Errorf("%q beside %s: apart %v, want %v", c.balance, c.windows[0].Name, got, c.apart)
		}
	}
}
