package gui

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// The browser should see the same version as the installed gateway.
func TestBootNamesTheVersionThatServedThePage(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", h+"/.config")
	t.Setenv("XDG_CACHE_HOME", h+"/.cache")
	oldVersion := Version
	Version = "0.1.777"
	defer func() { Version = oldVersion }()
	rec := httptest.NewRecorder()
	Handler(nil, nil).ServeHTTP(rec, httptest.NewRequest("GET", "/boot.js", nil))
	if !strings.Contains(rec.Body.String(), `"version":"0.1.777"`) {
		t.Fatalf("boot.js doesn't name the version: %s", rec.Body)
	}
}
