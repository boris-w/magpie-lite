package provider

// Routing: how the gateway spreads requests over the keys or accounts a
// provider has on (see Provider.Routing). Choosing by use needs to know the
// use without waiting for it, so a subscription's allowance is read from
// what was fetched last, and fetched again behind the request when it has
// gone stale — or when an account says it has run out.

import (
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yetone/magpie/internal/catalog"
)

// The routings besides the default, smart, in order.
const (
	Ordered   = "order"
	Rotate    = "rotate"
	LeastUsed = "usage"
	Pace      = "pace"
	// Weighted spreads a provider's requests over its keys by each key's
	// weight (KeyAccount.Weight, #841), or a subscription's over its
	// accounts by each account's (AccountWeights), smoothly: 3 and 1 go
	// a, a, b, a…
	Weighted = "weight"
	// FreeFirst spends what costs nothing first: the models its vendor
	// serves at no cost to the subscription's allowance or credits, before
	// the ones that spend it (routes.FreeFirst).
	FreeFirst = "free"
	// Fastest goes by speed: the one that has answered the model fastest
	// lately — first token, then how fast it wrote — first; one not
	// measured lately gets a turn now and then to be (routes.Fastest).
	Fastest = "fast"
	// Cheapest goes by price: the member whose model costs least at the
	// request's time first — its vendor's peak hours and the provider's
	// rate windows read then — those alike in their listed order
	// (routes.Cheapest). A group's only: a provider's keys and accounts
	// all bill its one price.
	Cheapest = "cheap"
	// Drain stays on one key or account until it is used up, then goes
	// on to the next in the listed order, and stays on that one: one
	// before it that renews meanwhile doesn't take its requests back
	// (dzxx0496 on Discord; routes.Drain).
	Drain = "drain"
	// PaceDrain picks the key or account as Pace does, the one with the
	// most left per hour until it renews, and then stays on it as Drain
	// does until it is used up or refused, when it picks again
	// (guhailin3 on X; routes.PaceDrain).
	PaceDrain = "pace-drain"
	// FreeExpiring spends free quota before paid, the free quota that is
	// lost soonest first: a free account (FreePlan, or a model that costs
	// nothing there, FreeModel) at its next reset or its credits' expiry,
	// then the paid ones as Smart orders them, and the used up last
	// (routes.FreeExpiring; wowbbs on Discord: five check-in accounts of
	// WorkBuddy, MiniMax, Trae and Qoder in one group). A group's only.
	FreeExpiring = "expiring"
	// FreeCheapest spends free quota first as FreeExpiring does, the
	// soonest lost first, then the paid by price as Cheapest prices them,
	// the cheapest first and, of those that cost the same, the one whose
	// quota is lost soonest (routes.FreeCheapest; aaron0x10 on X). A
	// group's only.
	FreeCheapest = "free-cheap"
	// SmallFirst sends a request to the member with the smallest context
	// window that holds it, so the big ones are kept for long requests
	// (routes.SmallFirst; yg6888 on X: Composer's 200K and Grok 4.7's
	// 256K never answered in a group of 1M models under Smart). Members
	// too small are left out as under every routing (roomy). A group's
	// only: a provider's keys and accounts serve one window.
	SmallFirst = "fit"
)

// FreePlan says whether an account's plan, as its vendor or plugin names
// it, is a free one: "Free", "Free plan", a trial. FreeExpiring spends
// such an account's quota before a paid one's.
func FreePlan(plan string) bool {
	p := strings.ToLower(plan)
	for _, w := range []string{"free", "trial", "免费", "试用", "體驗", "体验"} {
		if strings.Contains(p, w) {
			return true
		}
	}
	return false
}

// GroupRouting says whether routing is one a routing group can be routed
// by besides Smart (""): a built-in one, Manual, or a plugin's.
func GroupRouting(routing string) bool {
	switch routing {
	case Ordered, Rotate, LeastUsed, Pace, Weighted, FreeFirst, Fastest, Cheapest, Drain, PaceDrain, FreeExpiring, FreeCheapest, SmallFirst, Manual:
		return true
	}
	return false
}

// SetRouting changes how a provider's requests spread over its keys or
// accounts.
func SetRouting(id, routing string) error {
	p, err := Find(id)
	if err != nil {
		return err
	}
	p.Routing = routing
	return Save(*p)
}

// SetSink sends a provider's keys or accounts rate limited with quota
// left to the back of its order, or lets them keep their place
// (Provider.Sink).
func SetSink(id string, sink bool) error {
	p, err := Find(id)
	if err != nil {
		return err
	}
	p.Sink = sink
	return Save(*p)
}

// SetUseFirst puts a provider's keys or accounts ahead of the other
// providers' where Smart weighs them together, or back in Smart's own
// order (Provider.UseFirst).
func SetUseFirst(id string, on bool) error {
	p, err := Find(id)
	if err != nil {
		return err
	}
	p.UseFirst = on
	return Save(*p)
}

// SetNoStandIn keeps another model's request off a provider, or lets it
// stand in for any again (Provider.NoStandIn).
func SetNoStandIn(id string, on bool) error {
	p, err := Find(id)
	if err != nil {
		return err
	}
	p.NoStandIn = on
	return Save(*p)
}

