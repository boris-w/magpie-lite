//go:build darwin && cgo && !nogui

package gui

import (
	"strings"
	"testing"
	"time"
)

// #2141: with Chrome full screen, a click on the menu bar icon showed the
// quick panel on the desktop Space it was first shown on, out of sight. A
// test can't make a full-screen Space, so it checks what decides it on the
// real window: the panel, made at start and made again after lightweight
// mode let it go, is on every Space and over a full-screen app's, and is
// shown and hidden with that set, without activating magpie (activated,
// the Mac took the user to the Space of magpie's other windows). Placed by
// the tray icon, it is at a menu bar extra's level, not the pop-up menu
// level Wails' PositionWindow gives it, where WeChat's screenshot couldn't
// draw over it (zyh6036 on X).
func TestPanelJoinsFullScreenSpaces(t *testing.T) {
	out, err := runAppKit(t, 30*time.Second, []string{"MAGPIE_TEST_PANEL_SPACE=1"})
	if err != nil || !strings.Contains(string(out), "panel space: ok") {
		t.Fatalf("panel space: %v\n%s", err, out)
	}
}
