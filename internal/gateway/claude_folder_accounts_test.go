package gateway

import (
	"net/http/httptest"
	"testing"

	"github.com/yetone/magpie/internal/usage"
)

// knowClaudeCode has Claude Code's User-Agent read as the claude agent's:
// package agent lists the agents (usage.Agents), and isn't linked here.
func knowClaudeCode(t *testing.T) {
	was := usage.Agents
	usage.Agents = func() []usage.Known {
		return []usage.Known{{ID: "claude", Names: []string{"claude"}, UA: []string{"claude-cli"}}}
	}
	t.Cleanup(func() { usage.Agents = was })
}

// The hold reads which folder a request is from by its key alone: the
// plain token and other agents' keys are held as before, and a request
// a folder's Claude Code didn't send itself (a hook's script) is read as
// with the plain token.
func TestClaudeFolderOfKey(t *testing.T) {
	knowClaudeCode(t)
	const cc = "claude-cli/2.1.336 (external, cli)"
	for _, c := range []struct {
		key, ua, folder, agent, held string
	}{
		{TokenFor("claude#work"), cc, "claude#work", "claude", "claude#work"},
		{Token, cc, "", "claude", "claude"},
		{TokenFor("claude"), cc, "", "claude", "claude"},
		{TokenFor("claude#"), cc, "", "claude#", "claude#"},
		{TokenFor("claude#launch"), cc, "", "claude#launch", "claude#launch"},
		{TokenFor("codex"), cc, "", "codex", "codex"},
		// a script a folder's Claude Code started, with its env
		{TokenFor("claude#work"), "curl/8.7.1", "claude#work", "curl", "curl"},
	} {
		r := httptest.NewRequest("POST", "/v1/messages", nil)
		r.Header.Set("Authorization", "Bearer "+c.key)
		r.Header.Set("User-Agent", c.ua)
		if got := claudeFolderOf(r); got != c.folder {
			t.Errorf("%s: folder %q, want %q", c.key, got, c.folder)
		}
		if got := agentOf(r); got != c.agent {
			t.Errorf("%s (%s): agent %q, want %q", c.key, c.ua, got, c.agent)
		}
		if got := heldAs(r); got != c.held {
			t.Errorf("%s (%s): held as %q, want %q", c.key, c.ua, got, c.held)
		}
		// no gateway key: it neither gains nor skips a key's limits, as
		// the plain token doesn't
		if managedKey(r) {
			t.Errorf("%s is read as a gateway key", c.key)
		}
	}
}
