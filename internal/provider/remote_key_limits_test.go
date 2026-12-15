package provider

import (
	"encoding/json"
	"testing"
)

// A magpie from before #2227 answers with "limit" alone: its card is
// that one limit's windows, as before.
func TestKeyLimitCardOneLimit(t *testing.T) {
	var a remoteKeyAnswer
	if err := json.Unmarshal([]byte(`{"limited":true,"key":"Laptop","limit":{"period":"day","tokens":350,"tokenLimit":1000,"tokensLeft":650,"cost":1.5,"costLimit":5,"costLeft":3.5}}`), &a); err != nil {
		t.Fatal(err)
	}
	g, ws := keyLimitCard(&a)
	if !g.Limited || g.Period != "day" || *g.TokensLeft != 650 || *g.CostLeft != 3.5 || len(ws) != 2 || ws[0].Name != "Tokens today" || ws[1].Name != "Spend today" || ws[1].Amount != 1.5 {
		t.Fatalf("one limit: %+v %+v", g, ws)
	}
}

// A key held only by an account limit's stop (pppuuu on Discord) shows
// on a Remote magpie's card as how near the account is to that stop,
// never "unlimited"; one the other magpie can't read is shown full, as
// that key is refused until it can.
func TestKeyLimitCardAccountStop(t *testing.T) {
	for _, c := range []struct {
		body string
		used float64
	}{
		{`{"period":"account","account":"codex/me@example.com","accountWindow":"Weekly","usedPct":80,"accountUsed":40,"reset":"2030-01-01T00:00:00Z"}`, 50},
		{`{"period":"account","accountWindow":"Weekly","usedPct":80,"accountUsedUnknown":true,"stopped":true,"spent":true,"reset":"2030-01-01T00:00:00Z"}`, 100},
	} {
		var a remoteKeyAnswer
		if err := json.Unmarshal([]byte(`{"limited":true,"key":"Friend","limit":`+c.body+`,"limits":[`+c.body+`]}`), &a); err != nil {
			t.Fatal(err)
		}
		g, ws := keyLimitCard(&a)
		if !g.Limited || len(ws) != 1 || ws[0].Unlimited || ws[0].Name != "Account use this cycle" || ws[0].Used != c.used || ws[0].ResetsAt == nil {
			t.Fatalf("%s: %+v %+v", c.body, g, ws)
		}
	}
}
