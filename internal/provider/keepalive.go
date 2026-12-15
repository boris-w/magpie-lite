package provider

// Keeping saved accounts signed in. A ChatGPT account saved in magpie but
// not the one Codex is signed in to is refreshed only when it is used or
// its allowance looked at — and one waiting its turn (smart
// routing leaves the accounts whose week resets later for days) could sit
// unused past its refresh token's life, and be found signed out just when
// it's needed. So whichever magpie runs the gateway renews each such
// sign-in about as often as Codex renews its own: every eight days, one
// account an hour, never all of them at once. The account the agent is signed in to is the
// agent's own to refresh, and is left to it.
//
// A saved Claude account goes the same way, on or off, but is never
// refreshed by magpie, nor is Anthropic asked anything with its sign-in
// (9bf6d4352): Claude Code refreshes it whenever it runs on it
// (claude_dirs.go), so the keep-alive runs Claude Code's /usage once in the
// account's own config directory, as its card's refresh does, and keeps
// what Claude Code made of the sign-in (syncSavedClaude) and the reading
// (its card's, as a refresh keeps it). One switched on
// to stand behind Claude Code's own but not needed for weeks
// (switch-only) otherwise had nothing run on it, and was found signed out
// only when the switch reached it (#4532). How long Anthropic keeps an idle
// Claude refresh token isn't known, so it is run as often as a ChatGPT
// one is renewed, every eight days. One switched off is kept too, as a
// ChatGPT one is: it is a sign-in the user kept for later, and found
// signed out when turned on again it was no reserve (#4532).

// Renewal is what came of renewing one saved account.
type Renewal struct {
	Agent string `json:"agent"`
	User  string `json:"user"`
	// Renewed is false when it wasn't due; Err is why it failed, and Lapsed
	// whether the sign-in is gone (the vendor refused it) or may yet renew.
	Renewed bool   `json:"renewed"`
	Err     string `json:"error,omitempty"`
	Lapsed  bool   `json:"lapsed,omitempty"`
}
