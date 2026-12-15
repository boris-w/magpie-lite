package provider

import (
	"testing"
	"time"
)

// An amount cap on a window set aside (WorkBuddy's credits beside its
// plan) holds the account once that much of it is used: the aside
// window's count reaches its cap, as a plan window's does.
func TestAsideWindowAmountCapHolds(t *testing.T) {
	now := time.Now()
	day := now.Add(5 * time.Hour)
	al := allowanceOf([]QuotaWindow{
		{Name: "Plan", Used: 20, Span: 24 * time.Hour, ResetsAt: &day},
		{Name: "Credits", Used: 25, Aside: true, Amount: 250, Limit: 1000, Unit: "credits", ResetsAt: &day},
	}, now)
	caps := WindowCaps{Amounts: map[string]float64{"credits": 200}}
	h := al.CapHeld("m", caps, now)
	if h == nil || h.Amount != 200 || h.Count != 250 || h.Unit != "credits" || h.Credits {
		t.Fatalf("250 of a 200 cap: %+v", h)
	}
	if h := al.CapHeld("m", WindowCaps{Amounts: map[string]float64{"credits": 300}}, now); h != nil {
		t.Fatalf("250 of a 300 cap: %+v", h)
	}
}