// SetCapStop has a subscription answer 429 while every account is held at
// its usage cap, rather than go on to its fallbacks (Provider.CapStop), or
// go on to them again.
func SetCapStop(id string, on bool) error {
	p, err := Find(id)
	if err != nil {
		return err
	}
	p.CapStop = on
	return Save(*p)
}

// SetCapCareful has a subscription's capped accounts read again near
// their cap and held while their usage can't be told
// (Provider.CapCareful), or go by the last reading again.
func SetCapCareful(id string, on bool) error {
	p, err := Find(id)
	if err != nil {
		return err
	}
	p.CapCareful = on
	return Save(*p)
}

// SetAffinity changes how long a provider's conversations stay with the key
// or account that answered them.
func SetAffinity(id, affinity string) error {
	p, err := Find(id)
	if err != nil {
		return err
	}
	p.Affinity = affinity
	return Save(*p)
}

// readsOut counts the allowance and usage reads a caller left running
// in the background (Allowances past firstWait, SubscriptionUsage with a
// stale copy to serve, a key's allowance), for a test to wait for at its
// end: what such a read finds — Claude Code's sign-in in whatever home is
// set by then — lands in the next test's caches otherwise (#3174).
var readsOut struct {
	sync.Mutex
	n    int
	idle chan struct{} // closed when n drops to 0
}

// goRead runs f as a read left out (readsOut).
func goRead(f func()) {
	readsOut.Lock()
	if readsOut.n == 0 {
		readsOut.idle = make(chan struct{})
	}
	readsOut.n++
	readsOut.Unlock()
	go func() {
		defer func() {
			readsOut.Lock()
			if readsOut.n--; readsOut.n == 0 {
				close(readsOut.idle)
			}
			readsOut.Unlock()
		}()
		f()
	}()
}

// Allowance is an account's allowance windows as last known.
type Allowance []Limit

// Limit is one window of an allowance.
type Limit struct {
	Used   float64       // share used, 0–100
	Resets time.Time     // zero when not known
	Span   time.Duration // how long the window runs; zero when not known
	Model  string        // the only models it counts, by a word in their ids
	// Amount of Of in Unit: the window's own count, used, when the vendor
	// counts it so (QuotaWindow.Amount)
	Amount, Of float64
	Unit       string
	matches    func(string) bool
	partial    bool   // of a reading that may leave windows out (QuotaWindow.partial)
	Name       string // QuotaWindow.Name: which window it is, one reading to the next (WindowCapID)
	// pool is the windows of the pool a model's own window draws on
	// (Antigravity's "Gemini · 7 days"), which hold the account at its
	// caps only (capLimits): routing goes on by the model's own window
	pool []Limit
	// aside is set on a window set aside for routing (QuotaWindow.Aside)
	// that a cap the user set on it while it counted still holds the
	// account at (WindowCaps.own); it rides in pool, never in the
	// allowance itself
	aside bool
	// extra is set beside aside on a Claude account's extra usage
	// (QuotaWindow.Extra): its cap holds the account as
	// ClaudeNoExtraUsage would (Allowance.extraCapped), not outright
	extra bool
	// ResetRunsOut is when the reset the account spends by itself before
	// it runs out does (resetRunsOut): spent then, it starts this window
	// again — at Restarts, which routing takes for the window's renewal
	// when it is the sooner. Zero when none will be spent so.
	ResetRunsOut time.Time
	// RunsOut is when the soonest of what the window has left is lost,
	// apart from its reset (QuotaWindow.RunsOutAt): zero when not known.
	RunsOut time.Time
	// RunsOutLeft is how much, in Unit, is lost at RunsOut
	// (QuotaWindow.RunsOut): zero when not told
	RunsOutLeft float64
	// Outlasts is how much of what is left, in Unit, outlasts Resets
	// (QuotaWindow.Outlasts): zero when all of it is lost there
	Outlasts float64
	// Credits: the account goes on past this window on its credits
	// (QuotaWindow.Credits)
	Credits bool
	// Free: what is left in it was given for nothing (QuotaWindow.Free);
	// set on a window in pool too, which may be one set aside
	// (Allowance.FreeLeft)
	Free bool
	// Balance is how much is left in Unit, a wallet's reading with no
	// share (QuotaWindow.Balance); nil when not told
	Balance *float64
	// whole is what the whole window holds, as magpie reckoned it from
	// its own calls (QuotaWindow.Holds, else the last kept: KeptWhole);
	// nil when not known. ShortRatio weighs a short window by it.
	whole *WindowHolds
}

// OnCredits says whether the account goes on past its allowance on its
// credits, as its last reading says (a ChatGPT account holding them,
// QuotaWindow.Credits): a window used up doesn't stop it. Whether it is
// let spend them is the user's (CodexCredits).
func (a Allowance) OnCredits() bool {
	for _, l := range a {
		if l.Credits {
			return true
		}
	}
	return false
}

// restarted is when a window that renews at renews (zero: not known) is
// started again: at restart (Restarts) when that is the sooner.
func restarted(renews, restart time.Time) time.Time {
	if !restart.IsZero() && (renews.IsZero() || restart.Before(renews)) {
		return restart
	}
	return renews
}

func (l Limit) applies(model string) bool {
	return (l.Model == "" || strings.Contains(model, l.Model)) && (l.matches == nil || l.matches(model))
}

