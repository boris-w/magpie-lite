package usage

import (
	"slices"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// KeySpends is KeySpent and KeySpentShared call by call: each call on the
// key keyID from start on, from this computer and the others synced here,
// with what it cost in USD, oldest first. A typed balance's curve is drawn
// from it (TonyRL on Discord): what was typed less what was spent by each
// hour. ok is false when a synced day that could hold such calls can't be
// read, as KeySpentShared's. Calls that cost nothing are left out.
func KeySpends(keyID string, start time.Time) ([]provider.Spend, bool) {
	local := keySpendsLocal(keyID, start)
	out := make([]provider.Spend, 0, len(local))
	for _, s := range local {
		if !s.At.Before(start) {
			out = append(out, s)
		}
	}
	slices.SortStableFunc(out, func(a, b provider.Spend) int { return a.At.Compare(b.At) })
	return out, true
}

// spendCalls is a key's calls read from usage.jsonl from start on, read
// at; Append adds the calls it writes, as it counts up a key's sums.
type spendCalls struct {
	start time.Time
	at    time.Time
	calls []provider.Spend
}

// keySpendsLocal is KeySpends' calls from this computer, kept spendFresh
// and served to any start at or after the one read: the curve asks from a
// start a little later each minute.
func keySpendsLocal(keyID string, start time.Time) []provider.Spend {
	start = start.UTC()
	return spendRead(keyID, func() ([]provider.Spend, bool) {
		s, ok := spendMemo.calls[keyID]
		if !ok || s.start.After(start) || time.Since(s.at) >= spendFresh || s.at.After(time.Now()) {
			return nil, false
		}
		return slices.Clone(s.calls), true
	}, func() []provider.Spend {
		cost := NewCoster()
		var calls []provider.Spend
		Visit(start, func(r Record) {
			if r.ProviderKeyID == keyID && spendCounts(r) && !r.Time.Before(start) {
				if c, _ := cost(r); c != 0 {
					calls = append(calls, provider.Spend{At: r.Time, USD: c})
				}
			}
		})
		return calls
	}, func(calls []provider.Spend, read time.Time) {
		if spendMemo.calls == nil {
			spendMemo.calls = map[string]spendCalls{}
		}
		// one start a key is read from is kept
		spendMemo.calls[keyID] = spendCalls{start: start, at: read, calls: slices.Clone(calls)}
	})
}
