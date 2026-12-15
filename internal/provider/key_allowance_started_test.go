package provider

import (
	"testing"
	"time"
)

// A key's window read full again with its reset a little off the last
// reading's — a reset said in seconds from now moves with the time it
// took to come — is the same window: neither renewed nor started again,
// so a key resting till that reset isn't asked back before it. One read
// full till much sooner is renewed, and one read a new, later cycle is
// started again.
func TestKeyAllowanceResetReadOffIsTheSame(t *testing.T) {
	now := time.Now()
	reset := now.Add(3 * time.Hour)
	week := func(used float64, at time.Time) Allowance {
		return allowanceOf([]QuotaWindow{{Name: "7 days", Span: 7 * 24 * time.Hour, Used: used, ResetsAt: &at}}, now)
	}
	for _, c := range []struct {
		what             string
		now              Allowance
		renewed, started bool
	}{
		{"read alike", week(100, reset), false, false},
		{"its reset a second later", week(100, reset.Add(time.Second)), false, false},
		{"its reset a second sooner", week(100, reset.Add(-time.Second)), false, false},
		{"full till an hour sooner", week(100, reset.Add(-time.Hour)), true, false},
		{"a new, later cycle", week(3, reset.Add(7*24*time.Hour)), true, true},
	} {
		e := &keyAllowance{a: week(100, reset), aAt: now.Add(-time.Minute)}
		renewed, started, _ := e.keep(c.now, 98, now)
		if renewed != c.renewed || started != c.started {
			t.Errorf("%s: renewed %v, started %v; want %v, %v", c.what, renewed, started, c.renewed, c.started)
		}
	}
}