// For is what an allowance leaves a request for model at now: the share
// used of the fullest window that counts it, and when those windows renew,
// the biggest first — the longest, the week before the five hours in it.
// A window whose reset has passed is empty again, its next reset not known.
func (a Allowance) For(model string, now time.Time) (used float64, renews []time.Time) {
	model = strings.ToLower(model)
	var ls []Limit
	for _, l := range a {
		if !l.applies(model) {
			continue
		}
		if !l.Resets.IsZero() && !l.Resets.After(now) {
			l.Used, l.Resets = 0, time.Time{}
		}
		used = max(used, l.Used)
		ls = append(ls, l)
	}
	sort.SliceStable(ls, func(i, j int) bool {
		if ls[i].Span != ls[j].Span {
			return ls[i].Span > ls[j].Span
		}
		return ls[i].Resets.After(ls[j].Resets)
	})
	for _, l := range ls {
		renews = append(renews, l.Resets)
	}
	return used, renews
}

// CapUsed is For's share over the windows that count model other than a
// budget known to run a day or longer: a rate cap (the five hours), or a
// window that doesn't say how long it runs. Smart and Use before expiry
// hold an account back at routes.LowShare of these only: a rate cap near
// full refuses the requests sent into it before the allowance is read
// again, while what a week has left is lost at its reset, so a week at
// 90% renewing today is spent first, not kept for last
// (ysicing_01858 on Discord). A window whose reset has passed is empty.
// Credits with no reset and no span that tell when they expire
// (Limit.RunsOut) are a budget too, not a rate cap: what is left is lost
// as they expire, so an account at 93% of them whose daily credits end
// this week is spent first, not kept behind one with a third left that
// keeps for months (bitssly, plugins#2298: 小浣熊's daily pool).
func (a Allowance) CapUsed(model string, now time.Time) float64 {
	model = strings.ToLower(model)
	used := 0.0
	for _, l := range a {
		if !l.applies(model) || l.Span >= budgetSpan {
			continue
		}
		if l.Span == 0 && l.Resets.IsZero() && !l.RunsOut.IsZero() {
			continue // credits that expire on their own days: a budget
		}
		if !l.Resets.IsZero() && !l.Resets.After(now) {
			continue
		}
		used = max(used, l.Used)
	}
	return used
}

// Fullest is when the window For's share is of renews: the fullest that
// counts model, the later of those as full. A display pairs the two, so
// it names one window: a Factory account 32% into its week and 16% into
// its month is 32% used, renewing with the week, not the month (#1778).
// Zero when that window's reset isn't known, or has passed (it is empty
// again then, its next reset not known).
func (a Allowance) Fullest(model string, now time.Time) time.Time {
	at, _ := a.fullest(model, now)
	return at
}

// FullestName is the name of the window For's share is of (Fullest's),
// when more than one window counts model: the share alone ("41% used")
// read as the five hours on the Routing page while it was the week's,
// the five hours at 0% (Wing8Aqua on X). Empty when one window, or none,
// counts it, or the vendor didn't name it.
func (a Allowance) FullestName(model string, now time.Time) string {
	_, name := a.fullest(model, now)
	return name
}

func (a Allowance) fullest(model string, now time.Time) (time.Time, string) {
	model = strings.ToLower(model)
	used, at, name, n := -1.0, time.Time{}, "", 0
	for _, l := range a {
		if !l.applies(model) {
			continue
		}
		n++
		if !l.Resets.IsZero() && !l.Resets.After(now) {
			l.Used, l.Resets = 0, time.Time{}
		}
		if l.Used > used || l.Used == used && l.Resets.After(at) {
			used, at, name = l.Used, l.Resets, l.Name
		}
	}
	if n < 2 {
		name = ""
	}
	return at, name
}

// Count is the count of the window For's share is of — the fullest that
// counts model — when the vendor counts it (WorkBuddy's credits): how much
// of of is used, in unit; of is zero when it isn't counted so. A window
// whose reset has passed is empty again.
func (a Allowance) Count(model string, now time.Time) (amount, of float64, unit string) {
	model = strings.ToLower(model)
	used := -1.0
	for _, l := range a {
		if !l.applies(model) {
			continue
		}
		if !l.Resets.IsZero() && !l.Resets.After(now) {
			l.Used, l.Amount = 0, 0
		}
		if l.Used > used {
			used, amount, of, unit = l.Used, l.Amount, l.Of, l.Unit
		}
	}
	return amount, of, unit
}

// Renewal is For's renews as routing ranks them: a window not started,
// or whose reset has passed, that says how long it runs is taken to
// renew that long from now — a five hours not started renews within five
// hours, the soonest of an account that has nothing longer (#576). One
// whose credits left run out before it renews (Limit.RunsOut) renews
// then, as what is left is lost then all the same: WorkBuddy's accounts,
// whose credits have no reset, go by the package that ends first
// (cdredfox on X). One all of whose left outlasts its reset
// (Limit.Outlasts) loses nothing there: it renews when its credits run
// out, and is not known to renew when that isn't told (yegetables,
// plugins#1731: WorkBuddy's Total credits, the plan's spent).
func (a Allowance) Renewal(model string, now time.Time) []time.Time {
	ls := a.renewing(model, now)
	out := make([]time.Time, len(ls))
	for i, l := range ls {
		out[i] = l.Resets
	}
	return out
}

