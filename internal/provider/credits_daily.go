package provider

// How many of its credits an account used each day (#568, #3321). A
// vendor's meter tells only what the cycle has used so far against what it
// grants ("500.52 / 5600"), so each reading of it is kept beside the one
// before, and what was used in between is counted on the day of the later
// one. That is the whole of it while magpie reads the meter (whenever the
// Usage page, the tray or routing asks, a minute apart at most); what is
// used while it doesn't is counted on the day it next does.
//
// Which windows are credits is told by their shape, not by the vendor: a
// count of used against granted (amount of limit, or a display "x / y")
// in credits (積分, credits) or money ($, usd, ¥), from its unit, the
// display's own word or symbol, or else its name. A share alone, tokens,
// requests or a balance with nothing granted count nothing. Each such
// window is counted on its own, by provider, account and window name, so
// a card's several pools (Qoder's Add-on credits, Kiro's Free trial) never
// mix. A pool's breakdown set aside (CodeArts' buckets under its total)
// is told by what the readings used: one set aside counts unless the
// card's counted windows in its unit used at least as much over the same
// span, which makes it their credits again; a pool set aside on its own
// (WorkBuddy's Extra credits, which it spends while the plan's stand
// still: jiabubu) counts as any other, and so do the pools set aside that
// together grant what a counted window does, its whole (poolsOfWhole). Of one allowance seen over several
// spans (Open Design's 5 hours and week) only the longest counts.
//
// A reading that has used less than the one before is a cycle started
// again or a credit pack gone: what was used between the two can't be
// told apart from what went, so nothing is counted for it and the new
// reading is where counting goes on from. A pack added (a check-in's
// credits, one bought) only grows what is granted, which counts nothing.
// A reading that failed, or one kept from before, is no reading.
//
// Kept in credits-daily.json, by provider, account and window name, the
// readings and the days' sums only — no token, nothing of the vendor's but
// the two figures. WorkBuddy's, kept by provider and account alone before
// #3321, are its Credits window's.

// DailyCredits is what one of an account's credits windows went to day
// by day.
type DailyCredits struct {
	// Since is the day magpie first read the account's credits: the days
	// before it aren't known, not unused.
	Since string `json:"since"`
	// Days are the days of the last creditsShown with credits used, oldest
	// first.
	Days []DayCredits `json:"days"`
	// Window is the card's window they are of ("Credits", "Add-on
	// credits"), and Unit a currency's code when it counts money ("usd"),
	// "" when credits.
	Window string `json:"window,omitempty"`
	Unit   string `json:"unit,omitempty"`
}

// DayCredits is one day's credits used ("2006-01-02", the local day).
type DayCredits struct {
	Day  string  `json:"day"`
	Used float64 `json:"used"`
}
