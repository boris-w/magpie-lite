//go:build !windows

package apprun

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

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
