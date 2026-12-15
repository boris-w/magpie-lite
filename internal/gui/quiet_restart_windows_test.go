//go:build windows && !nogui

package gui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// aquaarboraurum on X: the window a restart to update brings back is
// white, every time, its title bar there and its page alive; a restart by
// hand, or a reload, draws it. The restart is played here as magpie makes
// it on Windows: an old process with its window up starts the new one
// detached (update's launch), marks the restart as one by itself
// (markQuietRestart) and quits; the new one waits for it to go
// (AwaitPredecessor), for its WebView2 profile (webView2Ready), reads the
// mark and opens its window as the app does (openMain). The new window's
// page must be drawn: its own pixels (PrintWindow) not white, and the
// page told it is visible.
//
// The windows are real, so this runs on the Windows box's signed-in
// session, not over ssh (session 0).
const testRestartDrawEnv = "MAGPIE_TEST_RESTART_DRAW"

func TestRestartedWindowIsDrawn(t *testing.T) {
	var session uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session); err != nil || session == 0 {
		t.Skip("no interactive desktop (session 0): run it in the signed-in session")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"quiet", "asked", "quiet-behind", "asked-behind", "quiet-behind-max", "asked-behind-max", "quiet-cover", "asked-cover", "quiet-cover-max", "quiet-cloak", "asked-cloak", "quiet-min", "quiet-min-max"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
			defer cancel()
			// not t.TempDir: WebView2's processes still hold files in it
			home, err := os.MkdirTemp("", "magpie-restart-draw-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(home)
			result := filepath.Join(home, "result.txt")
			cmd := exec.CommandContext(ctx, self, "-test.run=^$")
			cmd.Env = append(os.Environ(), testRestartDrawEnv+"=old,"+mode+","+result,
				"XDG_CONFIG_HOME="+filepath.Join(home, "config"), "LOCALAPPDATA="+filepath.Join(home, "local"), "APPDATA="+filepath.Join(home, "roaming"))
			out, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(out), "restart draw: old done") {
				t.Fatalf("old: %v\n%s", err, out)
			}
			var got []byte
			for deadline := time.Now().Add(90 * time.Second); ; time.Sleep(250 * time.Millisecond) {
				if got, err = os.ReadFile(result); err == nil && strings.Contains(string(got), "restart draw: end") {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("the new one wrote nothing in time: %s", got)
				}
			}
			for _, l := range strings.Split(strings.TrimSpace(string(got)), "\n") {
				t.Log(strings.TrimSpace(l))
			}
			if !strings.Contains(string(got), "restart draw: ok") {
				t.Fatalf("%s: the window the restart brought back wasn't drawn", mode)
			}
		})
	}
}
