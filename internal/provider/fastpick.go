package provider

import (
	"slices"
)

// An agent's pick of a model may be sent in its vendor's fast mode (#954),
// as a routing group's member may (Group.Fast): switched by the model in
// the agent's picker, kept by agent (settings' FastPicks), and asked for by
// the gateway on every request the agent sends that model. A group takes
// none: its members are sent as it says.
//
// A fast pick of a ChatGPT model may be sent as Ultrafast instead (#1954,
// settings' UltraPicks): the gateway asks it of each account that offers it
// on the model, and priority of one that doesn't.

// CanUltra reports whether a fast pick of model on p can be sent as
// Ultrafast: a ChatGPT model that one of Codex's accounts lists the tier
// on (Account.Tiers), or a plugin's model, with fast mode, that the plugin
// says its vendor serves at ultrafast (serviceTiers, #2514), or another
// magpie's model its list offers ultrafast on (#1234), or a model OpenAI's
// API serves at ultrafast on that API (OpenAIUltra), or a GPT model on a
// provider the user added by its address (OwnFast) that OpenAI offers
// Ultrafast on: its API serves it so (OpenAIUltra), one of Codex's accounts
// lists the tier on the model, or Codex's own entry for it does, which
// Codex is offered on that provider as well (codexcat.OwnOffers; KoiLx0 on
// X, a relay that serves it). Like
// its Fast, that is asked for, and a provider that turns the field away is
// asked again without it. A list that doesn't say tiers offers none.
//
// model is the id p lists it by, which may be one the user gave it
// (SetModelID); the vendor's lists and rules are read by its own id
// (OwnModelID), as CanFast's are.
func CanUltra(p Provider, model string) bool {
	return UltraOn(p, model, nil)
}

// UltraOn is CanUltra with UltraModels read once, for a list of them all.
func UltraOn(p Provider, model string, ultra map[string]bool) bool {
	// the vendor's id, which UltraModels and the rules below name the model
	// by (pluginModel and RemoteTiers read either)
	own := p.OwnModelID(model)

	if p.IsRemoteMagpie() {
		// another magpie's model it offers Ultrafast on, beside Fast
		return CanFast(p, model) && slices.Contains(RemoteTiers(p, model), "ultrafast")
	}
	if OwnFast(p, model) {
		slug := modelSlug(own)
		return ultra[slug] || OpenAIUltra(slug)
	}

	// OpenAI's own API, on its Responses, for the models its Ultrafast
	// mode names (OpenAIUltra); a magpie in Docker has no Codex CLI
	// whose list could say so (OoopsHh on X)
	return HostOf(p.Responses) == "api.openai.com" && CanFast(p, model) && OpenAIUltra(own)

}
