package usage

import (
	"testing"
	"time"
)

// Longer than two days, a rolling window's chart is a day each.
func TestRollingWindowOverTwoDaysIsDays(t *testing.T) {
	pageHome(t)
	now := holdClock(t, time.Date(2026, 10, 10, 12, 0, 0, 0, time.Local))
	Append(Record{Time: now.Add(-time.Hour), Agent: "claude", Provider: "openai", Model: "m", Input: 10, Status: 200})
	p, _ := LastOf(72 * time.Hour)
	if s := Summarize(p); s.Calls != 1 || s.Bucket != "day" || len(s.Series) != 4 {
		t.Errorf("Summarize(%s): %d calls, %d %s points; want 1 in 4 days", p, s.Calls, len(s.Series), s.Bucket)
	}
}

// Minutes work too, and so does a fractional day the CLI's --days builds.
func TestRollingWindowFractions(t *testing.T) {
	pageHome(t)
	now := holdClock(t, time.Date(2026, 10, 10, 12, 0, 0, 0, time.Local))
	Append(Record{Time: now.Add(-30 * time.Minute), Agent: "claude", Provider: "openai", Model: "m", Input: 10, Status: 200})
	p, _ := LastOf(90 * time.Minute)
	if s := Summarize(p); s.Calls != 1 || s.Bucket != "hour" || len(s.Series) != 3 || s.Series[1].Calls != 1 {
		t.Errorf("Summarize(%s): %d calls, %d %s points; want 1 in 3 clock hours (10:00..12:00)", p, s.Calls, len(s.Series), s.Bucket)
	}
	if q, _ := LastOf(36 * time.Hour); q.Last() != 36*time.Hour {
		t.Errorf("LastOf(36h): %v", q.Last())
	}
}

func TestRollingWindowRejectsJunk(t *testing.T) {
	for _, bad := range []Period{"last:0s", "last:abc", "last:-5m", "last:", "last", "90d"} {
		if bad.Known() {
			t.Errorf("%q is known", bad)
		}
		if bad.Last() != 0 {
			t.Errorf("%q lasts %v", bad, bad.Last())
		}
	}
	if p, ok := LastOf(0); ok || p != "" {
		t.Errorf("LastOf(0): %q %v", p, ok)
	}
	if p, ok := LastOf(-time.Hour); ok || p != "" {
		t.Errorf("LastOf(-1h): %q %v", p, ok)
	}
}

// A rolling window's start moves with the clock while the log stays as it
// is: a summary asked again later doesn't count a call that has fallen out
// of it, as a kept summary would (#2075).
func TestRollingWindowIsNotKeptStale(t *testing.T) {
	pageHome(t)
	at := time.Date(2026, 10, 10, 12, 0, 0, 0, time.Local)
	holdClock(t, at)
	Append(Record{Time: at.Add(-30 * time.Minute), Agent: "claude", Provider: "openai", Model: "m", Input: 10, Status: 200})
	p, _ := LastOf(time.Hour)
	if s := SummarizeTop(p, 10); s.Calls != 1 {
		t.Fatalf("at noon: %d calls, want 1", s.Calls)
	}
	holdClock(t, at.Add(time.Hour))
	if s := SummarizeTop(p, 10); s.Calls != 0 {
		t.Errorf("an hour later: %d calls, want 0 (the call is 90 minutes old)", s.Calls)
	}
}
