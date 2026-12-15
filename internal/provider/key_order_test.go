package provider

import (
	"bytes"
	"os"
	"reflect"
	"testing"

	"github.com/yetone/magpie/internal/testenv"
)

func TestKeyOrderValidation(t *testing.T) {
	for _, order := range [][]string{nil, {"a"}, {"a", "a"}, {"a", "other"}, {"a", "b", "c"}} {
		if validateKeyOrder([]string{"a", "b"}, order) == nil {
			t.Fatalf("accepted %v", order)
		}
	}
	if err := validateKeyOrder([]string{"a", "b"}, []string{"b", "a"}); err != nil {
		t.Fatal(err)
	}
}

func TestKeyOrderKeysAllRoutingModes(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for _, mode := range []string{"", Ordered, Rotate, LeastUsed} {
		p := Provider{ID: "arrange-test", Name: "Arrange", Chat: "https://example.invalid/v1", Key: "primary", KeyName: "Personal", KeyProtocol: Chat, Routing: mode,
			Keys: []KeyAccount{{Name: "Off", Key: "disabled", Off: true, Protocol: Chat}, {Name: "Extra", Key: "extra", Protocol: Anthropic}, {Name: "Last", Key: "last"}}}
		if err := Save(p); err != nil {
			t.Fatal(err)
		}
		order := []string{keyID("extra"), keyID("last"), keyID("disabled"), keyID("primary")}
		if err := SetKeyOrder(p.ID, order); err != nil {
			t.Fatal(err)
		}
		got, err := Find(p.ID)
		if err != nil {
			t.Fatal(err)
		}
		var displayed []string
		for _, k := range got.KeyList() {
			displayed = append(displayed, k.ID)
		}
		if !reflect.DeepEqual(displayed, order) || got.Routing != mode {
			t.Fatalf("displayed=%v, mode=%q", displayed, got.Routing)
		}
		want := []KeyAccount{{Name: "Extra", Key: "extra", Protocol: Anthropic}, {Name: "Last", Key: "last"}, p.first()}
		if !reflect.DeepEqual(got.KeysOn(), want) || !got.Keys[1].Off {
			t.Fatalf("routing/credentials changed: %+v", got.KeysOn())
		}
		if got.KeyList()[0].ID != keyID(got.KeysOn()[0].Key) || !got.KeyList()[0].Active {
			t.Fatal("First does not match routing")
		}
		if load().Providers[0].Key != "extra" {
			t.Fatal("priority not persisted")
		}
		before, _ := os.ReadFile(Path())
		for _, invalid := range [][]string{{order[0], order[0], order[2], order[3]}, {order[2], order[0], order[1], order[3]}, order[:3]} {
			if err := SetKeyOrder(p.ID, invalid); err == nil {
				t.Fatalf("accepted %v", invalid)
			}
			after, _ := os.ReadFile(Path())
			if !bytes.Equal(before, after) {
				t.Fatal("invalid order changed the store")
			}
		}
		if err := UseKey(p.ID, keyID("primary")); err != nil {
			t.Fatal(err)
		}
		got, _ = Find(p.ID)
		if got.KeyList()[0].ID != keyID("primary") || got.KeysOn()[0].Key != "primary" {
			t.Fatal("Make first did not move routing and display together")
		}
	}
}
