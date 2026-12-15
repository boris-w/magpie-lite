//go:build windows && !nogui

package gui

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// shangyuan0818 on X: with Settings' AutoRestart, the window a restart by
// itself brings back flashed on the taskbar, asking for attention, while
// the user was in another app. The new magpie, started by the old one in
// the background, has no right to the foreground; Wails' Show (SW_SHOW)
// and Focus (SetForegroundWindow) ask for it all the same, and Windows
// answers a refused ask by flashing the window's taskbar button until it
// is clicked. Where the ask is allowed (nobody at the keyboard for a
// while), the window took the foreground from the app in front instead.
// Brought back quietly, it is shown behind, neither activated nor asking
// for attention, its page drawn. One closed to the tray stays hidden.
//
// The windows are real, so this runs where Windows has a desktop the user
// sees: on the Windows box's signed-in session, not over ssh (session 0).
const testQuietShowEnv = "MAGPIE_TEST_QUIET_SHOW"

func TestRestartBySelfAsksNoAttention(t *testing.T) {
	var session uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session); err != nil || session == 0 {
		t.Skip("no interactive desktop (session 0): run it in the signed-in session")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"window", "tray"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, self, "-test.run=^$")
			cmd.Env = append(os.Environ(), testQuietShowEnv+"="+mode, "XDG_CONFIG_HOME="+t.TempDir(), "LOCALAPPDATA="+t.TempDir())
			out, err := cmd.CombinedOutput()
			t.Logf("%s", out)
			if err != nil || !strings.Contains(string(out), "quiet: ok") {
				t.Fatalf("%s: %v", mode, err)
			}
		})
	}
}

var (
	procRegisterShellHookWindow = user32.NewProc("RegisterShellHookWindow")
	procRegisterWindowMessageW  = user32.NewProc("RegisterWindowMessageW")
	procCreateWindowExW         = user32.NewProc("CreateWindowExW")
	procDestroyWindow           = user32.NewProc("DestroyWindow")
)
