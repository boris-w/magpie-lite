package provider

import (
	"testing"
	"time"
)

func offOf(t *testing.T, id string) (bool, *time.Time) {
	t.Helper()
	p, err := Find(id)
	if err != nil {
		t.Fatal(err)
	}
	return p.Off, p.OffUntilAt()
}

// switched on, or off again with no time, by hand: no time is kept that
// would switch it on later. A time already past switches it on.
func TestProviderOffByHandForgetsItsTime(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	now := time.Date(2026, 12, 11, 9, 30, 0, 0, time.UTC)
	holdOffClock(t, &now)
	if err := Save(Provider{ID: "relay", Name: "Relay", Chat: "https://relay.test/v1", Key: "sk-one-1111"}); err != nil {
		t.Fatal(err)
	}
	if err := SetOffFor("relay", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := SetOff("relay", true); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Hour)
	if off, at := offOf(t, "relay"); !off || at != nil {
		t.Fatalf("off until switched on came back: off %v until %v", off, at)
	}
	if err := SetOffFor("relay", now); err != nil {
		t.Fatal(err)
	}
	if off, _ := offOf(t, "relay"); off {
		t.Fatal("a time already past left it off")
	}
	// on by hand before its time: no time left behind
	if err := SetOffFor("relay", now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := SetOff("relay", false); err != nil {
		t.Fatal(err)
	}
	for _, p := range load().Providers {
		if p.ID == "relay" && p.OffUntil != "" {
			t.Fatalf("on by hand kept %q", p.OffUntil)
		}
	}
}

// a time that doesn't read is reached: never off for good by a value no
// one can see
func TestProviderUnreadableOffTimeIsOn(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	if err := Save(Provider{ID: "relay", Name: "Relay", Chat: "https://relay.test/v1", Key: "sk-one-1111", Off: true, OffUntil: "next tuesday"}); err != nil {
		t.Fatal(err)
	}
	if off, _ := offOf(t, "relay"); off {
		t.Fatal("an unreadable time left it off")
	}
}