// renewing is the windows that count model as Renewal ranks them, the
// biggest first, each Resets its renewal.
func (a Allowance) renewing(model string, now time.Time) []Limit {
	model = strings.ToLower(model)
	var restart time.Time
	var ls []Limit
	for _, l := range a {
		if !l.applies(model) {
			continue
		}
		if !l.Resets.After(now) {
			l.Used, l.Amount = 0, 0 // its reset has passed: empty again
			l.Resets = time.Time{}
			if l.Span > 0 {
				l.Resets = now.Add(l.Span)
			}
		}
		if l.Outlasts > 0 && l.atReset(min(100, max(0, l.Used))) <= 0 {
			// all it has left outlasts its reset: nothing is lost then,
			// so it renews when its credits run out, if that is told
			l.Resets = time.Time{}
		}
		if l.RunsOut.After(now) && (l.Resets.IsZero() || l.RunsOut.Before(l.Resets)) {
			l.Resets = l.RunsOut
		}
		l.Resets = restarted(l.Resets, restart)
		ls = append(ls, l)
	}
	sort.SliceStable(ls, func(i, j int) bool {
		if ls[i].Span != ls[j].Span {
			return ls[i].Span > ls[j].Span
		}
		return ls[i].Resets.After(ls[j].Resets)
	})
	return ls
}

// Unreached is how many of Renewal's windows, the biggest first, Smart
// passes over, ranking the account by the next one: a window whose left
// the next shorter window can no longer let through before it renews,
// once that one renews, unless what that one has left is used first.
// Both are counted in one unit (Limit.Of): a Volcengine Agent Plan's
// month of 20,000 with 18,372 left, renewing two weeks after its week of
// 7,000 does, can take at most 14,000 after the week renews, so what the
// week has left is lost at its reset as a weekly plan's is, and it ranks
// by its week (#5639, louisgreen0726). While the weeks still to come can
// carry what the month has left, the month is the real cap, as when the
// month holds less than its weeks add up to (#1778), and it ranks by the
// month as before. A week partly before the month renews counts for the
// share of it that is. Only a budget window ranks so (budgetSpan): what
// five hours leave at their reset is never taken for lost, as
// everywhere in Smart. Windows that don't tell their counts, or tell
// them in different units, are never compared: 0.
func (a Allowance) Unreached(model string, now time.Time) int {
	ls := a.renewing(model, now)
	n := 0
	for ; n+1 < len(ls); n++ {
		big, next := ls[n], ls[n+1]
		if big.Of <= 0 || next.Of <= 0 || big.Unit != next.Unit || next.Span < budgetSpan || big.Span <= next.Span ||
			big.Resets.IsZero() || !next.Resets.Before(big.Resets) {
			break
		}
		left := big.Of * (100 - min(100, max(0, big.Used))) / 100
		after := next.Of * float64(big.Resets.Sub(next.Resets)) / float64(next.Span)
		if left <= after {
			break
		}
	}
	return n
}

// Left is how much a wallet that counts model has left, in unit
// (Limit.Balance): the least of its windows that tell a balance. ok is
// false when none does. Only balances in the same unit of one provider are
// compared (routes.Seat.Left).
func (a Allowance) Left(model string) (left float64, unit string, ok bool) {
	model = strings.ToLower(model)
	for _, l := range a {
		if l.Balance == nil || !l.applies(model) {
			continue
		}
		if !ok || *l.Balance < left {
			left, unit, ok = *l.Balance, l.Unit, true
		}
	}
	return left, unit, ok
}

// Lapse is the soonest moment credits left in a window that counts model
// are lost (Limit.RunsOut), zero when none is told or all have passed.
// Smart goes by it when the renewals tie: two WorkBuddy free accounts
// renew together, at the end of the month every one shares, but the
// credits one was given lapse before the other's, and spent first they
// aren't lost (zhaocai_83020 on Discord). Renewal already takes it when it
// comes before the window renews; this tells apart those that come after.
func (a Allowance) Lapse(model string, now time.Time) time.Time {
	model = strings.ToLower(model)
	var t time.Time
	for _, l := range a {
		if l.applies(model) && l.RunsOut.After(now) && (t.IsZero() || l.RunsOut.Before(t)) {
			t = l.RunsOut
		}
	}
	return t
}

// lapseHorizon is how far ahead credits about to be lost count as spent
// already: all of them within a week, none past it (Allowance.Lapsing).
// They were faded across the week before, so a daily check-in reward of a
// few dozen credits, a fraction of a point of a 5000-credit pool, fell
// under the threshold until its last hours (kudi3699 on X).
const lapseHorizon = 7 * 24 * time.Hour

