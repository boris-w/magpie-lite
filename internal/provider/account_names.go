package provider

// An account's name of the user's own (#1515, aindijrncom): a team's GLM
// seats are told apart by who holds each, while the vendor names a seat
// by a masked email (31****36@qq.com) or not at all. The name is kept in
// providers.json beside the account's other settings (AccountNames), by
// the account's name in lower case; the vendor's or plugin's sign-in is
// never written to. It is shown wherever the account is: the Usage page,
// the menu bar, magpie accounts, magpie quota and /v1/magpie/quotas
// (SubscriptionQuota.Alias, Quota.Alias), the Usage page's Accounts and
// the request log's Account filter, a gateway key's accounts, and the
// Routing page (which reads accountNames from /api/providers).

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxAccountName bounds an account's name, in characters.
const MaxAccountName = 64

// cleanAccountName is a name as it is kept: spaces trimmed and run
// together, no control characters; "" for none.
func cleanAccountName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// normalAccountNames is m as it is kept: keys in lower case, names
// cleaned, accounts with none left out; nil for none.
func normalAccountNames(m map[string]string) map[string]string {
	var out map[string]string
	for u, v := range m {
		u, v = accountKey(u), cleanAccountName(v)
		if u == "" || v == "" || utf8.RuneCountInString(v) > MaxAccountName {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[u] = v
	}
	return out
}

// AccountName is the name the user gave the account user of p, "" when
// none. As with AccountCap, an account made afresh beside the agent's own
// reads it from providers.json.
func (p Provider) AccountName(user string) string {
	names := p.AccountNames
	if names == nil {
		if s, ok := storedPicks(p.ID); ok {
			names = s.AccountNames
		}
	}
	return names[accountKey(user)]
}

// AccountNameOf is the name the user gave the account user of the
// subscription id, "" when none.
func AccountNameOf(id, user string) string {
	if user == "" {
		return ""
	}
	if s, ok := storedPicks(id); ok {
		return s.AccountNames[accountKey(user)]
	}
	return ""
}

// AccountShown is how the account user of p is shown: by the name the
// user gave it, else by the name its plugin's usage gives it (PluginUserOf),
// else as its vendor names it. Records and lists keep the vendor's name,
// the key the user's name is kept by, and look this up as they are shown,
// so a rename reaches what came before it too
// (magpie-community/plugins#310: a renamed Kiro account read by its old
// name on the requests after).
func (p Provider) AccountShown(user string) string {
	if n := p.AccountName(user); n != "" {
		return n
	}
	return user
}

// AccountShownOf is AccountShown for the account user of the provider id.
func AccountShownOf(id, user string) string { return cmp.Or(AccountLabelOf(id, user), user) }

// AccountLabelOf is the name the account user of id goes by besides
// user itself: the user's own (AccountNameOf), else its plugin's
// (PluginUserOf); "" for none. id is a provider's or "plugin:<id>", as
// logins name a plugin's accounts.
func AccountLabelOf(id, user string) string {
	return AccountNameOf(id, user)
}

// SetAccountName names the account ref of the subscription id; "" takes
// the name off.
func SetAccountName(id, ref, name string) error {
	name = cleanAccountName(name)
	if n := utf8.RuneCountInString(name); n > MaxAccountName {
		return fmt.Errorf("an account's name is at most %d characters, not %d", MaxAccountName, n)
	}
	p, err := Find(id)
	if err != nil {
		return err
	}

	return fmt.Errorf("%s has keys, not signed-in accounts; a key is named in its own row", p.Name)

}

// withKeyNames is a copy of qs with each key's card (Key) named as the
// key is now (KeyShownOf): a card keeps the name its key had when it was
// read, and a rename shows on the next card served, not the next read.
// The kept cards are left as they were read.
func withKeyNames(qs []SubscriptionQuota) []SubscriptionQuota {
	out := slices.Clone(qs)
	for i, q := range out {
		if q.Key != "" && q.From == "" {
			out[i].User = KeyShownOf(q.Provider, q.Key, q.User)
		}
	}
	return out
}

// Shown is how the card's account is shown: its name (Alias, set by
// withAccountNames), else as its vendor names it.
func (q SubscriptionQuota) Shown() string { return cmp.Or(q.Alias, q.User) }
