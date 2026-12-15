//go:build darwin && cgo && !nogui

package gui

import (
	"strings"
	"testing"
	"time"
)

// Mitsuha on Discord (v0.1.1364) and audie: after an update the Mac's menu
// bar icon was gone, and quitting and reopening didn't bring it back. From
// v0.1.1354 a restart to update hands the gateway over, and the magpie
// before hid its item with setVisible:NO. AppKit keeps that in the app's
// defaults ("NSStatusItem VisibleCC Item-0" = 0), so the new version's item
// and every later one started hidden. The hide leaves nothing kept, and a
// hide an older magpie kept is undone once per computer; a later one is
// the user's and stays.
func TestHandoverLeavesTheMenuBarIconForTheNextMagpie(t *testing.T) {
	out, err := runAppKit(t, 30*time.Second, []string{"MAGPIE_TEST_TRAY_SHOWN=1"})
	if err != nil || !strings.Contains(string(out), "tray shown: ok") {
		t.Fatalf("tray shown: %v\n%s", err, out)
	}
}
