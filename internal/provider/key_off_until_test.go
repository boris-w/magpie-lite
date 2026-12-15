package provider

import (
	"testing"
	"time"
)

// keysOnOf is the keys p uses, as the gateway reads them.
func keysOnOf(t *testing.T, id string) []string {
	t.Helper()
	p, err := Find(id)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, k := range p.KeysOn() {
		out = append(out, k.Key)
	}
	return out
}

// turned on by hand before its time, or off again with no time, a key
// keeps no time that would turn it on later
func TestKeyOnByHandForgetsItsTime(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	now := time.Date(2026, 12, 3, 1, 52, 0, 0, time.UTC)
	holdOffClock(t, &now)
	if err := Save(Provider{ID: "relay", Name: "Relay", Chat: "https://relay.test/v1", Key: "sk-one-1111"}); err != nil {
		t.Fatal(err)
	}
	if err := AddKey("relay", "", "sk-two-2222", ""); err != nil {
		t.Fatal(err)
	}
	if err := SetKeyOffFor("relay", keyID("sk-two-2222"), now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := SetKeyOn("relay", keyID("sk-two-2222"), false); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Hour)
	if got := keysOnOf(t, "relay"); len(got) != 1 {
		t.Fatalf("off until turned on came back: %v", got)
	}
	// a time already past turns it on
	if err := SetKeyOffFor("relay", keyID("sk-two-2222"), now); err != nil {
		t.Fatal(err)
	}
	if got := keysOnOf(t, "relay"); len(got) != 2 {
		t.Fatalf("a past time: %v", got)
	}
	// the last key on stays on, timed or not
	if err := SetKeyOffFor("relay", keyID("sk-one-1111"), now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := SetKeyOffFor("relay", keyID("sk-two-2222"), now.Add(time.Hour)); err == nil {
		t.Fatal("stopped the last key on")
	}
}

// a time that doesn't read is reached: never off for good by a value no
// one can see
func TestKeyUnreadableTimeIsOn(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	if err := Save(Provider{ID: "relay", Name: "Relay", Chat: "https://relay.test/v1", Key: "sk-one-1111",
		Keys: []KeyAccount{{Key: "sk-two-2222", Off: true, OffUntil: "next tuesday"}}}); err != nil {
		t.Fatal(err)
	}
	if got := keysOnOf(t, "relay"); len(got) != 2 {
		t.Fatalf("keys on: %v", got)
	}
}
