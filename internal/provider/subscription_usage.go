package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// QuotaWindow is one rolling allowance reported by a subscription provider.
type QuotaWindow struct {
	Unlimited bool       `json:"unlimited,omitempty"`
	Name      string     `json:"name"`
	Used      float64    `json:"used"`
	ResetsAt  *time.Time `json:"resetsAt,omitempty"`
	ResetSecs int64      `json:"resetSecs,omitempty"`
	// NotReadSince is set on a window of a reading kept from before (one
	// standing in for a read that failed or was held, keepLast's, or a
	// Claude account's kept windows) whose reset has passed since it was
	// read: that reset. The window has started again, so its Used is 0
	// and its ResetsAt nil, as routing goes by (resetPassed), but nothing
	// has read it since, so what it holds now is unknown: the GUI, the
	// menu bar, the TUI and `magpie quota` say that, never "100% left"
	// (shrekcg, plugins#1923: agy's held reads showed a 5 hours at 56%
	// used as 100% left for an hour and a half).
	NotReadSince *time.Time `json:"notReadSince,omitempty"`
	Display      string     `json:"display,omitempty"`
	// Text is set on a window that is its Display alone, with no share
	// to tell: a plugin's row of what an account holds or has done
	// (AutoClaw's 积分余额 and 每日签到, Cursor's on-demand spend, ZCode's
	// gift to claim), which plugins send set aside with used 0 and no
	// count. Its Used is no reading, so it is told as its text, never as
	// "100% left". Claude's "Extra usage" row (claudeOveragesWindow) is
	// the one Text window with Used 100: the account counts as spent.
	Text bool `json:"text,omitempty"`
	// Lane names a window of an allowance apart from the account's own
	// ("images", ImageLane): its row is Text, and says only when it comes
	// back, if known. Added as cards are handed out (WithImageLane), never
	// cached.
	Lane string `json:"lane,omitempty"`
	// Amount of Limit is the window's own count in Unit, when the vendor
	// counts it so (WorkBuddy's credits): Used is Amount as a share of
	// Limit. The GUI says it as used or left, as it says the share (#659).
	Amount float64 `json:"amount,omitempty"`
	Limit  float64 `json:"limit,omitempty"`
	Unit   string  `json:"unit,omitempty"`
	// RunsOutAt is when the soonest of what is left is lost, and RunsOut
	// how much (in Unit), when it runs out apart from the window's reset:
	// WorkBuddy's credits come in packages that each end on their own
	// day. Smart routing takes it for the window's renewal (cdredfox on X).
	RunsOutAt *time.Time `json:"runsOutAt,omitempty"`
	RunsOut   float64    `json:"runsOut,omitempty"`
	// Outlasts is how much of what is left, in Unit, outlasts the
	// window's reset: credits it counts that don't renew with it, as the
	// extra credits in WorkBuddy's Total credits, which renews with the
	// plan's. Routing takes only the rest as lost at the reset
	// (Allowance.Pace, Renewal; yegetables, plugins#1731). Zero when all
	// of it is lost there.
	Outlasts float64 `json:"outlasts,omitempty"`
	// Free: what is left in the window was given for nothing, a daily
	// check-in's credits or a monthly free grant, on whatever plan the
	// account is (Trae CN's packs charged 0, MiniMax's check-in batches).
	// Routing that spends free quota first counts an account with any of
	// it left as free (Allowance.FreeLeft), as it counts a free plan.
	Free bool `json:"free,omitempty"`
	// Balance is how much is left of the window in Unit, when the vendor
	// tells only that: a prepaid wallet, with no total to take a share of
	// (SuperMagic's points, #3950). Used is then no reading (0); the GUI
	// says the figure left, and routing knows the account by it and puts
	// the one with the most left first among a provider's accounts in the
	// same unit (Allowance.Left). nil when not told. On an account with a
	// usage cap, Amount of Limit and Used are what the wallet spent in the
	// cap's period instead (wallet_spend.go, #5770), for the cap to hold.
	Balance *float64 `json:"balance,omitempty"`
	// BalanceText is what a wallet's window says in place of "6,291 积分
	// left" (BalanceText), when the plugin words the figure itself: a
	// vendor that tells a balance and no total, whose name already says
	// what is left (MusicBuddy's 积分, #9532). The window is still a
	// wallet's: routing goes by Balance, and one at 0 is used up.
	BalanceText string `json:"balanceText,omitempty"`
	// Marker is a share used, 0 to 100, the window's meter draws a line
	// at: a position its plugin names on the allowance, beside the fill
	// or, with no share told, alone on an empty track (#9314). Display
	// only; routing never reads it.
	Marker *float64 `json:"marker,omitempty"`
	// Spent is, on a wallet's window (Balance), how much of it magpie saw
	// go since SpentSince, the first reading of the period a cap counts it
	// over: the window's own until its reset, else the local day
	// (wallet_spend.go). nil when not counted.
	Spent      *float64   `json:"spent,omitempty"`
	SpentSince *time.Time `json:"spentSince,omitempty"`
	// Family is the model family a per-model window belongs to (Antigravity's
	// "Gemini 3.1 Pro (High)" is Gemini's), for the GUI to show one figure a
	// family, the tightest; each window is still here, and routing reads
	// them one by one.
	Family string `json:"family,omitempty"`
	// Pool is the group of models that share one allowance (Antigravity's
	// "Gemini", "Claude & GPT"): on the group's own windows, a 5-hour and
	// a weekly, which name no Model, and on each per-model window drawing
	// on it, for the GUI to show the group's windows in place of its
	// models'.
	Pool string `json:"pool,omitempty"`

	// For routing (see Allowances): how long the window runs, zero when
	// not known; the only models it counts, by a word in their ids
	// ("opus"), when it doesn't count them all; and Aside when using it up
	// doesn't stop the account — on-demand spending past the allowance,
	// or Copilot's code completions, which no request here makes. Aside
	// is told in the json too: a place that shows one window for an
	// account or a provider (the Routing page's folds and groups) shows
	// one that stops it, as routing goes by, not WorkBuddy's plan credits
	// used up beside its Total credits (chen on Discord: an empty bar
	// over accounts with 72% left).
	Span  time.Duration `json:"-"`
	Model string        `json:"-"`
	Aside bool          `json:"aside,omitempty"`
	// Group is set on a custom provider's quota group (quota_groups.go),
	// and AlertAt on one with an alert share of its own, which the usage
	// alert tells it at in place of Settings' (dueAlerts).
	Group   bool `json:"group,omitempty"`
	AlertAt int  `json:"alertAt,omitempty"`
	// Credits is set on each window of a ChatGPT account that holds
	// credits (has_credits with a balance left, or unlimited): using the
	// window up doesn't stop it, the vendor spends the credits instead
	// (codexGoesOnCredits); and on each of a Kimi Code key's while its
	// booster holds money (kimiBooster), and of a GLM Coding Plan key's
	// while its booster packs hold credits (withZhipuBooster). Routing
	// reads it (Allowance.OnCredits); kept with the reading, so one shown
	// from before still says it.
	Credits bool `json:"credits,omitempty"`
	// Extra is set on a Claude account's "Usage credits" window
	// (claudeExtraWindow): the extra usage Anthropic bills past the plan,
	// set aside. A cap the user sets on it holds the account at 100% of a
	// plan window once reached (Allowance.extraCapped), never outright.
	Extra bool `json:"extra,omitempty"`
	// Capped is set, for the GUI only (WithCapped), on a window an
	// account's usage cap counts: neither Aside nor unlimited. One model's
	// own counts for that model (CapHeld), so it is marked like the rest.
	Capped bool `json:"capped,omitempty"`
	// CapsSome is set beside Capped on a window that counts some models
	// only — one model's own, or a pool's — so the cap holds the account
	// for those alone, and the GUI says which.
	CapsSome bool `json:"capsSome,omitempty"`
	// CapID is, beside Capped, how the window is known to a cap of its
	// own (WindowCapID), for the GUI to set and show one.
	CapID string `json:"capId,omitempty"`
	// OwnCap is set beside Capped on a window set aside: only a cap the
	// user set on it itself holds the account there (WindowCaps.own),
	// never the account's, and the GUI offers none new.
	OwnCap bool `json:"ownCap,omitempty"`
	// Holds is what the whole window holds, reckoned from magpie's own
	// calls through the account (usage.WithWindowHolds), for the GUI and,
	// through ReckonHolds, magpie quota --json and /v1/magpie/quotas
	// (#2333); nil where that can't be told honestly.
	Holds *WindowHolds `json:"holds,omitempty"`
	// HoldsWhy is, where Holds is nil on a window of an account's own card
	// that runs out and starts again, why its whole isn't told (#2045):
	// HoldsLow, HoldsNoClock, HoldsNoSpan, HoldsBeforeLog,
	// HoldsNoneRouted, HoldsCredits or HoldsBalance (which the Usage page
	// doesn't list). Empty where no whole is ever told (a pool, a family,
	// a wallet, another magpie's card).
	HoldsWhy string `json:"holdsWhy,omitempty"`
	// Spend is the window's whole in money, from magpie's spend against
	// the share's fall (usage.WithWindowHolds), where Holds isn't told and
	// the vendor gives only a share used; SpendWhy, where it was tried and
	// isn't told, why (Spend*). Neither on any other window.
	Spend    *WindowSpend `json:"spend,omitempty"`
	SpendWhy string       `json:"spendWhy,omitempty"`
	// StartsAt is when the window began (Bounds), for the GUI only
	// (WithWindowStarts): with ResetsAt it places an even pace through the
	// window, which the card's Pace number is measured from (fflake33).
	StartsAt *time.Time `json:"startsAt,omitempty"`
	// Period is, for the GUI only (WithWindowPeriods), how long the window
	// runs in seconds, as magpie knows it (Length): the Usage table puts
	// a window in the column of its length, whatever its name (LotusDecoder
	// on X). 0 when not known.
	Period int64 `json:"period,omitempty"`
	// TrayKind is, for the GUI only, how Settings names the window among
	// those the menu bar can show (gui.withTrayKinds): "5h", "7d",
	// "month", "7d:grok bot"; empty on one the menu bar can't say as a
	// percent.
	TrayKind string `json:"trayKind,omitempty"`
	// TrayExtra is, for the GUI only, set on a window with a TrayKind that
	// the menu bar shows only when picked (gui.trayChoices): money aside,
	// one model's window, Cursor's Grok Bot.
	TrayExtra bool `json:"trayExtra,omitempty"`
	// HeldBy is, for the GUI only (WithHeldWindows), the name of another
	// window of the account that is used up and stops it for every model
	// ("7 days"): what is left of this one can't be used until that one
	// starts again, so a sum over accounts counts it as nothing left
	// (#4791).
	HeldBy string `json:"heldBy,omitempty"`
	// ModelsOff is, for the GUI only (WithModelsOff), set on a window that
	// counts some models only, every one of which the card's account was
	// set not to serve (Axel Burks on Discord): Usage › Overview and the
	// menu bar leave it out, the provider's editor shows it.
	ModelsOff bool `json:"modelsOff,omitempty"`
	// ForModels is, for the GUI only (WithModelScope), on a window that
	// counts some models only, those of its card's Models it counts: a
	// Routing seat shows it only for one of them.
	ForModels []string `json:"forModels,omitempty"`
	// matches further scopes pools whose membership isn't one model word.
	matches func(string) bool
	// models and notModels are the lists a plugin's window named matches
	// by (quotaOfPlugin), so the reading is kept on disk with them
	// (keepLast) and matches made again from them when it is read back.
	models, notModels []string
	// partial is set on the windows of a reading that may leave some out:
	// a Claude account only heard of as Claude Code answered (its
	// rate_limit_event names one window at a time), never read whole by
	// /usage — five hours alone there needn't mean no week.
	partial bool
	// noShare is set on a window set aside whose used the plugin left
	// out: its Used is 0 for want of a share said, not a reading at 0, so
	// quota history keeps no line for it (#4825). The card still tells
	// the row's text and routing still sets it aside.
	noShare bool
}

