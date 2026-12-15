package provider

// The cards another magpie is told (CachedCards) as fresh as this magpie
// knows them, not only as the Usage page last read them (jorben, #1313).
// A magpie that serves only other magpies (`magpie serve` in a container)
// has nobody on its Usage page, so the page's cards were never read
// there, while the same accounts' allowances are read all the time
// behind the requests: the account switching and the Codex warm-up
// (LoginUsage), routing (Allowances, KeyAllowance). Those readings now
// stand on the cards in place of an older one, an account or key with no
// card yet gets one from them, and after a restart, before anything is
// read, the cards are the ones kept on disk (quotas.json, as of when they
// were read). Nothing here asks a vendor.

import (
	"slices"
	"strings"
	"time"
)

// KnownFace is the name and icon magpie knows the provider id by while it
// isn't set up: a built-in subscription signed out of, or with account
// discovery off ("claude" is Claude Code), or a preset's removed since.
// The usage log keeps the id of every provider a call went to, and the
// Usage page names those by this rather than by the bare id (@ByronVon1
// on X: "claude" in the Provider filter). "" for an id magpie doesn't
// know, such as a custom provider removed since.
func KnownFace(id string) (name, icon string) {
	if pr := Preset(id); pr != nil {
		return pr.Name, pr.Icon
	}
	return "", ""
}

// cardKeys are the keys p's plan and balance cards are read with, in the
// order requests try them: the key in use first, then each other one on.
// One entry per key, even two of one name: each card is read and kept by
// its key (keyTag), and a map by the name made the second of one name
// drop out — one card told another magpie where the Usage page has two.
func cardKeys(p Provider) []cardKey {
	others := 0
	for _, k := range p.Keys {
		if !k.Off && k.Key != "" && k.Key != p.Key {
			others++
		}
	}
	first := cardKey{key: p.Key}
	if others > 0 {
		first.user = KeyShown(p.KeyName, p.Key)
	}
	out := []cardKey{first}
	for _, k := range p.Keys {
		if !k.Off && k.Key != "" && k.Key != p.Key {
			out = append(out, cardKey{user: KeyShown(k.Name, k.Key), key: k.Key})
		}
	}
	return out
}

// keyCardProviders are the providers whose keys can have a plan or
// balance card.
func keyCardProviders() []Provider {
	var out []Provider
	for _, p := range All() {
		if !p.Hidden && !p.Off && p.Key != "" {
			out = append(out, p)
		}
	}
	return out
}

// keptKeyCards are the plan and balance cards of the keys magpie has, as
// they were last read and kept on disk (quotas.json): what another magpie
// is shown before this one reads them again after a restart.
func keptKeyCards(ps []Provider) (plans, balances []SubscriptionQuota) {
	plans, balances = []SubscriptionQuota{}, []SubscriptionQuota{}
	for _, p := range ps {
		for _, ck := range cardKeys(p) {
			for _, kind := range []string{"plan", "balance"} {
				q, ok := lastReading(p.ID + "/" + keyTag(kind, ck.key))
				// kept by the key (keyTag), so a key renamed since is
				// still its card, named as it is now; one kept as a
				// provider's one card is not a card of several, nor back
				if !ok || (q.User == "") != (ck.user == "") {
					continue
				}
				q.Provider, q.Name, q.Icon, q.Key, q.User = p.ID, p.Name, p.Icon, ck.id(), ck.user
				if kind == "plan" {
					plans = append(plans, q)
				} else {
					balances = append(balances, q)
				}
			}
		}
	}
	return plans, balances
}

