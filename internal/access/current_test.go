package access

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRetiredScopeCannotBecomeAGatewayKey(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	normal, err := Update("add-key", Change{Name: "normal"})
	if err != nil {
		t.Fatal(err)
	}
	keys, err := load()
	if err != nil {
		t.Fatal(err)
	}
	keys = append(keys,
		Key{ID: "legacy", Secret: "legacy-test"},
		Key{ID: "marked", Secret: "marked-test", Retired: true, Issues: true, Admin: "any"},
		Key{ID: "child", Secret: "child-test", Issuer: "marked"},
	)
	if err := save(keys); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(Path()), "browser-key"), []byte("legacy\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var c Change
	if err := json.Unmarshal([]byte(`{"name":"old request","browser":true}`), &c); err != nil {
		t.Fatal(err)
	}
	if _, err := Update("add-key", c); err == nil {
		t.Fatal("unsupported scope created a key")
	}
	for _, secret := range []string{"legacy-test", "marked-test", "child-test"} {
		if _, ok := Authenticate(secret); ok {
			t.Fatal("retired credential accepted")
		}
	}
	for _, id := range []string{"legacy", "marked"} {
		if On(id) {
			t.Fatal("retired key active")
		}
		if _, err := Update("on-key", Change{Key: id}); err == nil {
			t.Fatal("enabled a retired key")
		}
	}
	listed, err := List()
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range listed {
		if k.ID == "legacy" || k.ID == "marked" {
			t.Fatal("retired key offered for reuse")
		}
	}
	if who, ok := Authenticate(normal); !ok || who.ReadOnly {
		t.Fatal("unrelated key changed")
	}
}

// Current says whether the key an identity was read from still lets it in:
// not once it is turned off, removed or expired, or once its secret is
// rotated (the old secret no longer does).
func TestCurrent(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var secrets []string
	for _, name := range []string{"Off", "Removed", "Rotated", "Kept"} {
		s, err := Update("add-key", Change{Name: name})
		if err != nil {
			t.Fatal(err)
		}
		secrets = append(secrets, s)
	}
	var who []Identity
	for _, s := range secrets {
		w, err := Check(s)
		if err != nil {
			t.Fatal(err)
		}
		if !Current(w) {
			t.Fatal("a key that is on isn't current:", w.KeyName)
		}
		who = append(who, w)
	}
	if Current(Identity{KeyID: who[0].KeyID}) {
		t.Fatal("an identity read from no secret is current")
	}
	if _, err := Update("off-key", Change{Key: who[0].KeyID}); err != nil {
		t.Fatal(err)
	}
	if _, err := Update("remove-key", Change{Key: who[1].KeyID}); err != nil {
		t.Fatal(err)
	}
	rotated, err := Update("rotate-key", Change{Key: who[2].KeyID})
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{false, false, false, true} {
		if got := Current(who[i]); got != want {
			t.Errorf("%s: Current = %v, want %v", who[i].KeyName, got, want)
		}
	}
	if w, err := Check(rotated); err != nil || !Current(w) {
		t.Fatal("the rotated secret:", err)
	}
	if _, err := Update("on-key", Change{Key: who[0].KeyID}); err != nil {
		t.Fatal(err)
	}
	if !Current(who[0]) {
		t.Fatal("a key turned on again isn't current")
	}
}
