package provider

import (
	"testing"
)

// A factor is above 0 up to 1000 with four decimals at most; one kept
// wrong in the file, or 1, is dropped on Save, and key ids are kept in
// lower case.
func TestKeyRateFactorOK(t *testing.T) {
	for _, f := range []float64{0.0001, 0.5, 1.25, 3, 1000} {
		if e := KeyRateFactorOK(f); e != "" {
			t.Errorf("%v: %s", f, e)
		}
	}
	for _, f := range []float64{0, -1, 1000.5, 1.23456} {
		if KeyRateFactorOK(f) == "" {
			t.Errorf("%v taken", f)
		}
	}
	priceHome(t)
	if err := Save(Provider{ID: "relay", Name: "Relay", Chat: "https://relay.test/v1", Key: "sk-a", TopUpRate: 0.07,
		KeyRateFactors: map[string]float64{"AAAA": 1.5, "bbbb": 1, "cccc": 0, "dddd": 2.00001}}); err != nil {
		t.Fatal(err)
	}
	p, _ := Find("relay")
	if len(p.KeyRateFactors) != 1 || p.KeyRateFactors["aaaa"] != 1.5 {
		t.Fatalf("kept %v", p.KeyRateFactors)
	}
	if p.KeyRateFactor("AAAA") != 1.5 || p.KeyRateFactor("dddd") != 1 {
		t.Fatalf("read %v %v", p.KeyRateFactor("AAAA"), p.KeyRateFactor("dddd"))
	}
}

func TestParseKeyRateFactor(t *testing.T) {
	for in, want := range map[string]float64{"1.5": 1.5, "1.5x": 1.5, "×0.8": 0.8, " 2 ": 2} {
		f, err := ParseKeyRateFactor(in)
		if err != nil || f == nil || *f != want {
			t.Errorf("%q: %v %v", in, f, err)
		}
	}
	for _, in := range []string{"default", "off", "none", "-"} {
		if f, err := ParseKeyRateFactor(in); err != nil || f != nil {
			t.Errorf("%q: %v %v", in, f, err)
		}
	}
	for _, in := range []string{"", "--help", "lots", "0", "-1", "1001", "1.00001"} {
		if f, err := ParseKeyRateFactor(in); err == nil {
			t.Errorf("%q taken as %v", in, *f)
		}
	}
}
