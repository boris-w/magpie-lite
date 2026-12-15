package provider

import (
	"os"
	"testing"
	"time"
)

// TestCodexSwitchAppHelper is TestRestartSwitchedCodexAppReal's fake
// app-server: it waits to be ended.
func TestCodexSwitchAppHelper(t *testing.T) {
	if os.Getenv("MAGPIE_CODEX_SWITCH_HELPER") != "1" {
		return
	}
	os.Stdout.WriteString("running\n")
	time.Sleep(30 * time.Second)
}
