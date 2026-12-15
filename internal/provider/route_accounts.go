package provider

// Which of a provider's accounts or keys a model goes to. The gateway's
// routing (gateway/fallback.go, perKeyEvery) and magpie's own test of a
// model (test.go) both take them from here, so a test asks the account
// or key a real request would: a pool whose accounts list different
// models tested every one of them with its first account, and a model
// only another account serves failed a test the gateway answered (#4992,
// scutken).

// KeyOn is one of a provider's keys on, at its place among them (Rank),
// of how many it has on (Of).
type KeyOn struct {
	KeyAccount
	Rank, Of int
}

// KeysFor are p's keys on as routing takes them for model: out, those it
// goes over; unlisted, those the vendor lists the model to no key of
// (tried after out, or as out when no key lists it); barred, those the
// user set not to serve it (AccountModels, #474) and those held reports
// held back (the gateway's spend caps; nil holds none). A key on a plan
// of its own whose models leave this one out (KeyAccount.Plan) is never
// asked while another can be: only when no key's plan has it, a model
// the vendor added since, are they out. A key made for a protocol p has
// no endpoint for is in none of them; noURL is the first such key's.
func (p Provider) KeysFor(model string, held func(KeyOn) bool) (out, unlisted, barred []KeyOn, noURL Protocol) {
	keys := p.KeysOn()
	serves := p.Serving(model) // the lists read once, not once a key (@NetRozee on X)
	// the Agent Plan's key is never sent the pay as you go's
	// deepseek-v4-1-flash-261017, while a key whose plan has it can take
	// it (yckonnnn on X)
	planHas := p.PlanServing(model)
	var planless []KeyOn
	for i, k := range keys {
		q := p.WithKey(k)
		if len(q.Speaks()) == 0 && !q.DecidesModel(model) {
			if noURL == "" {
				noURL = k.Protocol
			}
			continue // made for a protocol this provider has no endpoint for
		}
		ko := KeyOn{KeyAccount: k, Rank: i, Of: len(keys)}
		switch {
		case !p.AccountServes(keyID(k.Key), model):
			barred = append(barred, ko)
		case held != nil && held(ko):
			barred = append(barred, ko)
		case !planHas(k):
			planless = append(planless, ko)
		case !serves(k):
			// the vendor lists the model to another key only
			unlisted = append(unlisted, ko)
		default:
			out = append(out, ko)
		}
	}
	if len(out) == 0 {
		out, unlisted = unlisted, nil // no key lists it: try them all the same
	}
	if len(out) == 0 {
		// no key's plan has it as magpie knows the plans: a model the
		// vendor added since, tried on them all the same. Else a key
		// whose plan lacks it is never asked, not even after the others
		// refused it: its endpoint has no such model either
		out = planless
	}
	return out, unlisted, barred, noURL
}
