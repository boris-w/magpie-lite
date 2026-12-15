package provider

// PLUGIN-SERVED (see AGENTS.md): Devin ("devin") is a retired built-in
// subscription, served by its plugin alone,
// @magpie-community/opencode-devin-auth (provider.BuiltinRetired). Its
// sign-in, requests and usage are the plugin's; what is left here reads
// the accounts signed in to the built-in for the move onto the plugin
// (migrate_side.go), installs and runs the Devin CLI the plugin and the
// devin agent use, and shapes the models listed under "devin" (families,
// variants, contexts, images). A fix belongs in the plugin
// (github.com/magpie-community/plugins, packages/devin), with the mover's
// min raised in internal/provider/migrate_side.go.

// Which of Devin's models take images, as Devin tells its CLI: `devin models
// list` leaves it out, and models.dev doesn't know Devin's own ids (swe-2,
// gpt-6-1-sol), so agents were told a model that takes images doesn't and
// dropped them (#417). The CLI's picker reads GetCliModelConfigs, whose
// ClientModelConfig gives each model's supports_images.

// images is whether the family takes images, as its variants Devin named
// all say; nil when they say different things or none was named.
func (f DevinFamily) images() *bool {
	var said *bool
	for _, m := range f.Models {
		if m.ImageInput == nil {
			continue
		}
		if said != nil && *said != *m.ImageInput {
			return nil
		}
		v := *m.ImageInput
		said = &v
	}
	return said
}
