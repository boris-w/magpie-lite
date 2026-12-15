package budget

import (
	"testing"
)

// Binding names the limit nearest its stop: a stop at 50% read 45% is
// fuller than a token cap a tenth used.
func TestAccountStopShareInBinding(t *testing.T) {
	all := []Status{
		{Period: "day", TokenLimit: 1000, Tokens: 100},
		{Period: "account", UsedPct: 50, AccountUsed: 45},
	}
	if b := Binding(all); b == nil || b.UsedPct != 50 {
		t.Fatalf("binding: %+v", b)
	}
}
