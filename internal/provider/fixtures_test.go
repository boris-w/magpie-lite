package provider

import (
	"fmt"
	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/settings"
	"strings"
	"time"
)

// Words are the resets counted: "2 resets", or by window, "2 five-hour
// resets · 1 weekly reset".
func (r ResetCredits) Words() string {
	n := func(c int, unit string) string {
		if c == 1 {
			return "1 " + unit
		}
		return fmt.Sprintf("%d %ss", c, unit)
	}
	if !r.ByWindow {
		return n(r.Count, "reset")
	}
	var out []string
	if r.FiveHour > 0 {
		out = append(out, n(r.FiveHour, "five-hour reset"))
	}
	if r.Weekly > 0 {
		out = append(out, n(r.Weekly, "weekly reset"))
	}
	return strings.Join(out, " · ")
}

// SetMemberFast sends the group's member id fast, or not, where it is in
// the group.
func (g *Group) SetMemberFast(id string, fast bool) {
	tier := ""
	if fast {
		tier = "priority"
	}
	g.SetMemberTier(id, tier)
}

// Picks are the models the user picked, with those the vendor has listed
// since beside them (withNewlyListed): what agents are served of the
// picks, and what an editor starts its picks from. None when nothing is
// picked.
func (p Provider) Picks() []string {
	if len(p.Models) == 0 {
		return p.Models
	}
	return p.withNewlyListed(p.Models, p.Available())
}

// WindowOf is the window one of the provider's models takes, as agents are
// told it and requests are routed on it: the one the user set for the
// model over ListedWindow. The one set for all of the provider's models
// ("*") is no larger than a model's own, where the provider says it (the
// window its list or its models.dev catalog gives, or the most it may be
// asked for, MaxContext): set to 512K to spend less, it told opencode-go's
// cat-jam-free, which takes 262K, 512K (#2112). The window models.dev
// gives the id under other vendors (catalog.ContextOf) is not the
// provider's word but magpie's guess, and never caps what the user set: a
// custom OpenAI-compatible relay set to 1M told its claude-sonnet-4-5
// 200K (MisakaNatsuxun on Discord, 10-23). One set for the model itself
// is the user's word on it, larger or not. The catalog's entries and the
// Providers page's model lists both read it, so the page shows the window
// agents are told.
func (p Provider) WindowOf(m catalog.Model) int { return p.windowIn(m, settings.Shared()) }

// RateAtModel is RateAt for the windows that apply to model.
func RateAtModel(ws []RateWindow, model string, t time.Time) float64 {
	return RateAt(RateWindowsForModel(ws, model), t)
}

// RateAtModel is the rate of p's windows that apply to model at t.
func (p Provider) RateAtModel(model string, t time.Time) float64 {
	return RateAt(p.RateWindowsForModel(model), t)
}
