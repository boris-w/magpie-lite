package provider

import (
	"testing"
	"time"

	"github.com/yetone/magpie/internal/settings"
)

// A rate window (#2463) holds a time of day, and a window that crosses
// midnight belongs to the day it starts on.

// atLocal is a time on this computer's clock, so a window and the time
// asked of it are always in one zone whatever the test runs under.
func atLocal(y int, mo time.Month, d, h, mi int) time.Time {
	return time.Date(y, mo, d, h, mi, 0, 0, time.Local)
}

func TestParseClock(t *testing.T) {
	good := map[string]int{
		"00:00": 0, "09:00": 540, "9:30": 570, "23:59": 1439, "24:00": 1440, " 8:05 ": 485,
	}
	for s, want := range good {
		if n, ok := ParseClock(s); !ok || n != want {
			t.Errorf("ParseClock(%q) = %d, %v; want %d, true", s, n, ok, want)
		}
	}
	for _, s := range []string{"", "9", "9:5", "09:60", "24:01", "25:00", "ab:cd", "-1:00", "1:2:3", "0900"} {
		if n, ok := ParseClock(s); ok {
			t.Errorf("ParseClock(%q) = %d taken", s, n)
		}
	}
}

func TestCheckRateWindows(t *testing.T) {
	ok := []RateWindow{
		{Start: "09:00", End: "12:00", Rate: 3},
		{Days: []int{1, 2, 3, 4, 5}, Start: "22:00", End: "06:00", Rate: 0.5},
		{Start: "00:00", End: "24:00", Rate: 1000},
	}
	if bad := CheckRateWindows(ok); bad != "" {
		t.Fatalf("good windows: %s", bad)
	}
	bad := []struct {
		name string
		ws   []RateWindow
	}{
		{"nine windows", make([]RateWindow, RateWindowsMax+1)},
		{"bad start", []RateWindow{{Start: "9", End: "12:00", Rate: 2}}},
		{"bad end", []RateWindow{{Start: "09:00", End: "24:01", Rate: 2}}},
		{"start 24:00", []RateWindow{{Start: "24:00", End: "06:00", Rate: 2}}},
		{"empty span", []RateWindow{{Start: "09:00", End: "09:00", Rate: 2}}},
		{"day 7", []RateWindow{{Days: []int{7}, Start: "09:00", End: "12:00", Rate: 2}}},
		{"empty model ID", []RateWindow{{Models: []string{""}, Start: "09:00", End: "12:00", Rate: 2}}},
		{"rate 0", []RateWindow{{Start: "09:00", End: "12:00", Rate: 0}}},
		{"rate negative", []RateWindow{{Start: "09:00", End: "12:00", Rate: -1}}},
		{"rate over 1000", []RateWindow{{Start: "09:00", End: "12:00", Rate: 1000.5}}},
		{"rate four decimals", []RateWindow{{Start: "09:00", End: "12:00", Rate: 0.1234}}},
	}
	for _, x := range bad {
		if CheckRateWindows(x.ws) == "" {
			t.Errorf("%s taken", x.name)
		}
	}
}