// SubscriptionQuota is provider-reported allowance usage. This is separate
// from Dial's local token log: vendors expose percentages, not token totals.
type SubscriptionQuota struct {
	Provider  string        `json:"provider"`
	Name      string        `json:"name"`
	Icon      string        `json:"icon"`
	Plan      string        `json:"plan,omitempty"`
	AccessSKU string        `json:"accessSku,omitempty"`
	User      string        `json:"user,omitempty"` // the account, so two of one vendor tell apart
	Windows   []QuotaWindow `json:"windows"`
	// Models is, for the GUI only (WithModelScope), what a window's
	// ForModels are out of: the models the account is listed with.
	Models  []string `json:"models,omitempty"`
	Balance string   `json:"balance,omitempty"` // what is left on an API key, instead of windows
	// BalanceParts are the Balance's amounts each apart, when the balance
	// field the user wrote has several or a percent (cardParts)
	BalanceParts []BalancePart `json:"balanceParts,omitempty"`
	// BalanceSplit is what the Balance is made of, when the vendor tells
	// it: DeepSeek's granted credit and the money topped up, each a part
	// labelled SplitGranted or SplitTopUp
	BalanceSplit []BalancePart `json:"balanceSplit,omitempty"`
	// BalanceTrend is the Balance over time, as magpie read it, and when
	// it runs out at that pace (balance_history.go)
	BalanceTrend *BalanceTrend `json:"balanceTrend,omitempty"`
	// Estimate is set when the Balance is one the user typed less what
	// magpie priced the key's calls at since (key_balance_own.go), not a
	// vendor's reading
	Estimate *BalanceEstimate `json:"estimate,omitempty"`
	// SharedBalance is set on each key of a provider found to read one
	// account's balance with others (balance_shared.go): the name of the
	// first of them, whose card shows it once for all
	SharedBalance string `json:"sharedBalance,omitempty"`
	// CreditsPool is set on each ChatGPT account whose Balance is its
	// workspace's credits, another account of that workspace being signed
	// in too (credits_pool.go): the name of the first of them, the same on
	// each, so a sum counts the credits once. Set as cards are handed out,
	// never cached.
	CreditsPool string `json:"creditsPool,omitempty"`
	// SamePlan is set on a ChatGPT API account's row in the account lists
	// (LoginUsageShown) that shows the reading of the Codex account that
	// is the same ChatGPT account: that Codex account's user, whose card
	// a refresh reads again (samePlanReadings). Never cached.
	SamePlan string `json:"samePlan,omitempty"`
	// Until is when the plan's paid time ends: it renews then when Renew
	// is "auto", is over when "off", and either when "" (the vendor
	// doesn't say which).
	Until *time.Time `json:"until,omitempty"`
	Renew string     `json:"renew,omitempty"`
	Error string     `json:"error,omitempty"`
	// NeedsAccessKey is a plan read with the account's access key, which
	// its provider hasn't (accessKeyCard, #1821): the Usage page offers
	// the provider's settings to give it in.
	NeedsAccessKey bool `json:"needsAccessKey,omitempty"`
	// SeeAt is the vendor's page that shows what its API tells no key:
	// OpenCode Zen's credits, on its console (errOpenCodeNoBalance). The
	// Usage page offers to open it.
	SeeAt string `json:"seeAt,omitempty"`
	// AsOf is when an allowance shown in place of one that couldn't be
	// read was read (see keepLast); nil for a reading just made.
	AsOf *time.Time `json:"asOf,omitempty"`
	// ReadDeferred distinguishes a reading deliberately not requested from
	// a request that failed. AsOf and ReadAt still date the cached values.
	ReadDeferred bool `json:"readDeferred,omitempty"`
	// ReadWhenAsked says the reading AsOf is the one the user last asked
	// for, kept until the next (agy-cli's, keptAgyUsage): its time is that
	// refresh's, and nothing was put off, so the app doesn't say the
	// reading wasn't refreshed this time (Zhenbao TONG on Discord: right
	// after a refresh it said 本次未主动刷新).
	ReadWhenAsked bool `json:"readWhenAsked,omitempty"`
	// ReadError is why the reading AsOf stands in for failed, so a
	// stand-in that has lasted days says why (tmr11235 on X: agy-cli's
	// quota "as of" four days back, with no reason given).
	ReadError string `json:"readError,omitempty"`
	// ReadAt is when what is shown was read: a key's balance, kept a
	// minute (KeyBalances), or an account's allowance, which a cache (a
	// minute's, or a Claude account's until Claude Code tells it again)
	// can hand back long after; nil when not known.
	ReadAt *time.Time `json:"readAt,omitempty"`
	// Resets are the rate-limit resets a plan holds, nil when it
	// holds none (zhipu_resets.go).
	Resets *ResetCredits `json:"resets,omitempty"`
	// Held is set on a ChatGPT account the Codex app sends nothing for
	// now (codexHeld): not on a window at 100% alone, which credits get
	// past.
	Held bool `json:"held,omitempty"`
	// Daily is the account's credits used day by day, as magpie counted
	// them from its readings (credits_daily.go): its first credits
	// window's, and MoreDaily its other pools', each apart.
	Daily     *DailyCredits   `json:"daily,omitempty"`
	MoreDaily []*DailyCredits `json:"moreDaily,omitempty"`
	// Off is set on the card of an account its provider's list has turned
	// off or paused (WithAccountsOff): the tray panel leaves it out, and no
	// "All N accounts" strip counts it. Never cached, added as the page
	// asks.
	Off bool `json:"off,omitempty"`
	// Kind is the card's kind as another magpie is told it (CachedCards):
	// subscription, plan or balance; "" here.
	Kind string `json:"kind,omitempty"`
	// From is the remote magpie a card is that one's (remote_quotas.go),
	// by its name here; "" for this computer's own.
	From string `json:"from,omitempty"`
	// Via is the magpies (catalog.Self) a card told another magpie
	// passed through, the one that read it first, this one last
	// (CachedCards): the receiver leaves out a card that comes back to
	// it (catalog.Loops). Only between magpies; nil here.
	Via []string `json:"via,omitempty"`
	// LastServedAt is when the account, plan or key last answered a
	// request through this computer's gateway, nil when it hasn't in the
	// last 30 days (served.go); set by Quotas, never cached.
	LastServedAt *time.Time `json:"lastServedAt,omitempty"`
	// Alias is the account's name of the user's own (AccountNames), else
	// Seat; Seat is the name of the key plan this account's card stands
	// in for (seatCards, #1515): the same GLM seat added both as a key
	// and as a signed-in account. Both "" when none; set as cards are
	// handed out, never cached.
	Alias string `json:"alias,omitempty"`
	Seat  string `json:"seat,omitempty"`
	// Named is set when Alias is the user's own name (AccountNames), not
	// the plugin's name for the account (PluginUserOf, a masked phone) or
	// Seat: the GUI's Hide accounts keeps the user's own name in sight
	// and hides the others as accounts (#3656).
	Named bool `json:"named,omitempty"`
	// Key is, on the card of one of a provider's several keys, that key's
	// fingerprint (KeyID): User is the key's name or mask as the card was
	// read, and keeps it apart from the others, while the page names it
	// by the key's name now (KeyShownOf), a rename before the next read
	// too (quentin_hsu on X). "" on any other card.
	Key string `json:"key,omitempty"`
	// GatewayKey is set on the card of a gateway key a remote magpie gave
	// this computer (#1547, remote_key_limits.go): the limit that magpie
	// holds the key to, beside the windows that show it.
	GatewayKey *GatewayKeyLimit `json:"gatewayKey,omitempty"`
	// Routing is, on a card told another magpie (RemoteCardsPath), what
	// routing reads of each window that its json leaves out (Span, Model)
	// or an older magpie's did (Aside), in
	// the windows' order: that magpie weighs its Remote magpie by the card
	// (RemoteAllowance, #6708). Set only as cards are told; nil elsewhere.
	Routing []lastWindow `json:"routing,omitempty"`
	// ToldOutlasts says a card told another magpie carries its windows'
	// Outlasts values, even when one is zero. A card from a magpie too old
	// to tell them leaves this out: the receiver can't tell a zero from a
	// missing value, so it leaves the card out of routing instead of
	// treating all that is left as lost at the reset (#8352). Kept on a
	// card read from another magpie so one forwarded again claims no more
	// than its source told.
	ToldOutlasts bool `json:"toldOutlasts,omitempty"`
	// routable: a remote magpie's card whose windows have Routing laid
	// back on them (keepRemoteCards), so routing may go by them
	routable bool
	// In-process read order, separate from the vendor's ReadAt and never
	// persisted: restarting starts a new sequence.
	readSeq uint64
	// wideBalance marks a balance that is the account's, not the key's
	// own (balanceAccountWide)
	wideBalance bool
	// glmPlan marks a key's quota read from the GLM Coding Plan endpoint,
	// including custom providers. Only these can share ZCode's allowance.
	glmPlan bool
}