// withKeyReadings is the plan or balance cards (kind) with the windows
// routing read of their keys since (KeyAllowance), and what was read with
// them, in place of the card's own, which only the Usage page reads. A key
// routing has read that has no card yet gets one.
func withKeyReadings(cards []SubscriptionQuota, ps []Provider, kind string) []SubscriptionQuota {
	out := slices.Clone(cards)
	for _, p := range ps {
		if !strings.HasPrefix(keyCardTag(p), kind+" ") {
			continue // the key's windows are its other card's
		}
		// each card goes to one key: two keys of one name have a card
		// each, in the order cardKeys gives them (PlanQuotas and
		// KeyBalances make them in that order)
		claimed := map[int]bool{}
		for _, ck := range cardKeys(p) {
			i := -1
			for j, q := range out {
				if !claimed[j] && q.From == "" && q.Provider == p.ID && strings.EqualFold(q.User, ck.user) {
					i = j
					break
				}
			}
			if i >= 0 {
				claimed[i] = true
			}
			r := keyRead(p.ID + "#" + keyID(ck.key))
			if r.seq == 0 {
				continue
			}
			var q SubscriptionQuota
			switch {
			case i >= 0 && r.seq <= out[i].readSeq:
				continue // the card was read since
			case i >= 0:
				q = out[i]
			case len(r.ws) == 0 && r.balance == "":
				continue // a key without a plan, nor a balance read
			default:
				q = SubscriptionQuota{Provider: p.ID, Name: p.Name, Icon: p.Icon, User: ck.user}
			}
			q.Key = ck.id()
			at := r.at
			q.Windows, q.ReadAt, q.AsOf, q.Error, q.readSeq = slices.Clone(r.ws), &at, nil, "", r.seq
			if q.Windows == nil {
				q.Windows = []QuotaWindow{}
			}
			if r.plan != "" {
				q.Plan = r.plan
			}
			if r.balance != "" {
				q.Balance, q.BalanceParts, q.BalanceSplit = r.balance, r.parts, r.split
			}
			if i >= 0 {
				out[i] = q
			} else {
				claimed[len(out)] = true
				out = append(out, q)
			}
		}
	}
	return out
}

// keyReading is a key's windows as routing read them, with the plan or
// balance read with them, for its card.
type keyReading struct {
	ws      []QuotaWindow
	plan    string
	balance string
	parts   []BalancePart
	split   []BalancePart
	at      time.Time
	seq     uint64 // quotaReading's, begun as it was asked
}

// cardKey is one of p's keys as its plan and balance cards are read with
// it: the key, and the account the cards name it by ("" for a provider's
// one card), as PlanQuotas and KeyBalances name them.
type cardKey struct {
	user string
	key  string
}

// keyCardsSaved is each card p's keys have (cardKeys): its key, whether it
// is the provider's one card, and the plan its key is on. A Save that
// changes them has the cards read again in full (save). A key's name is
// left out: a renamed key's card is named afresh where it is served
// (withKeyNames), and read again it takes its own card's place (sameCard).
func keyCardsSaved(p Provider) []string {
	plans := map[string]string{p.Key: p.KeyPlan}
	for _, k := range p.Keys {
		if _, ok := plans[k.Key]; !ok {
			plans[k.Key] = k.Plan
		}
	}
	var out []string
	for _, ck := range cardKeys(p) {
		one := ""
		if ck.user == "" {
			one = "one"
		}
		out = append(out, keyID(ck.key)+"\x00"+one+"\x00"+plans[ck.key])
	}
	return out
}

// lastReading is the reading kept on disk under key (keepLast), with its
// date (AsOf).
func lastReading(key string) (SubscriptionQuota, bool) {
	c := &lastQuotas
	c.Lock()
	defer c.Unlock()
	c.load()
	return c.reading(key)
}

// id is the fingerprint the key's card carries (SubscriptionQuota.Key):
// the key's, on a card that names it; "" for a provider's one card.
func (ck cardKey) id() string {
	if ck.user == "" {
		return ""
	}
	return keyID(ck.key)
}

// keyRead is what routing last read of the key id (provider id#key id).
func keyRead(id string) keyReading {
	c := &keyAllowances
	c.Lock()
	defer c.Unlock()
	if e := c.m[id]; e != nil {
		return e.read
	}
	return keyReading{}
}