// Lapsing is the share of an allowance, in points of the 0–100 used share,
// that is lost soon whatever is done: what a window that counts model
// loses at RunsOut (RunsOutLeft of Of, never more than it has left), when
// that is within lapseHorizon. Credits that are
// lost unspent cost nothing to spend, so a ranking by the share used takes
// them off it, and an account whose month is half used but whose check-in
// credits lapse tomorrow is not kept behind a fresh one (kudi3699 on X).
// Zero when no window says how much lapses: the amount is never guessed
// from what is left. The most of any window's, as they overlap.
func (a Allowance) Lapsing(model string, now time.Time) float64 {
	model = strings.ToLower(model)
	best := 0.0
	for _, l := range a {
		if !l.applies(model) || !l.RunsOut.After(now) || l.RunsOutLeft <= 0 || l.Of <= 0 {
			continue
		}
		if l.RunsOut.Sub(now) >= lapseHorizon {
			continue
		}
		u := min(100, max(0, l.Used))
		best = max(best, min(100*l.RunsOutLeft/l.Of, 100-u))
	}
	return best
}

// Full is when an account used up for model can take it again: the last
// reset of its windows that are full, zero when none is or it isn't known.
func (a Allowance) Full(model string, share float64, now time.Time) time.Time {
	model = strings.ToLower(model)
	var t time.Time
	for _, l := range a {
		if l.applies(model) && l.Used >= share && l.Resets.After(now) && l.Resets.After(t) {
			t = l.Resets
		}
	}
	return t
}

// Scoped says whether some window of the allowance counts some models only
// and counts model: Opus's or Fable's own week. A refusal of model with none
// of its windows read full may be that window's, read before it filled.
func (a Allowance) Scoped(model string) bool {
	model = strings.ToLower(model)
	return slices.ContainsFunc(a, func(l Limit) bool { return (l.Model != "" || l.matches != nil) && l.applies(model) })
}

// budgetSpan is the shortest window that is a budget rather than a rate
// cap: the week (Kiro's month too), not the five hours in it — what the
// five hours leave at their reset is nothing lost.
const budgetSpan = 24 * time.Hour

// weekSpan is the budget window an account is taken to have when its
// vendor tells none a day or longer, or tells one without saying how long
// it runs or when it renews.
const weekSpan = 7 * 24 * time.Hour

// Pace is the share of its week an account has left for model, per hour
// until that week renews: the rate it would have to be used at to spend
// the week just in time, so the account with the highest has the most to
// lose at its reset. Of several budget windows that count the model
// (Opus's own beside the general), the tightest; due is when that one
// renews, zero when it isn't known. A window not started, or whose reset
// isn't known, is taken to run its whole span from now; one that doesn't
// say how long it runs (a plugin may not) is a budget, for as long as its
// reset says, else a week, or until its soonest credits lapse when it
// tells that and it is later (Limit.RunsOut: nothing it has is lost
// before, #9706). The hours until a reset are never taken as
// fewer than one, or a window a minute from renewing would outweigh all
// the rest. An account whose vendor tells no budget window, only a short
// one (Claude Enterprise's five hours), has nothing longer to keep for:
// what its five hours have left is lost at their reset, so it goes by
// that, per hour until then — the whole span when not started (#576):
// ahead of nearly every week, behind only one with more of it to lose
// sooner. Where the reading may leave a week out (a Claude account only
// heard of as Claude Code answered, partial) it is instead taken to have
// a week not started with the share its fullest window has used: those
// go by what they have used, among the rest as the fresh are. An
// account whose windows an auto-used reset starts again sooner than they
// renew (Restarts) goes by that instead, and due is then that time: what
// it has left is lost there. Credits in a budget window that expire
// before it renews (Limit.RunsOut) are lost sooner still: the window goes
// by those that expire first, per hour until they do, when that is the
// more — what expires as a share of the window (RunsOutLeft of Of), or
// all it has left when the amount isn't told, as Renewal takes it. A
// WorkBuddy account whose check-in credits expire tomorrow goes ahead of
// one whose month has more left but nothing expiring (lcyksp on
// Discord); due is then the expiry. What of a window's left outlasts its
// reset (Limit.Outlasts) is not lost there: only the rest is spread over
// the hours until it, and what of the outlasting part runs out later
// (RunsOutLeft) over the hours until then, when that is the more
// (yegetables, plugins#1731: WorkBuddy's Total credits renew with the
// plan's a day away, while the extra credits in them end in a week).
//
// Beside the week, a short window of an hour or more (Codex's and
// Claude's five hours) caps what of the week can be spent before it
// renews: what it has left, as a share of the week (left / ShortRatio),
// per hour until it renews, is the account's pace when that is the less,
// and due is then its renewal (xianhongtao on Discord: an account near
// the end of its five hours went first on a healthy week, and was sent
// into its cap). With the five hours fresh this is seldom the less: 100
// / 7 / 5 h is about 2.9, against a fresh week's 0.6.
func (a Allowance) Pace(model string, now time.Time) (pace float64, due time.Time) {
	r := a.pace(model, now)
	return r.pace, r.due
}

// PaceShort is, when Pace went by a short window beside the week (its
// five hours), that window's own share left at its reset; ok is false
// when Pace went by the week, or by the short window alone.
func (a Allowance) PaceShort(model string, now time.Time) (left float64, ok bool) {
	r := a.pace(model, now)
	return r.shortLeft, r.short
}

type paceRead struct {
	pace      float64
	due       time.Time
	short     bool    // the short window beside the week decided it
	shortLeft float64 // that window's share left at its reset
}

