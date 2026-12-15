package usage

import (
	"testing"
	"time"
)

// A hit rate leaves out the prompt of calls whose vendor counted no cache:
// a mixed ledger isn't diluted by them, and one of only those has none,
// where it read 0% (zeewell on X, #3464).
func TestHitRateLeavesUncountedOut(t *testing.T) {
	at := time.Now()
	counted := Record{Time: at, Provider: "anthropic", Model: "claude-sonnet-4-5", Input: 500, CacheRead: 9000, CacheWrite: 500, Output: 10, Status: 200}
	kiro := Record{Time: at, Provider: "kiro", Model: "claude-sonnet-4.5", Input: 148000, Output: 19, CacheUnknown: true, Status: 200}
	// kept before the plugin said so: Kiro never counts its cache
	kiroBefore := Record{Time: at, Provider: "kiro-plugin", Model: "claude-sonnet-4.5", Input: 90000, Output: 19, Status: 200}
	for _, c := range []struct {
		name  string
		rs    []Record
		rate  float64
		known bool
		calls int
	}{
		{"mixed", []Record{counted, kiro, kiro, kiroBefore}, 0.9, true, 3},
		{"only uncounted", []Record{kiro, kiroBefore}, 0, false, 2},
		{"only counted", []Record{counted}, 0.9, true, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			var byRecord, byRow Totals
			for _, r := range c.rs {
				byRecord.add(r, nil)
				byRow.addRow(Row{Record: r})
			}
			for _, tot := range []Totals{byRecord, byRow} {
				rate, known := tot.HitRate()
				if known != c.known || rate != c.rate || tot.CacheUnknownCalls != c.calls {
					t.Fatalf("hit rate %v (%v), %d left out; want %v (%v), %d: %+v", rate, known, tot.CacheUnknownCalls, c.rate, c.known, c.calls, tot)
				}
			}
		})
	}
}
