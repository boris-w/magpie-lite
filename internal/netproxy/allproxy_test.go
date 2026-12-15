package netproxy

import (
	"testing"
)

func TestNoProxyList(t *testing.T) {
	for _, c := range []struct {
		host, list string
		want       bool
	}{
		{"github.com", "", false},
		{"github.com", "github.com", true},
		{"objects.github.com", "github.com", true},
		{"notgithub.com", "github.com", false},
		{"api.example.com", "*.example.com", true},
		{"example.com", ".example.com", true},
		{"example.com", "example.com:443", true},
		{"localhost", "", true},
	} {
		if got := noProxy(c.host, c.list); got != c.want {
			t.Errorf("noProxy(%q, %q) = %v, want %v", c.host, c.list, got, c.want)
		}
	}
}