func (a Allowance) pace(model string, now time.Time) paceRead {
	model = strings.ToLower(model)
	var restart time.Time
	// until is how long a window runs from now and renews when; a restart
	// sooner cuts it short
	cut := func(until time.Duration, renews time.Time) (time.Duration, time.Time) {
		if !restart.IsZero() && restart.Before(now.Add(until)) {
			return restart.Sub(now), restart
		}
		return until, renews
	}
	type shortOne struct {
		l      Limit
		left   float64
		until  time.Duration
		renews time.Time
	}
	var shorts []shortOne
	var pace float64
	var due time.Time
	var week Limit // the budget window pace went by
	any, used := false, 0.0
	short, partial, shortPace, shortDue := false, false, 0.0, time.Time{}
	for _, l := range a {
		if !l.applies(model) {
			continue
		}
		partial = partial || l.partial
		u := min(100, max(0, l.Used))
		if !l.Resets.IsZero() && !l.Resets.After(now) {
			u = 0 // its reset has passed: empty again
		}
		if l.Span != 0 && l.Span < budgetSpan {
			used = max(used, u)
			until, renews := l.Span, time.Time{}
			if l.Resets.After(now) {
				until, renews = l.Resets.Sub(now), l.Resets
			}
			until, renews = cut(until, renews)
			if p := l.atReset(u) / max(until, time.Hour).Hours(); !short || p < shortPace {
				shortPace, shortDue, short = p, renews, true
			}
			shorts = append(shorts, shortOne{l, l.atReset(u), until, renews})
			continue
		}
		until, renews := l.Span, time.Time{}
		if until == 0 {
			until = weekSpan
			// credits that lapse on their own days, with no reset: none
			// of what is left is lost before the soonest of them lapse,
			// so a purchase that keeps for months goes by those months,
			// not a week, behind daily credits that end this week
			// (bitssly, plugins#2298; #9706)
			if l.Resets.IsZero() && l.RunsOut.After(now.Add(weekSpan)) {
				until, renews = l.RunsOut.Sub(now), l.RunsOut
			}
		}
		if l.Resets.After(now) {
			until, renews = l.Resets.Sub(now), l.Resets
		}
		until, renews = cut(until, renews)
		p := l.atReset(u) / max(until, time.Hour).Hours()
		if q, at, ok := l.expiring(u, now, now.Add(until)); ok && q > p {
			p, renews = q, at
		}
		if !any || p < pace {
			pace, due, any, week = p, renews, true, l
		}
	}
	if !any {
		if short && !partial {
			return paceRead{pace: shortPace, due: shortDue}
		}
		return paceRead{pace: (100 - used) / weekSpan.Hours()}
	}
	// the short windows beside the week (xianhongtao on Discord): what
	// the account can spend of its week before a short one renews is at
	// most what that one has left, as a share of the week (ShortRatio),
	// so an account nearly out of its five hours goes by that, per hour
	// until they renew, when it is the less
	r := paceRead{pace: pace, due: due}
	for _, s := range shorts {
		if s.l.Span < time.Hour {
			continue // a rate cap of minutes, not an allowance
		}
		if p := s.left / ShortRatio(week, s.l) / max(s.until, time.Hour).Hours(); p < r.pace {
			r = paceRead{pace: p, due: s.renews, short: true, shortLeft: s.left}
		}
	}
	return r
}

// shortPerWeek is how many of its five hours an account's week holds
// when neither the vendor nor magpie's own calls tell (xianhongtao on
// Discord: 1:7).
const shortPerWeek = 7.0

// ShortRatio is how many times short's whole the budget window week
// holds, both read as shares: the vendor's own counts of the two, when
// it tells both in one unit; else the wholes magpie reckoned from its
// own calls (WindowHolds, Limit.whole: by API-priced cost when both are
// priced, else by tokens); else shortPerWeek for five hours in a week,
// scaled to the spans they have (a month holds four and a bit weeks, an
// hour a fifth of five). A told or reckoned ratio below one, or above
// the number of short windows the week could hold, isn't believed.
func ShortRatio(week, short Limit) float64 {
	ws := week.Span
	if ws == 0 {
		ws = weekSpan
	}
	ss := short.Span
	if ss <= 0 {
		ss = 5 * time.Hour
	}
	sane := func(r float64) bool { return r >= 1 && r <= float64(ws)/float64(ss) }
	if week.Of > 0 && short.Of > 0 && week.Unit == short.Unit {
		if r := week.Of / short.Of; sane(r) {
			return r
		}
	}
	if r, ok := wholeRatio(week.whole, short.whole); ok && sane(r) {
		return r
	}
	return shortPerWeek * (float64(ws) / float64(weekSpan)) * (float64(5*time.Hour) / float64(ss))
}

// wholeRatio is w's whole over s's, by cost at API prices when both are
// priced (their base rates when told), else by tokens.
func wholeRatio(w, s *WindowHolds) (float64, bool) {
	if w == nil || s == nil {
		return 0, false
	}
	cost := func(h *WindowHolds) float64 {
		if h.BaseCost > 0 {
			return h.BaseCost
		}
		return h.Cost
	}
	if w.Priced && s.Priced && cost(w) > 0 && cost(s) > 0 {
		return cost(w) / cost(s), true
	}
	if w.Tokens > 0 && s.Tokens > 0 {
		return float64(w.Tokens) / float64(s.Tokens), true
	}
	return 0, false
}

