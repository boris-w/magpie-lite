//go:build darwin && cgo && !nogui

package gui

import (
	"strings"
	"testing"
	"time"
)

// nb5p on Discord (macOS 26): Ice put magpie's menu bar icon back in its
// hidden section after every update, and after a plain quit and reopen,
// however often it was moved out. AppKit keeps where the item sits by its
// autosave name ("NSStatusItem Preferred Position Item-0"), and Wails
// removes the item as the app quits, which forgets it: the next magpie's
// item started at the default spot. Renamed first, the removal forgets
// nothing kept.
func TestQuitKeepsTheMenuBarIconsPlace(t *testing.T) {
	for _, c := range []struct{ keep, want string }{
		{"0", "tray place: forgotten"}, // the cause, without the fix
		{"1", "tray place: kept"},
		// imty42 on X, #3873: the magpie handing over to the new version
		// hides its item, and setVisible:NO forgets the place the new
		// version's Item-0 shares
		{"handover", "tray place: kept"},
	} {
		out, err := runAppKit(t, 30*time.Second, []string{"MAGPIE_TEST_TRAY_PLACE=" + c.keep})
		if err != nil || !strings.Contains(string(out), c.want) {
			t.Fatalf("keep %s: want %q: %v\n%s", c.keep, c.want, err, out)
		}
	}
}
