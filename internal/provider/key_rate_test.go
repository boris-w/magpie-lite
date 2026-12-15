package provider

import (
	"strings"
	"testing"
)

// A key's own price rate (@tnt12231 on X) is set by the key's id or name,
// kept by its fingerprint in lower case, and taken off with nil; a key
// without one bills at the provider's PriceRate. A rate of 0 or out of
// range and a key the provider hasn't are refused, a subscription has no
// keys to rate, and a key's value replaced keeps its rate.
func TestKeyPriceRateSet(t *testing.T) {
	priceHome(t)
	if err := Save(Provider{ID: "relay", Name: "Relay", Chat: "https://relay.test/v1", Key: "sk-half", KeyName: "Half", PriceRate: 0.8,
		Keys: []KeyAccount{{Name: "Premium", Key: "sk-premium"}, {Name: "Plain", Key: "sk-plain"}}}); err != nil {
		t.Fatal(err)
	}
	half, premium, plain := keyID("sk-half"), keyID("sk-premium"), keyID("sk-plain")
	rateOf := func(ref string) (float64, bool) {
		t.Helper()
		p, err := Find("relay")
		if err != nil {
			t.Fatal(err)
		}
		return p.KeyPriceRate(ref)
	}
	if r, own := rateOf(half); own || r != 0.8 {
		t.Fatalf("no rate of its own, the provider's: %v %v", r, own)
	}
	if err := SetKeyPriceRate("relay", "Half", new(0.5)); err != nil {
		t.Fatal(err)
	}
	if err := SetKeyPriceRate("relay", strings.ToUpper(premium), new(1.2)); err != nil {
		t.Fatal(err)
	}
	if r, own := rateOf(strings.ToUpper(half)); !own || r != 0.5 {
		t.Fatalf("Half: %v %v", r, own)
	}
	if r, own := rateOf(premium); !own || r != 1.2 {
		t.Fatalf("Premium: %v %v", r, own)
	}
	if r, own := rateOf(plain); own || r != 0.8 {
		t.Fatalf("Plain follows the provider: %v %v", r, own)
	}
	if p, _ := Find("relay"); p.PriceRate != 0.8 {
		t.Fatalf("the provider's own rate changed: %v", p.PriceRate)
	}
	for _, bad := range []float64{0, -1, 1001, 0.1234} {
		if err := SetKeyPriceRate("relay", "Plain", new(bad)); err == nil {
			t.Fatalf("%v was taken", bad)
		}
	}
	if err := SetKeyPriceRate("relay", "nobody", new(1.0)); err == nil {
		t.Fatal("a key the provider hasn't got a rate")
	}
	// the value replaced, the rate goes with the key
	if _, _, err := ReplaceKey("relay", half, "sk-half-2"); err != nil {
		t.Fatal(err)
	}
	if r, own := rateOf(keyID("sk-half-2")); !own || r != 0.5 {
		t.Fatalf("replaced, Half's rate %v %v", r, own)
	}
	if err := SetKeyPriceRate("relay", "Half", nil); err != nil {
		t.Fatal(err)
	}
	if r, own := rateOf(keyID("sk-half-2")); own || r != 0.8 {
		t.Fatalf("taken off, the provider's again: %v %v", r, own)
	}
	// a rate kept wrong in the file (typed by hand) is left out on Save
	p, _ := Find("relay")
	p.KeyPriceRates = map[string]float64{strings.ToUpper(plain): 2, premium: 0, "": 3}
	if err := Save(*p); err != nil {
		t.Fatal(err)
	}
	if p, _ := Find("relay"); len(p.KeyPriceRates) != 1 || p.KeyPriceRates[plain] != 2 {
		t.Fatalf("kept: %v", p.KeyPriceRates)
	}
}

func TestKeyPriceRateOnASubscription(t *testing.T) {
	user := isolatedKeyHome(t)
	if err := SetKeyPriceRate("codex", user, new(0.5)); err == nil {
		t.Fatal("a subscription's account got a key's rate")
	}
}

func TestParseKeyPriceRate(t *testing.T) {
	for in, want := range map[string]float64{"0.8": 0.8, "1.5x": 1.5, "×1.2": 1.2, " 2 ": 2, "X0.5": 0.5} {
		r, err := ParseKeyPriceRate(in)
		if err != nil || r == nil || *r != want {
			t.Errorf("%q: %v %v", in, r, err)
		}
	}
	for _, in := range []string{"default", "Provider", "off", "-"} {
		if r, err := ParseKeyPriceRate(in); err != nil || r != nil {
			t.Errorf("%q: %v %v", in, r, err)
		}
	}
	for _, in := range []string{"0", "abc", "1001", "0.1234", ""} {
		if _, err := ParseKeyPriceRate(in); err == nil {
			t.Errorf("%q taken", in)
		}
	}
}
