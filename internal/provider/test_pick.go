package provider

import (
	"context"
	"slices"
	"strings"
)

// A test can be pinned to one of a provider's accounts or keys (tmr11235
// on X): a provider of several is tested with the one routing would send
// the model to, so a model that failed said nothing of the other accounts.
// TestOn asks the one named: a pool account by its user, a key by its id
// (KeyInfo.ID). The result names the account or key that was asked.

type testOnKey struct{}

// TestOn is ctx with Test and TestModels asking ref's account or key
// ("" as routing picks one).
func TestOn(ctx context.Context, ref string) context.Context {
	return context.WithValue(ctx, testOnKey{}, strings.TrimSpace(ref))
}

func testOnRef(ctx context.Context) string {
	r, _ := ctx.Value(testOnKey{}).(string)
	return r
}

// TestPick is one account or key a test can be pinned to; Off, one the
// user turned off, which only such a test is sent to. Note is what the
// window's menu says beside it, "Off" for such a one (a word the window
// translates), so the menu takes a pick as it comes.
type TestPick struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Off  bool   `json:"-"`
	Note string `json:"note,omitempty"`
}

// TestPicks are every account or key of p, on or off, to pick one from
// for a test: those on in routing's order, then those off. An account
// is turned on to take requests at once, so it is tested off first
// (tmr11235 on X: "我想先测试能不能用再开"). None when p has only one,
// and it on.
func (p Provider) TestPicks() []TestPick {
	var out []TestPick

	for _, k := range p.KeyList() {
		name := k.Name
		if name == "" {
			name = k.Masked
		}
		out = append(out, TestPick{ID: k.ID, Name: name, Off: !k.On})
	}
	// those on first, as routing asks them
	slices.SortStableFunc(out, func(a, b TestPick) int { return cmpBool(a.Off, b.Off) })

	if len(out) < 2 && !slices.ContainsFunc(out, func(k TestPick) bool { return k.Off }) {
		return nil
	}
	for i := range out {
		if out[i].Off {
			out[i].Note = "Off"
		}
	}
	return out
}

func cmpBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	}
	return -1
}

// keyNamed is p using its key with id ref, on or off, alone and
// whichever models the user let it serve: the user asked for this one,
// and the test is never moved to another key.
func (p Provider) keyNamed(ref string) (Provider, bool) {
	if p.Key == "" {
		return p, false
	}
	for _, k := range append([]KeyAccount{p.first()}, p.Keys...) {
		if k.Key != "" && keyID(k.Key) == ref {
			k.Off = false
			q := p.WithKey(k)
			// the one key, still named as one of several (testedAccount)
			q.Keys = []KeyAccount{k}
			q.AccountModels = nil
			return q, true
		}
	}
	return p, false
}

// OffPick is an account or key of a provider that the user turned off,
// as OffNamed finds it for one request sent to it.
type OffPick struct {
	// Provider is the provider as that account, or on that key alone
	Provider
	// KeyID is the key's fingerprint (KeyInfo.ID); "" for an account
	KeyID string
}

// OffNamed returns the disabled provider key pinned to one request.
func (p Provider) OffNamed(ref string) (OffPick, bool) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return OffPick{}, false
	}

	for _, k := range p.Keys {
		if !k.Off || k.Key == "" || k.Key == p.Key {
			continue
		}
		if id := keyID(k.Key); id == ref || k.Name != "" && strings.EqualFold(k.Name, ref) {
			if q, ok := p.keyNamed(id); ok {
				return OffPick{Provider: q, KeyID: id}, true
			}
		}
	}
	return OffPick{}, false
}

// testedAccount is who a request sent with p goes as, for a result to
// name: a pool's account, or the key of a provider that has several.
func (p Provider) testedAccount() string {

	if len(p.Keys) == 0 || p.Key == "" {
		return ""
	}
	return KeyShown(p.KeyName, p.Key)
}
