package usage

import (
	"testing"
	"time"
)

func TestLoggedSummaryAgentsLastCallMovesOn(t *testing.T) {
	pageHome(t)
	now := time.Date(2026, 9, 30, 12, 0, 0, 0, time.Local)
	holdClock(t, now)
	Append(Record{Time: now.Add(-2 * time.Hour), Agent: "1340C", Input: 3, Status: 200})
	if g := Summarize(Today).Agents; len(g) != 1 || !g[0].Last.Equal(now.Add(-2*time.Hour)) {
		t.Fatalf("first: %+v", g)
	}
	Append(Record{Time: now.Add(-time.Minute), Agent: "1340C", Input: 3, Status: 200})
	if g := Summarize(Today).Agents; len(g) != 1 || !g[0].Last.Equal(now.Add(-time.Minute)) || g[0].Calls != 2 {
		t.Fatalf("after another call: %+v", g)
	}
}
