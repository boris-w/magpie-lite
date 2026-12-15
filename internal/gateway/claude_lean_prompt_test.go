package gateway

import (
	"strings"
	"testing"
)

// leanRun is what a run of a leanHarness was started with and told (its
// log) and the system prompt file it was given, read while it ran, as the
// file goes with the run.
type leanRun struct {
	log    string
	system string
	hasSys bool
}

// told is the run of runs that was told say.
func told(t *testing.T, runs []leanRun, say string) leanRun {
	t.Helper()
	for _, r := range runs {
		if i := strings.Index(r.log, "\ntold "); i >= 0 && strings.Contains(r.log[i:], say) {
			return r
		}
	}
	t.Fatalf("no run was told %q: %+v", say, runs)
	return leanRun{}
}
