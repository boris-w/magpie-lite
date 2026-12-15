package usage

import (
	"math"
	"testing"
	"time"
)

func TestFormatCredits(t *testing.T) {
	for _, c := range []struct {
		t    Totals
		want string
	}{
		{Totals{}, ""},
		{Totals{Credited: 3}, "0 credits"},
		{Totals{Credits: 0.004, Credited: 1}, "<0.01 credits"},
		{Totals{Credits: 5.71, Credited: 1}, "5.71 credits"},
		{Totals{Credits: 0.1 + 0.2, Credited: 2}, "0.3 credits"},
		{Totals{Credits: 1234.567, Credited: 9}, "1234.57 credits"},
	} {
		if got := FormatCredits(c.t); got != c.want {
			t.Errorf("FormatCredits(%v of %d) = %q, want %q", c.t.Credits, c.t.Credited, got, c.want)
		}
	}
}

// Each account's credits are its own on the Usage page's Accounts list
// (lcyksp on Discord: WorkBuddy's 积分 spent, per account, not only
// tokens), through the summary and the Requests page's account groups.
func TestPlanCreditsByAccount(t *testing.T) {
	resetUsageTest(t)
	at := Clock().Add(-time.Hour)
	credit := func(v float64) *float64 { return &v }
	for i := 0; i < 70; i++ {
		Append(Record{Time: at.Add(time.Duration(i) * time.Second), Agent: "codex", Provider: "workbuddy", ProviderAccount: "a@x", Model: "glm-5.3", Input: 9, Output: 12, Status: 200, Credits: credit(0.5)})
	}
	Append(Record{Time: at.Add(2 * time.Minute), Agent: "codex", Provider: "workbuddy", ProviderAccount: "b@x", Model: "glm-5.3", Input: 9, Output: 1, Status: 200, Credits: credit(2.25)})
	Append(Record{Time: at.Add(3 * time.Minute), Agent: "codex", Provider: "workbuddy", ProviderAccount: "b@x", Model: "glm-5.3", Input: 9, Output: 1, Status: 200})

	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	want := map[string]Totals{"a@x": {Credits: 35, Credited: 70}, "b@x": {Credits: 2.25, Credited: 1}}
	check := func(what string, groups []Group) {
		t.Helper()
		if len(groups) != len(want) {
			t.Fatalf("%s: %d accounts, want %d: %+v", what, len(groups), len(want), groups)
		}
		for _, g := range groups {
			w := want[g.Account]
			if !near(g.Credits, w.Credits) || g.Credited != w.Credited {
				t.Fatalf("%s %s: %v credits of %d calls, want %v of %d", what, g.Account, g.Credits, g.Credited, w.Credits, w.Credited)
			}
		}
	}
	check("summary", Summarize(All).Accounts)
	check("requests", QueryPage(All, Filter{}, 0, 50).Accounts)
}
