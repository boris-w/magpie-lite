package gateway

import (
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// A group whose effort is auto keeps a conversation's reasoning from one
// turn to the next while the vendor's cache of it is warm (#617): a turn
// the decision model takes to be harder goes up, one it takes to be easier
// keeps the higher level (the trace shows the pick it wanted), its tool
// rounds with it, and once the conversation went unanswered past
// cacheCold the easier pick is taken.
func TestAutoEffortKeepsTheCache(t *testing.T) {
	now := time.Date(2026, 10, 3, 17, 27, 0, 0, time.Local)
	ruleClock = func() time.Time { return now }
	t.Cleanup(func() { ruleClock = time.Now })
	s, a, _, j := jevved(t, provider.EffortAuto)
	if err := provider.SetModelEfforts("a/small", []string{"low", "medium", "high", "xhigh"}); err != nil {
		t.Fatal(err)
	}
	var said []string
	turn := func(score float64, words string, tools int, wantPick, wantWanted, wantSent string) {
		t.Helper()
		j.score = score
		if tools == 0 {
			said = append(said, words)
		}
		_, r := postOK(t, s, "pi", chat(said[0], said[1:], tools, `,"reasoning_effort":"medium"`))
		sent := sentBody(t, a)["reasoning_effort"]
		if r.Rule == nil || r.Rule.Pick != wantPick || r.Rule.Wanted != wantWanted || sent != wantSent {
			t.Fatalf("%q (%d tool rounds): pick %+v, sent %v; want pick %q wanted %q sent %q", words, tools, r.Rule, sent, wantPick, wantWanted, wantSent)
		}
	}
	turn(2, "add a retry to the fetcher", 0, "high", "", "high")
	now = now.Add(30 * time.Second)
	turn(3, "now it deadlocks under load, find out why", 0, "xhigh", "", "xhigh") // up: taken
	now = now.Add(30 * time.Second)
	turn(2, "rename the helper", 0, "xhigh", "high", "xhigh") // down: kept for the cache
	now = now.Add(10 * time.Second)
	turn(2, "rename the helper", 2, "xhigh", "high", "xhigh") // its tool rounds too
	now = now.Add(cacheCold + time.Minute)
	turn(1, "and the test name", 0, "medium", "", "medium") // the cache went cold: the pick is taken
}

// keepsEffort keeps a turn before's level only against a lower pick, while
// the cache is warm and the conversation wasn't compacted.
func TestKeepsEffort(t *testing.T) {
	at := time.Date(2026, 10, 3, 19, 13, 0, 0, time.Local)
	tr := turnRule{effort: "xhigh", at: at, size: 230_000}
	for _, c := range []struct {
		name   string
		tr     turnRule
		pick   string
		tokens int
		now    time.Time
		want   bool
	}{
		{"lower, warm", tr, "high", 234_000, at.Add(33 * time.Second), true},
		{"higher", turnRule{effort: "medium", at: at}, "high", 1000, at.Add(time.Second), false},
		{"same", tr, "xhigh", 234_000, at.Add(time.Second), false},
		{"cold", tr, "high", 234_000, at.Add(cacheCold + time.Second), false},
		{"answered since: warm", turnRule{effort: "xhigh", at: at, answered: at.Add(4 * time.Minute)}, "low", 1000, at.Add(6 * time.Minute), true},
		{"compacted", tr, "high", 40_000, at.Add(time.Second), false},
		{"an hour's cache: warm at 20 minutes", turnRule{effort: "xhigh", at: at, hour: hourCache{30_000, at}}, "high", 30_000, at.Add(20 * time.Minute), true},
		{"an hour's cache: cold after the hour", turnRule{effort: "xhigh", at: at, hour: hourCache{30_000, at}}, "high", 30_000, at.Add(61 * time.Minute), false},
		{"nothing before", turnRule{at: at}, "high", 1000, at.Add(time.Second), false},
		{"no pick", tr, "", 234_000, at.Add(time.Second), false},
	} {
		if got := keepsEffort(c.tr, c.pick, c.tokens, c.now); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