// fetchSubscriptionUsage asks every signed-in vendor at once.
func accountJSON(ctx context.Context, url, token string, headers map[string]string, dst any) error {
	res, err := accountGet(ctx, url, token, headers)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		e := &accountStatusError{status: res.StatusCode, body: b[:min(len(b), 4<<10)]}
		if secs, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && secs > 0 {
			e.retryAfter = time.Duration(secs) * time.Second
		}
		return e
	}
	return json.Unmarshal(b, dst)
}

type accountStatusError struct {
	status     int
	retryAfter time.Duration // what the vendor asked to wait, when it said
	body       []byte        // the start of what it answered (accountJSON)
}

func (e *accountStatusError) Error() string { return http.StatusText(e.status) }

// readNow stamps a reading just made, one that doesn't say when it was
// read itself, with the time.
func readNow(q SubscriptionQuota) SubscriptionQuota {
	if q.Error == "" && q.AsOf == nil && q.ReadAt == nil && (len(q.Windows) > 0 || q.Balance != "") {
		now := time.Now()
		q.ReadAt = &now
	}
	return q
}

func elapsed(ws []QuotaWindow, read, now time.Time) []QuotaWindow {
	out := make([]QuotaWindow, len(ws))
	for i, w := range ws {
		if w.ResetsAt != nil && !now.Before(*w.ResetsAt) {
			if read.IsZero() || w.ResetsAt.After(read) {
				at := *w.ResetsAt
				w.NotReadSince = &at
			}
			w.Used, w.ResetsAt = 0, nil
		}
		out[i] = w
	}
	return out
}

