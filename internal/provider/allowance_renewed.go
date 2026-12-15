package provider

// An account resting out of its allowance is back as soon as a reading of
// its windows finds the one it was out of started again, rather than when
// its rest runs out: a Claude account's rest is as long as Claude Code's
// refusal said, and a new /usage, what Claude Code says as it answers, or
// the reset passing (elapsed) can show the window renewed before then.
// Allowances, which routing reads each account's windows by, tells
// OnRenewed's hooks so, for every subscription: the built-ins' and a
// plugin's (as "plugin:<id>") alike.

import (
	"strings"
	"time"
)

// startedAgain says whether a window that was had full at wasAt stands
// started again in fact, as a, read at now, has it: its reset, standing
// at wasAt, has gone by since, or the same window's reset stands a new,
// later cycle now — a pool of some models as much as the whole account's
// (Factory's Standard renewed leaves its Opus back, #1979). A reset later
// by resetDrift or less is the same cycle read a little off: ChatGPT says
// a Codex window's reset in seconds from now too, and a spent account
// told started again by that alone was asked back hours before its reset
// (UHk175F94117434 on X). A window
// merely read less than full, its reset unchanged, is not one: a
// vendor's usage can say so while its own refusal stands, and what rests
// by the vendor's word waits for this rather than that (#2718). A window
// not read this time tells nothing here.
func (a Allowance) startedAgain(was Allowance, wasAt time.Time, share float64, now time.Time) bool {
	type key struct{ name, model string }
	keyOf := func(l Limit) key { return key{l.Name, l.Model} }
	read := map[key]time.Time{}
	for _, l := range a {
		read[keyOf(l)] = l.Resets
	}
	for _, l := range was {
		if l.Used < share || l.Resets.IsZero() || !l.Resets.After(wasAt) {
			continue // not full at wasAt, its reset not said, or gone by already
		}
		resets, ok := read[keyOf(l)]
		if !ok {
			continue
		}
		if !l.Resets.After(now) || resets.Sub(l.Resets) > resetDrift {
			return true
		}
	}
	return false
}

// eased says whether a, read at now, finds a window was, read before it,
// also had clearly roomier: used at least easedBy points less, or its
// reset at least easedSooner sooner than it stood. A plan raised, a reset bought
// or the vendor easing its limit shows so, while the window need not have
// been read full before: mayne_wong on X (agy-cli), an account refused
// till a reset 115h on, its plan upgraded, was answered that refusal till
// magpie restarted, as no reading had found its window full (renewedFrom)
// and the reset was not a later cycle (startedAgain). Only windows both
// readings have are weighed: one not read this time, or a reading that
// failed, tells nothing.
func (a Allowance) eased(was Allowance, now time.Time) bool {
	type key struct{ name, model string }
	before := map[key]Limit{}
	for _, l := range was {
		before[key{l.Name, l.Model}] = l
	}
	for _, l := range a {
		w, ok := before[key{l.Name, l.Model}]
		if !ok {
			continue
		}
		if w.Used-l.Used >= easedBy {
			return true
		}
		if !w.Resets.IsZero() && !l.Resets.IsZero() && w.Resets.After(now) && w.Resets.Sub(l.Resets) >= easedSooner {
			return true
		}
	}
	return false
}

// resetDrift is how far one reset reads off between two readings: one
// said in seconds from now (ChatGPT's reset_after_seconds, the
// x-codex-*-reset-after-seconds headers) moves with the time it took to
// come. A reset moved by no more than this is the same reset.
const resetDrift = 10 * time.Minute

// roomFor is whether a, read at now, leaves model room: none of the
// windows that count it used to share with its reset still ahead, or not
// known. For "" it is the whole account: no window full at all.
func (a Allowance) roomFor(share float64, now time.Time) func(model string) bool {
	return func(model string) bool {
		model = strings.ToLower(model)
		for _, l := range a {
			if (model == "" || l.applies(model)) && l.Used >= share && (l.Resets.IsZero() || l.Resets.After(now)) {
				return false
			}
		}
		return true
	}
}

// easedBy and easedSooner are how much roomier a window reads for eased:
// past what a window counting down by itself shows between two readings
// a minute apart, and past a reset said in seconds from now.
const (
	easedBy     = 10.0
	easedSooner = resetDrift
)
