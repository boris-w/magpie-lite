package gateway

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// memFixture is a machine's /proc and /sys/fs/cgroup under a folder.
func memFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// The cgroup path walked is a "/" path whatever the host reads it on.
// filepath's root is "\" on Windows, so the walk there never reached "/"
// and read \memory.max forever, holding the whole suite (#4113).
func TestClaudeMemWalkEndsAtRoot(t *testing.T) {
	root := memFixture(t, map[string]string{
		"proc/self/cgroup": "0::/system.slice/magpie.service\n",
		"sys/fs/cgroup/system.slice/magpie.service/memory.max": "536870912\n",
	})
	done := make(chan struct{})
	var limit int64
	var why string
	go func() {
		limit, why = memLimit("linux", root)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Minute):
		t.Fatal("the cgroup walk never ended at \"/\"")
	}
	if limit != 536870912 || !strings.Contains(why, "system.slice/magpie.service") {
		t.Fatalf("limit %d (%s)", limit, why)
	}
}