func compactNumber(n float64) string {
	if n == float64(int64(n)) {
		return fmt.Sprintf("%d", int64(n))
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", n), "0"), ".")
}

// Count is the window's own count as the GUI says it, beside its share:
// "355 / 500 credits" used, or what is left of it when left (#659); the
// vendor's Display when it doesn't count in amounts.
func (w QuotaWindow) Count(left bool) string {
	if w.Limit <= 0 {
		return w.Display
	}
	n := w.Amount
	if left {
		n = max(0, w.Limit-w.Amount)
	}
	return strings.TrimSpace(groupedNumber(n) + " / " + groupedNumber(w.Limit) + " " + w.Unit)
}

// groupedNumber is n with its thousands apart, "12,345.5", to two places.
func groupedNumber(n float64) string {
	s := compactNumber(math.Round(n*100) / 100)
	whole, frac, _ := strings.Cut(s, ".")
	neg := strings.HasPrefix(whole, "-")
	whole = strings.TrimPrefix(whole, "-")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if neg {
		whole = "-" + whole
	}
	if frac != "" {
		return whole + "." + frac
	}
	return whole
}

// OnSubscriptionUsage sets what is told when a refresh has landed, for what
// shows a stale copy meanwhile (the menu bar's text) to read the new one; nil
// tells nothing. It is held atomically: a refresh runs in the background and
// may be under way while it is set (#1023).
func OnSubscriptionUsage(f func()) {
	if f == nil {
		onSubscriptionUsage.Store(nil)
		return
	}
	onSubscriptionUsage.Store(&f)
}

var onSubscriptionUsage atomic.Pointer[func()]

// toldUsage tells OnSubscriptionUsage's hook that what Quotas answers has
// changed: a whole read landing, a card read again on its own, a Codex
// reset spent. The menu bar reads again then, not at its next tick
// minutes later, so it says what the panel does (#2357).
func toldUsage() {
	if f := onSubscriptionUsage.Load(); f != nil {
		(*f)()
	}
}
