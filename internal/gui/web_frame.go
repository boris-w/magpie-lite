package gui

import (
	"net/http"
	"slices"
	"strings"

	"github.com/yetone/magpie/internal/settings"
)

// Only the window's own top-level page may call its local API.
func apiFramed(r *http.Request) bool {
	if !strings.HasPrefix(r.URL.Path, "/api/") {
		return false
	}
	if r.Header.Get("Origin") == "null" {
		return true
	}
	switch r.Header.Get("Sec-Fetch-Dest") {
	case "iframe", "frame", "embed", "object":
		return true
	}
	return r.Header.Get("Sec-Fetch-Site") == "cross-site" && r.Header.Get("Sec-Fetch-Dest") != "document"
}

// Sidebar groups in the order used by index.html.
var navGroups = []string{"work", "models", "insights"}

// navFolded is what boot.js says is folded: the groups settings.json
// keeps, in the sidebar's order, a name it doesn't know left out
func navFolded(s settings.Settings) []string {
	var out []string
	for _, g := range navGroups {
		if slices.Contains(s.NavFolded, g) {
			out = append(out, g)
		}
	}
	return out
}
