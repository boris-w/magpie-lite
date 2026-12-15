package provider

import (
	"slices"
	"strings"
)

// windowMatches is how a quota window that lists models (or the
// models it doesn't count) matches a model, with the list it went by:
// nil and none when it lists neither.
func windowMatches(models, notModels []string) (func(string) bool, []string, []string) {
	if set := idSetOf(models); set != nil {
		return set.has, slices.Clone(models), nil
	}
	if set := idSetOf(notModels); set != nil {
		return func(model string) bool { return !set.has(model) }, nil, slices.Clone(notModels)
	}
	return nil, nil, nil
}

func idSetOf(list []string) *idSet {
	if len(list) == 0 {
		return nil
	}
	s := &idSet{ids: map[string]bool{}, bare: map[string]bool{}}
	for _, id := range list {
		id = strings.ToLower(id)
		s.ids[id] = true
		if b, ok := bareID(id); ok {
			s.bare[b] = true
		}
	}
	return s
}

// idSet is the models a quota window lists (models or notModels), in
// lower case. A provider that offers a model at its context sizes lists it by
// those (Cursor's grok-4.7@256k, grok-4.7@500k), while the model is still
// asked for by its bare id (grok-4.7, picked before the list had sizes,
// which the provider runs at its default size): that is the same model, on
// the same allowance. So a bare id is in the set when one of its @sizes
// is, and an @size when its bare id is (Will on Discord). Any other suffix
// (ZCode's -Trial) names a model of its own, and one @size doesn't stand
// for another.
type idSet struct {
	ids  map[string]bool
	bare map[string]bool // the bare id of each listed id@size
}

// bareID is id without the @size a provider names a context size with
// (grok-4.7@256k → grok-4.7), and whether it had one.
func bareID(id string) (string, bool) {
	i := strings.LastIndexByte(id, '@')
	if i <= 0 {
		return id, false
	}
	return id[:i], true
}

func (s *idSet) has(model string) bool {
	model = strings.ToLower(model)
	if s.ids[model] {
		return true
	}
	if b, ok := bareID(model); ok {
		return s.ids[b]
	}
	return s.bare[model]
}
