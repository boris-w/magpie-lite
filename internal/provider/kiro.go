package provider

// PLUGIN-SERVED (see AGENTS.md): Kiro ("kiro") is a deprecated built-in
// subscription served by its plugin, @magpie-community/opencode-kiro-auth,
// once moved onto it (provider.Moved; the default for a new sign-in). A
// moved one's sign-ins, models, requests and usage are all the plugin's,
// never this code's (only the move, in migrate*.go, still reads its
// accounts). A fix here alone doesn't reach those users; fix the plugin
// (github.com/magpie-community/plugins, packages/kiro) and raise the mover's
// min in internal/provider/migrate_kiro.go.

// A Kiro subscription is used through Kiro's own API, the one kiro-cli
// talks to (gateway/kiro.go speaks it), with the sign-in kiro-cli or the
// Kiro IDE already has: kiro-cli keeps its tokens in its SQLite database,
// the IDE in ~/.aws/sso/cache. A Kiro API key (ksk_…), for those who have
// one instead of a sign-in, is kept as the provider's key. Here are the
// credentials, who the account is, its models and its credits.
//
// A token is refreshed the way its owner would: kiro-cli is asked to
// refresh its own first, and only when it can't is the token refreshed
// here and written back where it came from, so the CLI and the IDE go on
// with the one magpie now holds (a refresh may replace the refresh token).

import (
	"github.com/yetone/magpie/internal/edit"
)

func writeFileAtomic(path string, b []byte) error {
	path, err := edit.Target(path) // a symlink stays, its target written
	if err != nil {
		return err
	}
	return writeChanged(path, b, 0o600) // on the disk before it is renamed in (#1505)
}
