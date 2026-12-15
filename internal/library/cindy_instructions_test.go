package library

import (
	"os"
	"path/filepath"
	"testing"
)

// cindyHere installs Cindy in the sandbox: its app, which a Mac finds it
// by (macAppRemoved), and its data folder, as Cindy opened once leaves it,
// which it returns.
func cindyHere(t *testing.T, h string) string {
	t.Helper()
	holdApp(t, h, "Cindy.app", "com.xd.cindycn")
	t.Setenv("APPDATA", filepath.Join(h, "AppData", "Roaming"))
	cfg, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	d := filepath.Join(cfg, "Cindy")
	write(t, filepath.Join(d, "cindy-local-v1.db"), "")
	return d
}
