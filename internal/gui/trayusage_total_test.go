package gui

import (
	"testing"
	"time"

	"github.com/yetone/magpie/internal/usage"
)

func TestTrayCount(t *testing.T) {
	for n, want := range map[int]string{0: "0", 950: "950", 1000: "1.0K", 8_249: "8.2K", 456_400: "456K",
		1_230_000: "1.2M", 133_400_000: "133M", 2_345_000_000: "2.35B"} {
		if got := trayCount("en", n); got != want {
			t.Errorf("trayCount(%d) = %q, want %q", n, got, want)
		}
	}
}

// #4366: the menu bar is read again seconds apart, and a total is summed
// at most once a minute, again on another day.
func TestTrayTotalSummedOnceAMinute(t *testing.T) {
	var n int
	old := trayQuerySum
	trayQuerySum = func(p usage.Period) usage.Totals { n++; return usage.Totals{Calls: n} }
	t.Cleanup(func() { trayQuerySum = old })
	var m trayTotalMemo
	at := time.Date(2026, 11, 1, 23, 58, 0, 0, time.Local)
	for i := range 20 {
		if got := m.sum(usage.Today, at.Add(time.Duration(i)*2*time.Second)); got.Calls != 1 {
			t.Fatalf("read %d: summed %d times", i, got.Calls)
		}
	}
	if m.sum(usage.Week, at).Calls != 2 {
		t.Fatalf("7d was given today's sum")
	}
	if m.sum(usage.Today, at.Add(trayTotalFresh)).Calls != 3 {
		t.Fatalf("a minute old and not summed again")
	}
	// past midnight, under a minute after: the new day is summed
	if m.sum(usage.Today, at.Add(trayTotalFresh+90*time.Second)).Calls != 4 {
		t.Fatalf("a new day was given yesterday's total")
	}
	if m.sum(usage.Today, at.Add(trayTotalFresh+100*time.Second)).Calls != 4 {
		t.Fatalf("summed again within the minute")
	}
}
