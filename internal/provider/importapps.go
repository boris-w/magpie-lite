package provider

// Providers another app has already set up — CC Switch, Alma, Claude Code's
// own settings, OpenCode's sign-ins — offered for the user to bring over: each source is read
// (never written), every entry turned into the provider magpie would add,
// and matched against what is already here, so the picker can say which are
// new, which are already in, and which would take an id that is in use.
// Nothing is added until the user picks.

import (
	"encoding/json"
	"maps"
)

// freeID is id, or id-2, id-3… whichever no provider has.
func freeID(id string) string {
	taken := map[string]bool{"magpie": true}
	for _, p := range All() {
		taken[p.ID] = true
	}
	// an id a provider had is taken too: its calls are recorded under it
	// (Renames), and one added under it would be counted from then on
	// only, its own history read apart from the renamed one's
	for _, p := range load().Providers {
		taken[p.ID] = true
		for _, w := range p.Was {
			taken[w] = true
		}
	}
	for n, try := 2, id; ; n++ {
		if !taken[try] {
			return try
		}
		try = id + "-" + itoa(n)
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// sameProvider: the same key, host, and headers are the same account; a is
// the provider magpie has, which may hold the key among its others.
func sameProvider(a, b Provider) bool {
	if !maps.Equal(cleanHeaders(a.Headers), cleanHeaders(b.Headers)) {
		return false
	}
	has := a.Key == b.Key
	for _, k := range a.Keys {
		has = has || k.Key == b.Key
	}
	if !has {
		return false
	}
	hosts := map[string]bool{}
	for _, u := range []string{a.Chat, a.Responses, a.Anthropic, a.Gemini, a.Decide} {
		if h := hostOf(u); h != "" {
			hosts[h] = true
		}
	}
	for _, u := range []string{b.Chat, b.Responses, b.Anthropic, b.Gemini} {
		if hosts[hostOf(u)] {
			return true
		}
	}
	return false
}
