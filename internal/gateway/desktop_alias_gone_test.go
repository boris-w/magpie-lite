package gateway

import (
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// mdwsk88: Claude Desktop lists Copilot's Claude Opus 5.5 as
// magpie-5238445297.anthropic.claude-opus-5-5 (claudeLooking), and a
// session picked on it names that id on every turn. Copilot's /models once
// answered without its Claude models, the list was saved so, and the
// catalog had no entry under that number for the next hour: aliased kept
// the id, unserved took it for a model magpie doesn't serve, and every
// turn of the session went to the model another Desktop session had run
// last (desktopPicked, movedGone) — another provider's model for 25
// minutes, Desktop still saying Opus. The id is magpie's for the user's
// opus pick, whose provider still serves it: the turn goes there, as
// asked.

// aliasFor's form for a Claude model with reasoning levels (claudeLooking)
func desktopClaudeAlias(id, model string) string {
	return "magpie-" + aliasNumber(id) + desktopClaudeInfix + model
}

// outOfCatalog saves a provider whose list leaves its opus out for now,
// and another Desktop session's provider, and says the catalog has no
// entry for the opus.
func outOfCatalog(t *testing.T, anthropic string) {
	t.Helper()
	for _, p := range []provider.Provider{
		{ID: "relay", Name: "Relay", Key: "k", Anthropic: anthropic, Models: []string{"claude-sonnet-5-5"}},
		{ID: "other", Name: "Other", Key: "k", Anthropic: anthropic, Models: []string{"some-model"}},
	} {
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	for _, e := range provider.CatalogOf("claude-desktop") {
		if e.ID == "relay/claude-opus-5-5" {
			t.Fatal("the catalog lists relay/claude-opus-5-5: nothing is left out")
		}
	}
}
