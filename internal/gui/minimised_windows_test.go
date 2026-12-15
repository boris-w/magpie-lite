//go:build windows && !nogui

package gui

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

// #3495 (Lemonawa): a restart by itself (Settings' AutoRestart) an older
// magpie makes from a main window minimised on the taskbar brings it back
// minimised there (this one restarts by itself to the tray alone): up
// (a later restart and lightweight mode count it so), never shown or made
// the foreground window on the way, and, restored from the taskbar, back
// at its size, maximised if it was. A window up and not minimised still
// comes back shown, as before.
//
// The windows are real, so this runs where Windows has a desktop the user
// sees: on the Windows box's signed-in session, not over ssh (session 0).
const testMinimisedEnv = "MAGPIE_TEST_MINIMISED"

func TestRestartMinimisedComesBackMinimised(t *testing.T) {
	var session uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session); err != nil || session == 0 {
		t.Skip("no interactive desktop (session 0): run it in the signed-in session")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"minimised", "minimised-maximised", "shown"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, self, "-test.run=^$")
			cmd.Env = append(os.Environ(), testMinimisedEnv+"="+mode, "XDG_CONFIG_HOME="+t.TempDir(), "LOCALAPPDATA="+t.TempDir())
			out, err := cmd.CombinedOutput()
			if err != nil || !strings.Contains(string(out), "minimised: ok") {
				t.Fatalf("%s: %v\n%s", mode, err, out)
			}
		})
	}
}

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	procIsIconic     = user32.NewProc("IsIconic")
	procPostMessageW = user32.NewProc("PostMessageW")
)

// mainUp says whether the window is up and whether it is minimised, read
// together on the main thread, as an older magpie's AutoRestart read them.
func (h *host) mainUp() (up, minimised bool) {
	application.InvokeSync(func() {
		up = h.mainShown()
		minimised = up && h.main.IsMinimised()
	})
	return up, minimised
}
