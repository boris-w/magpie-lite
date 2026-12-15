package settings

import "testing"

// "By provider" (onkashiko on X): a provider's costs in what it sells in,
// a sum of several in the currency picked for totals.
func TestCostInByProvider(t *testing.T) {
	for _, c := range []struct {
		s                     Settings
		yuan, dollars, totals string
	}{
		{Settings{Currency: "usd"}, "usd", "usd", "usd"},
		{Settings{Currency: ""}, "usd", "usd", "usd"},
		{Settings{Currency: "cny"}, "cny", "cny", "cny"},
		{Settings{Currency: "cny", TotalCurrency: "usd"}, "cny", "cny", "cny"}, // only By provider reads it
		{Settings{Currency: CurrencyByProvider}, "cny", "usd", "usd"},
		{Settings{Currency: CurrencyByProvider, TotalCurrency: "cny"}, "cny", "usd", "cny"},
		{Settings{Currency: CurrencyByProvider, TotalCurrency: "usd"}, "cny", "usd", "usd"},
	} {
		if got := c.s.CostIn(true); got != c.yuan {
			t.Errorf("currency %q, totals %q: CostIn(yuan) = %s, want %s", c.s.Currency, c.s.TotalCurrency, got, c.yuan)
		}
		if got := c.s.CostIn(false); got != c.dollars {
			t.Errorf("currency %q, totals %q: CostIn(dollars) = %s, want %s", c.s.Currency, c.s.TotalCurrency, got, c.dollars)
		}
		if got := c.s.TotalCostIn(); got != c.totals {
			t.Errorf("currency %q, totals %q: TotalCostIn() = %s, want %s", c.s.Currency, c.s.TotalCurrency, got, c.totals)
		}
	}
	if err := Save(Settings{Currency: CurrencyByProvider, TotalCurrency: "cny"}); err != nil {
		t.Fatal(err)
	}
	if s := Load(); s.Currency != CurrencyByProvider || s.TotalCurrency != "cny" {
		t.Fatalf("saved: currency %q, totals %q", s.Currency, s.TotalCurrency)
	}
	if Save(Settings{Currency: CurrencyByProvider, TotalCurrency: "provider"}) == nil {
		t.Fatal("totals by provider accepted: a sum of several has no one provider")
	}
	if Save(Settings{TotalCurrency: "eur"}) == nil {
		t.Fatal("bad total currency accepted")
	}
}