// expiring is the pace of what a window loses at RunsOut, when that
// comes after now and before ends, the window's renewal: the share that
// expires (RunsOutLeft of Of, at most all), else all it has left (100-u),
// per hour until then, never fewer than one. Past ends it is what of
// that outlasts the reset (Outlasts of Of), when some does: WorkBuddy's
// extra credits that end a week after the plan's month renews.
func (l Limit) expiring(u float64, now, ends time.Time) (pace float64, at time.Time, ok bool) {
	if !l.RunsOut.After(now) {
		return 0, time.Time{}, false
	}
	share := 100 - u
	if l.RunsOutLeft > 0 && l.Of > 0 {
		share = min(100, 100*l.RunsOutLeft/l.Of)
	}
	if !l.RunsOut.Before(ends) {
		if l.Outlasts <= 0 || l.Of <= 0 {
			return 0, time.Time{}, false
		}
		share = min(share, 100*l.Outlasts/l.Of)
	}
	return share / max(l.RunsOut.Sub(now), time.Hour).Hours(), l.RunsOut, true
}

// atReset is the share of the window, in points of the 0–100 used share,
// that is lost at its reset with u used: all it has left, less what
// outlasts the reset (Outlasts of Of). WorkBuddy's Total credits renew
// with the plan's credits, while the extra credits in them run on to
// their own ends: with the plan's spent, nothing of the 57% left is lost
// at the reset a day away (yegetables, plugins#1731).
//
// Less than lostNothing of Unit is nothing: the used share and Outlasts
// are two sums of the vendor's 8-decimal counts, read from two lists, and
// a few millionths of a credit apart kept the reset as the renewal of an
// account whose plan's credits were spent, every extra credit it had
// left outlasting it, so Free quota by expiry kept it first beside
// accounts whose plan's credits were still to lose at the same hour
// (joeshen2021, plugins#1498).
func (l Limit) atReset(u float64) float64 {
	left := 100 - u
	if l.Outlasts > 0 && l.Of > 0 {
		left = max(0, left-100*l.Outlasts/l.Of)
		if left*l.Of/100 < lostNothing {
			left = 0
		}
	}
	return left
}

// lostNothing is how little of a window's Unit, lost at its reset, is
// taken as nothing (atReset): under a hundredth, what the vendor's own
// panel rounds to.
const lostNothing = 0.01

// OnRenewed has f told when an account's usage windows were started again
// (a Codex reset spent), or a reading of them (Allowances) finds one it
// was full in full no more, so what sat out waiting for them can come
// back; agent is the one its usage is read under (Account.UsageAgent).
// And, as agent "" and the key's KeyAllowanceID, when a reading of a key's
// own windows finds one it was full in full no more: its limit raised in
// its panel, or its usage reset.
func OnRenewed(f func(agent, user string)) {
	renewedHooks.Lock()
	renewedHooks.fs = append(renewedHooks.fs, f)
	renewedHooks.Unlock()
}

var renewedHooks struct {
	sync.Mutex
	fs []func(agent, user string)
}

// OnStarted has f told as OnRenewed is, and by the same tellings, but
// only when a window stands started again in fact: a reading finding one
// it was full in full no more with its reset gone by, or standing a new,
// later cycle, or a reset spent on them. What a vendor itself gave the
// time of waits for that, not for a reading that merely finds its window
// less than full while the vendor's own word stands (#2718).
func OnStarted(f func(agent, user string)) {
	startedHooks.Lock()
	startedHooks.fs = append(startedHooks.fs, f)
	startedHooks.Unlock()
}

var startedHooks struct {
	sync.Mutex
	fs []func(agent, user string)
}

// OnEased has f told when a reading finds an account's window clearly
// roomier than the last did (Allowance.eased) while not telling it
// renewed, or when a reading the user asked for finds room in an account
// routing reads nothing of (agy-cli's, agyAskedCard): what the vendor
// gave the time of is asked once again, its refusal standing otherwise.
// agent and user are OnRenewed's; room says whether the reading leaves
// model (or, for "", the whole account) room, so a rest of a model still
// read full isn't asked for another's window.
func OnEased(f func(agent, user string, room func(model string) bool)) {
	easedHooks.Lock()
	easedHooks.fs = append(easedHooks.fs, f)
	easedHooks.Unlock()
}

var easedHooks struct {
	sync.Mutex
	fs []func(agent, user string, room func(model string) bool)
}

// tellEased tells those OnEased asked.
func tellEased(agent, user string, room func(model string) bool) {
	easedHooks.Lock()
	fs := easedHooks.fs
	easedHooks.Unlock()
	for _, f := range fs {
		f(agent, user, room)
	}
}

// tellRenewed tells those OnRenewed asked.
func tellRenewed(agent, user string) {
	renewedHooks.Lock()
	fs := renewedHooks.fs
	renewedHooks.Unlock()
	for _, f := range fs {
		f(agent, user)
	}
}

// tellStarted tells those OnStarted asked.
func tellStarted(agent, user string) {
	startedHooks.Lock()
	fs := startedHooks.fs
	startedHooks.Unlock()
	for _, f := range fs {
		f(agent, user)
	}
}

