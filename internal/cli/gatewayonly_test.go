//go:build gatewayonly

package cli

import (
	"strings"
	"testing"
)

// Disabled commands must stop before the shared startup path looks for
// clients or performs a migration. Their help must not advertise them.
func TestGatewayOnlyCommands(t *testing.T) {
	before := startUp
	startUp = func() { t.Fatal("an unavailable command started Magpie") }
	t.Cleanup(func() { startUp = before })
	help := mainUsage()
	for _, cmd := range []string{"agents", "accounts", "sessions", "library", "mcp", "plugins", "update", "gateway-key mcp", "gateway-key library", "gateway-key memory"} {
		if err := run(strings.Fields(cmd)); err == nil || !strings.Contains(err.Error(), "not available") {
			t.Errorf("%s returned %v", cmd, err)
		}
		if strings.Contains(help, "  magpie "+cmd+" ") {
			t.Errorf("help advertises %s", cmd)
		}
	}
	for _, cmd := range []string{"web", "serve", "provider", "model", "group", "gateway-key", "usage"} {
		if !strings.Contains(help, "  magpie "+cmd+" ") {
			t.Errorf("help leaves out %s", cmd)
		}
	}
}
