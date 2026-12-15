package provider

import (
	"testing"
)

func TestSocketKeptAsSet(t *testing.T) {
	for v, want := range map[string]string{"auto": "auto", " On ": "on", "off": "off", "no": "off", "": "", "default": "", "maybe": ""} {
		if got := normalize(Provider{ID: "x", Socket: v}).Socket; got != want {
			t.Errorf("%q kept as %q, want %q", v, got, want)
		}
	}
}
