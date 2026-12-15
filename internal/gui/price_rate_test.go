package gui

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// A save's priceRate (#819): left out keeps the rate, null clears it, a
// number in range is taken and anything else is refused.
func TestPriceRateOf(t *testing.T) {
	for _, c := range []struct {
		raw  string
		r    float64
		keep bool
		bad  bool
	}{
		{"", 0, true, false},
		{"null", 0, false, false},
		{"0.8", 0.8, false, false},
		{"1.5", 1.5, false, false},
		{"0.1234", 0, false, true},
		{"-1", 0, false, true},
		{"1001", 0, false, true},
		{`"x"`, 0, false, true},
	} {
		r, keep, err := priceRateOf(json.RawMessage(c.raw))
		if (err != nil) != c.bad || r != c.r || keep != c.keep {
			t.Errorf("%q: %v %v %v", c.raw, r, keep, err)
		}
	}
}

// What a provider row says it bills at now (#2463) is the price rate times
// the window holding the time on this computer's clock, 0 for 1×, and
// /api/providers carries it: the browser's clock may be another zone's.
func TestRateNowOf(t *testing.T) {
	ws := []provider.RateWindow{{Start: "10:00", End: "14:00", Rate: 3}}
	peak := time.Date(2026, 10, 20, 11, 0, 0, 0, time.Local)
	off := time.Date(2026, 10, 20, 15, 0, 0, 0, time.Local)
	for _, c := range []struct {
		name string
		p    provider.Provider
		at   time.Time
		want float64
	}{
		{"price rate and window", provider.Provider{PriceRate: 2, RateWindows: ws}, peak, 6},
		{"price rate off the window", provider.Provider{PriceRate: 2, RateWindows: ws}, off, 2},
		{"window alone", provider.Provider{RateWindows: ws}, peak, 3},
		{"the peak written in UTC", provider.Provider{RateWindows: ws}, peak.UTC(), 3},
		{"nothing", provider.Provider{RateWindows: ws}, off, 0},
		{"a price rate with no window", provider.Provider{PriceRate: 2}, peak, 0},
		{"a window at 1×", provider.Provider{RateWindows: []provider.RateWindow{{Start: "10:00", End: "14:00", Rate: 1}}}, peak, 0},
	} {
		if got := rateNowOf(c.p, c.at); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	allDay := []provider.RateWindow{{Start: "00:00", End: "24:00", Rate: 3}}
	if got := providerInfo(provider.Provider{ID: "relay", RateWindows: allDay}).RateNow; got != 3 {
		t.Errorf("/api/providers' rateNow under an all-day 3× window: %v", got)
	}
}
