package provider

import (
	"fmt"
	"slices"
	"testing"
)

// A Remote magpie's other addresses (evjohnicu on X) are kept as its
// address is, however typed: a bare host and port is http, an API's path
// comes off, each once, none the same as its own; what can't be asked is
// refused. A preset keeps none (a custom provider's: custom_addresses_test.go).
func TestRemoteMagpieOtherAddressesSaved(t *testing.T) {
	azureHome(t)
	err := Save(Provider{ID: "office", Preset: RemoteMagpiePreset, Key: "sk-magpie-x", Chat: "192.168.1.20:3425",
		Addresses: []string{"100.101.2.3:3425/v1", " ", "http://192.168.1.20:3425/", "HTTP://100.101.2.3:3425/", "https://office.example.ts.net/magpie/v1/messages"}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := Find("office")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"http://100.101.2.3:3425", "https://office.example.ts.net/magpie"}; !slices.Equal(p.Addresses, want) {
		t.Errorf("saved %q, want %q", p.Addresses, want)
	}
	// its certificate settings reach the other addresses' hosts too
	if hosts := p.UncheckedHosts(); !slices.Contains(hosts, "https://office.example.ts.net/magpie") {
		t.Errorf("unchecked hosts %q", hosts)
	}
	for _, bad := range [][]string{{"ftp://100.101.2.3"}, {"http://a b:3425"}, {"http://a:1/?b=1"}} {
		if err := Save(Provider{ID: "office", Preset: RemoteMagpiePreset, Key: "sk-magpie-x", Chat: "192.168.1.20:3425", Addresses: bad}); err == nil {
			t.Errorf("%q saved", bad)
		}
	}
	var many []string
	for i := range maxAddresses + 1 {
		many = append(many, fmt.Sprintf("http://10.0.0.%d:3425", i+1))
	}
	if err := Save(Provider{ID: "office", Preset: RemoteMagpiePreset, Key: "sk-magpie-x", Chat: "192.168.1.20:3425", Addresses: many}); err == nil {
		t.Errorf("%d addresses saved", len(many))
	}
	if q := normalize(Provider{ID: "openrouter", Preset: "openrouter", Key: "sk-or", Addresses: []string{"http://10.0.0.1"}}); q.Addresses != nil {
		t.Errorf("a preset kept %q", q.Addresses)
	}
}
