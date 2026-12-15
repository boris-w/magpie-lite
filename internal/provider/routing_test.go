package provider

import (
	"testing"
	"time"
)

// An account's allowance keeps the windows that can stop it, each with
// when it resets.
func TestAllowanceOf(t *testing.T) {
	now := time.Now()
	week := now.Add(3 * 24 * time.Hour)
	a := allowanceOf([]QuotaWindow{
		{Name: "5 hours", Used: 80, ResetSecs: 2 * 3600, Span: 5 * time.Hour},
		{Name: "7 days", Used: 30, ResetsAt: &week, Span: 7 * 24 * time.Hour},
		{Name: "On-demand", Used: 100, ResetsAt: &week, Aside: true},
	}, now)
	if len(a) != 2 || !a[0].Resets.Equal(now.Add(2*time.Hour)) || !a[1].Resets.Equal(week) {
		t.Fatalf("%+v", a)
	}
	used, renews := a.For("m", now)
	if used != 80 || len(renews) != 2 || !renews[0].Equal(week) {
		t.Fatalf("the fullest decides, the week renews first: %v %v", used, renews)
	}
	if a = allowanceOf([]QuotaWindow{{Used: 10}}, now); !a[0].Resets.IsZero() {
		t.Fatalf("not known: %+v", a)
	}
}

// A window counts only the models it is for, and one whose reset has
// passed is empty again.
func TestAllowanceFor(t *testing.T) {
	now := time.Now()
	a := Allowance{
		{Used: 20, Resets: now.Add(2 * time.Hour), Span: 5 * time.Hour},
		{Used: 40, Resets: now.Add(4 * 24 * time.Hour), Span: 7 * 24 * time.Hour},
		{Used: 100, Resets: now.Add(2 * 24 * time.Hour), Span: 7 * 24 * time.Hour, Model: "opus"},
	}
	if used, renews := a.For("claude-sonnet-5", now); used != 40 || len(renews) != 2 {
		t.Fatalf("sonnet: %v %v", used, renews)
	}
	if used, renews := a.For("claude-opus-5-5", now); used != 100 || len(renews) != 3 || !renews[0].Equal(a[1].Resets) {
		t.Fatalf("opus: %v %v", used, renews)
	}
	if got := a.Full("claude-opus-5-5", 98, now); !got.Equal(a[2].Resets) {
		t.Fatalf("opus full until %v", got)
	}
	if got := a.Full("claude-sonnet-5", 98, now); !got.IsZero() {
		t.Fatalf("sonnet isn't full: %v", got)
	}
	a[0].Used, a[0].Resets = 100, now.Add(-time.Minute)
	if used, renews := a.For("claude-sonnet-5", now); used != 40 || !renews[1].IsZero() {
		t.Fatalf("renewed five hours: %v %v", used, renews)
	}
}

// Lapsing is what a window loses soon unspent as points of the used
// share, fading to nothing a week out; never guessed from what is left.
func TestAllowanceLapsing(t *testing.T) {
	now := time.Now()
	near := func(got, want float64) bool { return got > want*0.999 && got < want*1.001 }
	w := func(used float64, in time.Duration, amount, of float64) Allowance {
		return Allowance{{Used: used, Of: of, RunsOut: now.Add(in), RunsOutLeft: amount}}
	}
	// 500 of 5000 lapse in a day: 10 points, whole
	if got := w(50, 24*time.Hour, 500, 5000).Lapsing("m", now); !near(got, 10) {
		t.Fatalf("a day out: %v", got)
	}
	// a check-in reward of 20 credits ending in 6 days, in a 5100 pool:
	// 0.39 points, not faded away (kudi3699 on X)
	if got := w(50, 6*24*time.Hour, 20, 5100).Lapsing("m", now); !near(got, 100*20.0/5100) {
		t.Fatalf("a small reward 6 days out: %v", got)
	}
	if got := w(50, 8*24*time.Hour, 500, 5000).Lapsing("m", now); got != 0 {
		t.Fatalf("past the horizon: %v", got)
	}
	if got := w(50, 24*time.Hour, 0, 5000).Lapsing("m", now); got != 0 {
		t.Fatalf("an amount not told was guessed: %v", got)
	}
	if got := w(95, 24*time.Hour, 4000, 5000).Lapsing("m", now); !near(got, 5) {
		t.Fatalf("more than is left: %v", got)
	}
	if got := w(50, -time.Hour, 500, 5000).Lapsing("m", now); got != 0 {
		t.Fatalf("already lapsed: %v", got)
	}
}
