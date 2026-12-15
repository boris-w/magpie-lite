package agent

import (
	"testing"

	"github.com/yetone/magpie/internal/usage"
)

// Orca's Codex sessions reach magpie with the clientInfo Orca hands
// Codex's app-server as their User-Agent's product (GeniusQA, #5474: the
// logs said agent=orca_desktop): they are Orca's, by its name and icon.
func TestOrcaNamesItsRequests(t *testing.T) {
	for ua, want := range map[string]string{
		"orca_desktop/0.130.0 (Mac OS 26.2.0; arm64) iTerm.app/3.6.6 (orca_desktop; 1.4.281)": "orca",
		"orca_desktop/0.130.0 (Windows 10.0.26100; x86_64) unknown (orca_desktop; 1.4.281)":   "orca",
		"codex_cli_rs/0.130.0 (Mac OS 26.2.0; arm64) iTerm.app/3.6.6":                         "codex",
	} {
		if got := usage.AgentOf(ua); got != want {
			t.Errorf("%q: %q, want %q", ua, got, want)
		}
	}
}
