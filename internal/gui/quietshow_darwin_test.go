//go:build darwin && cgo && !nogui

package gui

import (
	"strings"
	"testing"
	"time"
)

// StringKe on X: a restart by itself brings the main window back when it
// was open, and eating_dream on X: not over what the user was doing. The
// window a restart by itself opens (quietShow) is open, behind the window
// in front (here one covering it whole, as the app the user is in), and
// magpie doesn't come to the front. makeKeyAndOrderFront alone put it in
// front of that window.
func TestQuietShowStaysBehind(t *testing.T) {
	out, err := runAppKit(t, 60*time.Second, []string{"MAGPIE_TEST_QUIET_BEHIND=1"})
	if strings.Contains(string(out), "quiet behind: skip") {
		t.Skipf("this session draws no windows:\n%s", out)
	}
	if err != nil || !strings.Contains(string(out), "quiet behind: ok") {
		t.Fatalf("quiet behind: %v\n%s", err, out)
	}
}
