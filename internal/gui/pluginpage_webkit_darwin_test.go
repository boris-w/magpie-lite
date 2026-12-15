//go:build darwin && cgo && !nogui

package gui

import (
	"strings"
	"testing"
	"time"
)

// A plugin's page in the real window: WKWebView serves it on wails://, not
// the http:// Playwright tests on, and its sandboxed frame has an origin of
// its own. Under pagePolicy, served as the app serves it (ownWindow names
// the scheme), its stylesheet and its scripts load there.
func TestPluginPageLoadsItsFilesInTheWindow(t *testing.T) {
	out, err := runAppKit(t, 30*time.Second, []string{"MAGPIE_TEST_PLUGIN_PAGE=1"})
	if err != nil || !strings.Contains(string(out), "plugin page: styled script") {
		t.Fatalf("plugin page: %v\n%s", err, out)
	}
}