func TestRateAt(t *testing.T) {
	// any Tuesday; the days are taken from the day itself, so the test
	// stands in every zone and on every calendar
	day := atLocal(2026, 10, 20, 10, 0)
	if day.Weekday() != time.Tuesday {
		t.Fatalf("2026-10-20 is a %v", day.Weekday())
	}
	tue := []int{int(time.Tuesday)}

	// in from the start, out at the end
	ws := []RateWindow{{Start: "09:00", End: "12:00", Rate: 3}}
	if r := RateAt(ws, atLocal(2026, 10, 20, 9, 0)); r != 3 {
		t.Errorf("at the start: %v", r)
	}
	if r := RateAt(ws, atLocal(2026, 10, 20, 11, 59)); r != 3 {
		t.Errorf("a minute before the end: %v", r)
	}
	if r := RateAt(ws, atLocal(2026, 10, 20, 12, 0)); r != 0 {
		t.Errorf("at the end: %v", r)
	}

	// across midnight, every day: in before, in after
	ws = []RateWindow{{Start: "22:00", End: "06:00", Rate: 0.5}}
	for _, x := range []struct{ h, mi int }{{21, 59}, {6, 0}, {12, 0}} {
		if r := RateAt(ws, atLocal(2026, 10, 20, x.h, x.mi)); r != 0 {
			t.Errorf("outside 22:00-06:00 at %02d:%02d: %v", x.h, x.mi, r)
		}
	}
	for _, x := range []struct{ h, mi int }{{22, 0}, {23, 59}, {0, 0}, {5, 59}} {
		if r := RateAt(ws, atLocal(2026, 10, 20, x.h, x.mi)); r != 0.5 {
			t.Errorf("inside 22:00-06:00 at %02d:%02d: %v", x.h, x.mi, r)
		}
	}

	// across midnight on Tuesdays only: the early hours read as Tuesday's,
	// so Tuesday 22:00 into Wednesday 06:00, not Wednesday's night
	ws = []RateWindow{{Days: tue, Start: "22:00", End: "06:00", Rate: 2}}
	if r := RateAt(ws, atLocal(2026, 10, 20, 23, 0)); r != 2 {
		t.Errorf("Tuesday 23:00: %v", r)
	}
	if r := RateAt(ws, atLocal(2026, 10, 21, 5, 0)); r != 2 {
		t.Errorf("Wednesday 05:00, still Tuesday's window: %v", r)
	}
	if r := RateAt(ws, atLocal(2026, 10, 21, 22, 30)); r != 0 {
		t.Errorf("Wednesday 22:30, a Wednesday night: %v", r)
	}

	// the first window that holds the time wins
	ws = []RateWindow{
		{Start: "09:00", End: "12:00", Rate: 3},
		{Start: "00:00", End: "24:00", Rate: 0.5},
	}
	if r := RateAt(ws, atLocal(2026, 10, 20, 10, 0)); r != 3 {
		t.Errorf("the first of two: %v", r)
	}
	if r := RateAt(ws, atLocal(2026, 10, 20, 15, 0)); r != 0.5 {
		t.Errorf("the second of two: %v", r)
	}

	// a time written in another zone is read on this computer's clock: a
	// call reported as "…Z" is the same instant as the local one
	ws = []RateWindow{{Start: "10:00", End: "14:00", Rate: 3}}
	in := atLocal(2026, 10, 20, 11, 0)
	for _, z := range []*time.Location{time.UTC, time.FixedZone("far", -11*3600), time.FixedZone("east", 14*3600)} {
		if r := RateAt(ws, in.In(z)); r != 3 {
			t.Errorf("local 11:00 written in %s (%v): %v", z, in.In(z), r)
		}
	}

	// a window that can't be read stands aside, and none at all is 0
	if r := RateAt([]RateWindow{{Start: "bad", End: "12:00", Rate: 3}}, atLocal(2026, 10, 20, 10, 0)); r != 0 {
		t.Errorf("an unreadable window: %v", r)
	}
	if r := RateAt(nil, atLocal(2026, 10, 20, 10, 0)); r != 0 {
		t.Errorf("no window: %v", r)
	}
}

// A template weighs a model by its price without the provider's rate
// windows (#2463): the hour a template is made in says nothing about how
// strong a model is, so a peak window never makes a relay's model read
// as a flagship.
func TestTemplateModelsLeaveTheRateWindowOut(t *testing.T) {
	priceHome(t)
	if err := settings.Save(settings.Settings{ModelPrices: map[string]settings.ModelPrice{"relay/obscure-lab-ultra": statePrice(5)}}); err != nil {
		t.Fatal(err)
	}
	if err := Save(Provider{ID: "relay", Name: "Relay", Chat: "https://relay.example.com/v1", Key: "k",
		Models:      []string{"obscure-lab-ultra"},
		RateWindows: []RateWindow{{Start: "00:00", End: "24:00", Rate: 3}}}); err != nil {
		t.Fatal(err)
	}
	var seen bool
	for _, r := range templateModels() {
		if r.e.Provider.ID == "relay" && r.e.Model == "obscure-lab-ultra" {
			seen = true
			if r.out != 5 {
				t.Errorf("the template weighs it at %v out, want the set 5, not the window's 3×", r.out)
			}
		}
	}
	if !seen {
		t.Fatal("the relay's model is not among the template's")
	}
}

// A zero time is a price asked with no call's time, a memo many calls
// share (the Requests tab's gateway blocks): no window holds it, however
// wide, so the memo is the base and each call's own time is read after.
func TestRateAtZeroTimeIsTheBase(t *testing.T) {
	all := []RateWindow{{Start: "00:00", End: "24:00", Rate: 3}}
	if r := RateAt(all, time.Time{}); r != 0 {
		t.Fatalf("zero time: %v, want 0", r)
	}
	if r := RateAt(all, time.Now()); r != 3 {
		t.Fatalf("now in an all-day window: %v, want 3", r)
	}
}