// KeptWhole is the whole of an account's window, as magpie last reckoned
// it from its own calls (package usage keeps them across a reset, by the
// card's provider, the account and the window's LineName); nil when none
// was. Set by package usage.
var KeptWhole = func(card, user, line string) *WindowHolds { return nil }

// allowanceOf keeps the windows that can stop an account.
func allowanceOf(ws []QuotaWindow, now time.Time) Allowance {
	// Antigravity keeps the vendor's ids in its windows (and on disk),
	// while requests can name the collapsed model. Use the same families
	// as the picker, without needing the live catalog to have been saved.
	var raw []catalog.Model
	for _, w := range ws {
		if w.Family != "" && w.Model != "" && !w.Aside {
			raw = append(raw, catalog.Model{ID: w.Model})
		}
	}
	families := map[string]map[string]bool{}
	for _, f := range antigravityFamilies(raw) {
		if len(f.variants) > 1 {
			ids := map[string]bool{f.id: true}
			for _, v := range f.variants {
				ids[v.ID] = true
			}
			for _, v := range f.variants {
				families[v.ID] = ids
			}
		}
	}
	resets := func(w QuotaWindow) time.Time {
		switch {
		case w.ResetsAt != nil:
			return *w.ResetsAt
		case w.ResetSecs > 0:
			return now.Add(time.Duration(w.ResetSecs) * time.Second)
		}
		return time.Time{}
	}
	var a Allowance
	at := map[string]int{} // a model's own window, by its model
	for _, w := range ws {
		if w.Aside || w.Text {
			continue
		}
		l := Limit{Used: w.Used, Span: w.Span, Model: w.Model, Amount: w.Amount, Of: w.Limit, Unit: w.Unit, matches: w.matches, partial: w.partial, Name: w.Name, Credits: w.Credits, Resets: resets(w), whole: w.Holds}
		if ids := families[w.Model]; ids != nil && w.Family != "" && w.matches == nil {
			l.Model = ""
			l.matches = func(model string) bool { return ids[model] }
		}
		if w.Family != "" && w.Model != "" {
			at[w.Model] = len(a)
		}
		if w.RunsOutAt != nil {
			l.RunsOut, l.RunsOutLeft = *w.RunsOutAt, w.RunsOut
		}
		l.Outlasts, l.Free = w.Outlasts, w.Free
		if w.Balance != nil {
			// a wallet is known by its balance, with no share invented:
			// one with nothing left is used up, as the vendor refuses it
			b := *w.Balance
			l.Balance = &b
			if b <= 0 {
				l.Used = max(l.Used, 100)
			}
		}
		a = append(a, l)
	}
	// a pool's own windows, set aside for routing, hold its models at
	// their caps (pluviophile714 on Discord), under their LineName
	for _, w := range ws {
		if !w.PoolWindow() || w.Text {
			continue
		}
		pl := Limit{Used: w.Used, Span: w.Span, Name: w.LineName(), Resets: resets(w)}
		for _, m := range PoolMembers(ws, w) {
			if i, ok := at[m.Model]; ok {
				a[i].pool = append(a[i].pool, pl)
			}
		}
	}
	// a window set aside since the user capped it (WorkBuddy's "Credits"
	// once the plan's and the extra credits are counted together, ferock
	// on Discord) holds at that cap still: the user's value outlives the
	// plugin's change of which window stops the account
	for _, w := range ws {
		if !w.Aside || w.Text || w.Model != "" || w.PoolWindow() {
			continue
		}
		// with its count, so a cap of an amount of its unit holds too
		al := Limit{Used: w.Used, Span: w.Span, Name: w.Name, Resets: resets(w), aside: true,
			Amount: w.Amount, Of: w.Limit, Unit: w.Unit, extra: w.Extra, Free: w.Free}
		for i := range a {
			a[i].pool = append(a[i].pool, al)
		}
	}
	return a
}

// FreeLeft says whether a window that counts model, or one set aside
// beside it, holds quota given for nothing that isn't used up
// (QuotaWindow.Free): a daily check-in's credits or a monthly free grant
// on an account whose plan isn't free (Jiabubu on Discord: Trae CN's,
// Qoder CN's and MiniMax's, routed free quota by expiry). Routing that
// spends free quota first counts such an account as on a free plan.
func (a Allowance) FreeLeft(model string) bool {
	for _, l := range a.capLimits(model) {
		if l.Free && l.Used < 100 {
			return true
		}
	}
	return false
}

// capLimits are the windows of a that count model, each with the windows
// of the pool it draws on, which hold it at caps only.
func (a Allowance) capLimits(model string) []Limit {
	var out []Limit
	for _, l := range a {
		if l.applies(model) {
			out = append(append(out, l), l.pool...)
		}
	}
	return out
}

// ReadsOutEnded waits up to within for the reads left out (readsOut) to
// end, and answers how many still run. For tests: a read a test of
// another package started (the gateway's, through KeyAllowance) runs on
// into the next test's home and its swapped globals otherwise (#9373).
func ReadsOutEnded(within time.Duration) int {
	deadline := time.After(within)
	for {
		readsOut.Lock()
		n, idle := readsOut.n, readsOut.idle
		readsOut.Unlock()
		if n == 0 {
			return 0
		}
		select {
		case <-idle:
		case <-deadline:
			return n
		}
	}
}
