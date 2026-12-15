//go:build darwin && cgo && !nogui

package gui

import (
	"strings"
	"testing"
	"time"
)

// A click on the Dock icon with the window open on another Space goes to
// that Space; one closed or minimised opens on the user's (#1252). A test
// can't make or switch Spaces, so it checks what decides them: an open
// window doesn't move to the active Space when magpie is activated, and one
// shown from closed or minimised does, while it is shown.
func TestDockReopenKeepsTheWindowsSpace(t *testing.T) {
	out, err := runAppKit(t, 30*time.Second, []string{"MAGPIE_TEST_DOCK_REOPEN=1"})
	if err != nil || !strings.Contains(string(out), "dock reopen: ok") {
		t.Fatalf("dock reopen: %v\n%s", err, out)
	}
}
