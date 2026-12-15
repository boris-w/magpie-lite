package library

import (
	"slices"
	"strings"
	"testing"
)

// What ships with magpie: every featured and popular server's id is one
// the site takes (site/pluginstats.js's validServer), so none is dropped
// there or names more than a catalog id.
func TestPublicServerIDsAreCatalogIDs(t *testing.T) {
	ok := func(id string) bool {
		if id == "" || len(id) > 200 {
			return false
		}
		parts := strings.Split(id, "/")
		if len(parts) > 2 {
			return false
		}
		for _, p := range parts {
			if p == "" || !(p[0] >= 'a' && p[0] <= 'z' || p[0] >= 'A' && p[0] <= 'Z' || p[0] >= '0' && p[0] <= '9') {
				return false
			}
			for _, c := range p {
				if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
					return false
				}
			}
		}
		return true
	}
	for _, m := range append(slices.Clone(featured), popularServers()...) {
		if !ok(m.ID) {
			t.Errorf("market id %q is not one the site takes", m.ID)
		}
	}
}
