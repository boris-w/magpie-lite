package gateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"strings"

	"github.com/yetone/magpie/internal/provider"
)

// A model the user picks for one of Claude Desktop's tiers is, for the
// Code tab's Claude Code, a model it doesn't know: it runs it with its
// generic prompt, not the one it has for the Claude model of that tier
// (moer2831 on Discord: 通用提示词和对应模型提示词差距挺大的). Desktop
// 4.29 and later take behavesAs, the Claude model whose prompt profile,
// capability and effort defaults apply, only from the inferenceModels list
// of a profile (models.list in its app.asar, 4.4212: z3t hands Claude Code
// modelPicker.options with each entry's behavesAs; the gateway's
// behaves_as feeds Desktop's own effort profile only). A list there
// replaces the gateway's /v1/models in Desktop's menu, and while none of
// its names is a bare tier word Desktop doesn't read /v1/models at all
// (adminListObviatesDiscovery), so the list magpie writes is the whole of
// what /v1/models gives Desktop, in its order, by its ids, each with what
// Desktop would have read off the row: its display_name as labelOverride,
// supports1m for a window of 1M and up (and prefer1m for a model listed by
// its 1M id alone), the tier of a pick. Older builds take the entries' names and
// drop the rest (2.7032's entry is a zod object, which strips unknown
// keys).

// DesktopTierRows are the /v1/models rows, after rows (desktopModels of
// shown), that give Desktop's Code tab a model picked for two tiers for the
// later ones (desktopSharedTiers): the model's row under its tier's id
// (desktopTierAlias), tagged with that tier. Desktop keys its tiers by
// model id and reads one tier off a row, so the model's own row can't
// carry the second; the menu never shows these while inferenceModels is
// written (DesktopDiscovers).
func DesktopTierRows(shown []provider.Entry, rows []map[string]any) []map[string]any {
	picked, ok := desktopTiersKnown()
	if !ok {
		return nil
	}
	more := desktopSharedTiers(picked)
	var out []map[string]any
	for i, e := range shown {
		if i >= len(rows) {
			break
		}
		for _, t := range more[e.ID] {
			r := maps.Clone(rows[i])
			r["id"] = desktopTierAlias(e, t)
			r["display_name"] = fmt.Sprint(rows[i]["display_name"]) + " · " + t
			r["anthropic_family_tier"], r["is_family_default"] = t, true
			if strings.HasSuffix(fmt.Sprint(rows[i]["id"]), "[1m]") {
				r["supports_1m"] = true
			}
			out = append(out, r)
		}
	}
	return out
}

// desktopTierOf is the tier each picked model is tagged with: a model
// picked for two, the first (desktopModels); desktopSharedTiers has the
// rest.
func desktopTierOf(picked map[string]string) map[string]string {
	tierOf := map[string]string{}
	for _, t := range DesktopTierNames {
		if id := picked[t]; id != "" && tierOf[id] == "" {
			tierOf[id] = t
		}
	}
	return tierOf
}

// desktopSharedTiers are, by a picked model's catalog id, the tiers it is
// picked for after the first (desktopTierOf). Desktop keys inferenceModels
// by name and reads one tier off an entry (FPn in its app.asar, 4.23118:
// the entry of a tier's anthropicFamilyTier names its
// ANTHROPIC_DEFAULT_<TIER>_MODEL), so a model picked for sonnet and haiku
// left haiku with no model at all: Claude Code in the Code tab got an
// empty ANTHROPIC_DEFAULT_HAIKU_MODEL and ran its small tasks, WebFetch's
// page summaries among them, on the session's model (copilot's
// claude-opus-5.5, 94–244 s each, where the haiku pick answers in seconds).
// Each such tier gets an entry of its own (desktopTierAlias).
func desktopSharedTiers(picked map[string]string) map[string][]string {
	tierOf := desktopTierOf(picked)
	more := map[string][]string{}
	for _, t := range DesktopTierNames {
		if id := picked[t]; id != "" && tierOf[id] != t {
			more[id] = append(more[id], t)
		}
	}
	return more
}

// desktopTierKey is what the number of e's id for tier t is made of
// (desktopTierAlias), which aliased reads back.
func desktopTierKey(id, t string) string { return id + "\x00" + t }

// desktopTierAlias is the id Claude Desktop is shown e by for a tier it is
// picked for after the first (desktopSharedTiers): its own id's form
// (claudeLooking) under a number of its own, so Desktop keeps the two
// entries apart and Claude Code knows a Claude model by either, which
// aliased reads back to e and the gateway serves as the pick. A model
// listed by its own id has no number to change, and is listed for the
// tier as anthropic/magpie-<number>, which runs as e (desktopRunsAs).
func desktopTierAlias(e provider.Entry, t string) string {
	n := aliasNumber(desktopTierKey(e.ID, t))
	id := claudeLooking(e)
	if rest, ok := strings.CutPrefix(id, "magpie-"); ok {
		if i := strings.Index(rest, desktopClaudeInfix); i > 0 {
			return "magpie-" + n + rest[i:]
		}
	}
	if strings.HasPrefix(id, desktopEffortAlias) {
		return desktopEffortAlias + n
	}
	return desktopAlias + n
}

// desktopTiersKnown is DesktopTiers, ok false when the file is there and
// can't be read or parsed: no picks is something else than unknown picks.
func desktopTiersKnown() (map[string]string, bool) {
	out := map[string]string{}
	b, err := os.ReadFile(desktopTiersPath())
	switch {
	case errors.Is(err, os.ErrNotExist):
		return out, true
	case err != nil:
		return nil, false
	}
	if json.Unmarshal(b, &out) != nil {
		return nil, false
	}
	return out, true
}
