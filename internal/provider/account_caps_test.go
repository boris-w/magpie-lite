package provider

import (
	"testing"
	"time"
)

// An account held at its usage cap: a window counting the model at or
// past the cap and not renewed since; back when the last such renews.
func TestCapHeld(t *testing.T) {
	now := time.Now()
	five, week := now.Add(3*time.Hour), now.Add(4*24*time.Hour)
	a := Allowance{
		{Used: 75, Resets: five, Span: 5 * time.Hour},
		{Used: 40, Resets: week, Span: 7 * 24 * time.Hour},
		{Used: 95, Resets: week, Span: 7 * 24 * time.Hour, Model: "opus"},
	}
	all := func(n float64) WindowCaps { return WindowCaps{All: n} }
	if h := a.CapHeld("gpt-6", all(70), now); h == nil || h.Used != 75 || h.Cap != 70 || !h.Back.Equal(five) || h.Credits {
		t.Fatalf("at 75%% of 70%%: %+v", h)
	}
	if h := a.CapHeld("gpt-6", all(80), now); h != nil {
		t.Fatal("held below its cap")
	}
	if h := a.CapHeld("gpt-6", all(0), now); h != nil {
		t.Fatal("held with no cap")
	}
	// Opus's own window counts for Opus alone
	if h := a.CapHeld("claude-opus-5", all(90), now); h == nil || h.Used != 95 || !h.Back.Equal(week) {
		t.Fatalf("opus at 95%% of 90%%: %+v", h)
	}
	if h := a.CapHeld("claude-sonnet-5", all(90), now); h != nil {
		t.Fatal("Opus's window held another model")
	}
	// renewed since it was read: empty again
	if h := a.CapHeld("gpt-6", all(70), five.Add(time.Minute)); h != nil {
		t.Fatal("held by a window that has renewed")
	}
	// one not saying when it renews: back not known
	if h := (Allowance{{Used: 80}}).CapHeld("gpt-6", all(70), now); h == nil || !h.Back.IsZero() {
		t.Fatalf("no reset: %+v", h)
	}
}

func TestParseCap(t *testing.T) {
	for in, want := range map[string]float64{"70": 70, "70%": 70, " 5 % ": 5, "off": 0, "none": 0, "0": 0, "100": 0, "-": 0,
		"99.9": 99.9, "99.9%": 99.9, "99,5": 99.5, "0.1": 0.1, ".5": 0.5, "70.0": 70} {
		if got, err := ParseCap(in); err != nil || got != want {
			t.Errorf("%q: %v %v", in, got, err)
		}
	}
	for _, in := range []string{"", "abc", "150", "-5", "0.05", "99.95", "99.99", "100.0", "1e1", "0.0", "1.", "99.9.9"} {
		if _, err := ParseCap(in); err == nil {
			t.Errorf("%q taken", in)
		}
	}
}
