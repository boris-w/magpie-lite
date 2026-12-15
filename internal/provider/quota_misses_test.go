package provider

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/testenv"
)

// TestQuotaMissesFileUnreadable: a misses file that doesn't parse is
// kept aside, not written over as if there were nothing in it.
func TestQuotaMissesFileUnreadable(t *testing.T) {
	testenv.SetHome(t, t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	os.MkdirAll(filepath.Dir(quotaMissesPath()), 0o700)
	if err := os.WriteFile(quotaMissesPath(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)
	bad := SubscriptionQuota{Provider: "codex", User: "a@x.com", Error: "401"}
	noteQuotaHistory([]SubscriptionQuota{bad}, t0)
	entries, _ := os.ReadDir(filepath.Dir(quotaMissesPath()))
	kept := false
	for _, e := range entries {
		if e.Name() != "quota-misses.json" && len(e.Name()) > len("quota-misses.json") && e.Name()[:len("quota-misses.json")] == "quota-misses.json" {
			kept = true
		}
	}
	if !kept {
		names := []string{}
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("the unreadable file should be kept aside: %v", names)
	}
}
