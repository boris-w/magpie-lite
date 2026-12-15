//go:build !windows

package update

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// helperEnv has this test binary, copied into an app, run as the magpie
// still running the old version (a `magpie web` beside the app).
const helperEnv = "MAGPIE_TEST_RETIRED_RUNNING"

func TestRetiredHelper(t *testing.T) {
	if os.Getenv(helperEnv) == "" {
		t.Skip("the process TestRetiredKeptWhileRunFrom runs from the old app")
	}
	time.Sleep(time.Minute)
}

// A shell that runs says so at once, and goes on with its script.
func TestStartShellRuns(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "ran")
	if err := startShell("echo ran > '" + marker + "'"); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if b, _ := os.ReadFile(marker); string(b) == "ran\n" {
			return
		}
	}
	t.Fatal("the script never ran")
}
