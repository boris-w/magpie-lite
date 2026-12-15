package provider

import (
	"testing"
)

// agy-cli's literal reasons for no reading this time (its usage.mjs:
// DUE_FOR_RENEWAL, STILL_READING and the two timeouts), at 0.1.147.
const (
	agyDueForRenewal = "agy's sign-in is due to be renewed, and agy renews it itself on this account's next chat; the quota is read after that. " +
		"magpie doesn't run agy just for usage meanwhile: a renewal that fails there can open a Google sign-in in the browser."
	// 0.1.202's, its version number aside: a refresh the user starts renews it (plugins#1923)
	agyDueForRenewalRefresh = "agy's sign-in is due to be renewed. Refresh this account's usage in magpie to have agy renew it and read the quota (`magpie quota refresh agy-cli` does too); a chat on this account renews it as well. " +
		"magpie doesn't renew it in a read it makes by itself: a renewal that fails can open a Google sign-in in the browser."
	agyStillReading = "agy is still reading this account's quota (its own read takes longer here: a slow network or proxy, or agy's first start). " +
		"It shows on the next refresh."
	agyReadTimeout    = "agy's own usage read didn't finish in 45s. agy asks Google about twelve times, one after another, before it has the quota, which takes longer behind a slow network or proxy. It's asked again in a minute; if this stays, check agy's network or proxy."
	agyVersionTimeout = "agy didn't say its version in 45s (its first start after an update can take that long), so the quota wasn't read. It's asked again in a minute."
)

// Each of agy-cli's reasons for no reading this time passes: the last
// reading is shown beside it. An account whose sign-in is gone doesn't.
func TestAgyReasonsPass(t *testing.T) {
	for _, s := range []string{agyDueForRenewal, agyDueForRenewalRefresh, agyStillReading, agyReadTimeout, agyVersionTimeout} {
		if !passing.MatchString(s) {
			t.Errorf("%q doesn't pass", s)
		}
	}
	for _, s := range []string{
		"agy's sign-in no longer works. Sign in again from this account's Sign in in magpie, or run `agy` in a terminal; magpie doesn't run agy for usage until then.",
		"agy CLI not found. Sign in to this account again in magpie to have it installed, or install Antigravity CLI yourself.",
	} {
		if passing.MatchString(s) {
			t.Errorf("%q passes", s)
		}
	}
}
