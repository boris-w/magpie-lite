//go:build windows && !nogui

package gui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// vsoullai on X (0.1.4096, Windows): the restart after an update didn't
// wait for the old magpie's WebView2 to let go of its profile folder, and
// the new magpie hung. The restart is played here as magpie makes it on
// Windows, with Wails' single instance on as the app has it: an old magpie
// with its window up starts the new one detached and quits; the new one
// starts as Run does (AwaitPredecessor, webView2Prepare's wait,
// application.New) and must come up with its own window and page.
// slow: the old one takes 25s to quit, past the 20s the start once waited.
//
// The windows are real, so this runs on the Windows box's signed-in
// session, not over ssh (session 0).
const testRestartWebViewEnv = "MAGPIE_TEST_RESTART_WEBVIEW"

func TestRestartWaitsForTheOldWebView(t *testing.T) {
	var session uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session); err != nil || session == 0 {
		t.Skip("no interactive desktop (session 0): run it in the signed-in session")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"quick", "slow"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
			defer cancel()
			// not t.TempDir: WebView2's processes still hold files in it
			home, err := os.MkdirTemp("", "magpie-restart-webview-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(home)
			result := filepath.Join(home, "result.txt")
			id := fmt.Sprintf("test.restart-webview.%d.%d", os.Getpid(), time.Now().UnixNano())
			cmd := exec.CommandContext(ctx, self, "-test.run=^$")
			cmd.Env = append(os.Environ(), testRestartWebViewEnv+"=old,"+mode+","+id+","+result,
				"XDG_CONFIG_HOME="+filepath.Join(home, "config"), "LOCALAPPDATA="+filepath.Join(home, "local"), "APPDATA="+filepath.Join(home, "roaming"))
			out, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(out), "restart webview: old done") {
				t.Fatalf("old: %v\n%s", err, out)
			}
			var got []byte
			for deadline := time.Now().Add(120 * time.Second); ; time.Sleep(250 * time.Millisecond) {
				if got, err = os.ReadFile(result); err == nil && strings.Contains(string(got), "restart webview: end") {
					break
				}
				if time.Now().After(deadline) {
					part, _ := os.ReadFile(result + ".part")
					nout, _ := os.ReadFile(result + ".out")
					t.Fatalf("%s: the new one never came up with its window: %s\n-- its output:\n%s", mode, part, nout)
				}
			}
			for _, l := range strings.Split(strings.TrimSpace(string(got)), "\n") {
				t.Log(strings.TrimSpace(l))
			}
			if !strings.Contains(string(got), "restart webview: ok") {
				t.Fatalf("%s: the new one didn't come up with its window", mode)
			}
		})
	}
}
