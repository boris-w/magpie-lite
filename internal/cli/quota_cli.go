package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/termsafe"
)

const quotaUsage = `usage: magpie quota [<provider>…] [--json]
       magpie quota alert [<percent>|off] [--balance <amount>|off]
       magpie quota history [<provider|account>…] [--days <n>] [--json]
       magpie quota refresh <provider> [<account>] [--json]

       Show balances and usage windows reported by configured API providers.`

// quotaCmd: magpie quota [<provider>…] [--json]
func quotaCmd(args []string) error {
	// what a reading here finds (a refresh, a reset spent) is told to the
	// magpie serving the gateway, where the account's rests are, before
	// the command ends (gateway.ToldPath)
	gateway.TellOwner()
	defer gateway.ToldOwner(10 * time.Second)
	if len(args) > 1 && args[1] == "alert" {
		return quotaAlertCmd(args[2:])
	}
	if len(args) > 1 && args[1] == "history" {
		return quotaHistoryCmd(args[2:])
	}
	if len(args) > 1 && args[1] == "refresh" {
		return quotaRefreshCmd(args[2:])
	}
	asJSON := false
	var only []string
	for _, a := range args[1:] {
		switch a {
		case "--json", "-j":
			asJSON = true
		case "help", "-h", "--help":
			fmt.Println(quotaUsage)
			return nil
		default:
			only = append(only, strings.ToLower(a))
		}
	}
	ctx, cancel := context.WithTimeout(provider.Asked(context.Background()), 15*time.Second)
	defer cancel()
	qs := []provider.Quota{}
	for _, q := range provider.QuotaReport(ctx, time.Now()) {
		if len(only) == 0 || quotaMatches(q, only) {
			qs = append(qs, q)
		}
	}
	qs, err := withUntold(qs, only)
	if err != nil {
		return err
	}
	if asJSON {
		b, _ := json.MarshalIndent(qs, "", "  ")
		fmt.Println(string(b))
		return nil
	}
	if len(qs) == 0 {
		if len(only) > 0 {
			return fmt.Errorf("no quota or key balance of %s", strings.Join(only, ", "))
		}
		fmt.Println(muted.Render("nothing to tell ·"), "configure a provider whose API reports a balance or usage window")
		return nil
	}
	printQuotas(qs)
	return nil
}

// printQuotas is magpie quota's table: a line for each card.
func printQuotas(qs []provider.Quota) {
	width := 0
	for _, q := range qs {
		width = max(width, len([]rune(quotaTitle(q))))
	}
	now := time.Now() // one instant for every window's reset time
	for _, q := range qs {
		line := fmt.Sprintf("%-*s  %s", width, quotaTitle(q), muted.Render(fmt.Sprintf("%-12s", q.Kind)))
		for _, w := range q.Windows {
			line += "  " + quotaCell(w, now)
		}
		if q.Balance != "" {
			line += "  " + bold.Render(q.Balance) + muted.Render(" left")
			if len(q.BalanceSplit) > 0 {
				// what it is made of: DeepSeek's granted credit apart
				line += muted.Render(" (" + provider.SplitWords(q.BalanceSplit) + ")")
			}
		}
		if q.Error != "" {
			line += "  " + muted.Render(termsafe.Text(q.Error))
		}
		line += quotaReadingCell(q.AsOf, q.ReadAt, q.Windows)
		// a vendor's or plugin's words (a plan, a window's name or text,
		// a balance) can't drive the terminal; magpie's colours stay
		fmt.Println(termsafe.Frame(line))
	}
	fmt.Println(faint.Render("  % is how much of a window is used · ↻ when it starts again · --json for scripts, or GET /v1/magpie/quotas on the gateway"))
}

// quotaAlertCmd: magpie quota alert [<percent>|off] [--balance <amount>|off]
// — the usage alerts Settings sets (#368), the notifications the app shows.
func quotaAlertCmd(args []string) error {
	s := settings.Load()
	changed := false
	for i := 0; i < len(args); i++ {
		a := strings.ToLower(strings.TrimSpace(args[i]))
		switch {
		case a == "help" || a == "-h" || a == "--help":
			fmt.Println(quotaUsage)
			return nil
		case a == "--balance" || strings.HasPrefix(a, "--balance="):
			v, ok := strings.CutPrefix(a, "--balance=")
			if !ok {
				if i+1 >= len(args) {
					return fmt.Errorf("--balance needs an amount, or off")
				}
				i++
				v = strings.ToLower(strings.TrimSpace(args[i]))
			}
			if v == "off" {
				s.BalanceAlert = 0
			} else {
				n, err := strconv.ParseFloat(v, 64)
				if err != nil || n <= 0 {
					return fmt.Errorf("a balance alert is at an amount over 0, or off, not %q", v)
				}
				s.BalanceAlert = n
			}
			changed = true
		case a == "off":
			s.UsageAlert = 0
			changed = true
		default:
			n, err := strconv.Atoi(strings.TrimSuffix(a, "%"))
			if err != nil || n < 1 || n > 100 {
				return fmt.Errorf("a usage alert is at a percentage from 1 to 100, or off, not %q", args[i])
			}
			s.UsageAlert = n
			changed = true
		}
	}
	if changed {
		if err := settings.Save(s); err != nil {
			return err
		}
		fmt.Print(green.Render("✓") + " ")
	}
	if s.UsageAlert > 0 {
		fmt.Printf("notifies when a window reaches %d%% used, once each time it runs", s.UsageAlert)
	} else {
		fmt.Print("no usage alert")
	}
	if s.BalanceAlert > 0 {
		fmt.Printf("; and when a balance falls to %s or under, once until topped up\n", strconv.FormatFloat(s.BalanceAlert, 'f', -1, 64))
	} else {
		fmt.Println("; no balance alert")
	}
	if s.UsageAlert > 0 || s.BalanceAlert > 0 {
		fmt.Println(muted.Render("  the notifications come from the magpie app, while it runs"))
	}
	return nil
}

// quotaTitle is a quota's line head: its provider, plan and account.
func quotaTitle(q provider.Quota) string {
	t := q.Provider
	if q.Plan != "" {
		t += " · " + q.Plan
	}
	if s := provider.PlanTerm(q.Until, q.Renew); s != "" {
		t += " · " + s
	}
	switch {
	case q.Alias != "" && q.User != "":
		t += " · " + q.Alias + " (" + q.User + ")"
	case q.Alias != "":
		t += " · " + q.Alias
	case q.User != "":
		t += " · " + q.User
	}
	return t
}

func quotaMatches(q provider.Quota, only []string) bool {
	for _, o := range only {
		if strings.EqualFold(q.Provider, o) || strings.EqualFold(q.Name, o) || strings.EqualFold(q.Kind, o) || (q.Alias != "" && strings.EqualFold(q.Alias, o)) {
			return true
		}
		// a remote magpie's card: by the remote ("office", or its name)
		// or by the provider there ("codex" is office/codex too)
		if rid, there, ok := strings.Cut(q.Provider, "/"); ok && q.From != "" &&
			(strings.EqualFold(rid, o) || strings.EqualFold(q.From, o) || strings.EqualFold(there, o)) {
			return true
		}
	}
	return false
}

// withUntold adds a line for each provider named that told nothing, saying
// why, rather than leaving it out as if it weren't there; a name that is no
// provider at all is an error.
func withUntold(qs []provider.Quota, only []string) ([]provider.Quota, error) {
	for _, o := range only {
		if o == "subscription" || o == "plan" || o == "balance" || slices.ContainsFunc(qs, func(q provider.Quota) bool { return quotaMatches(q, []string{o}) }) {
			continue
		}
		p, err := provider.Find(o)
		if err != nil {
			return nil, err
		}
		qs = append(qs, untold(*p))
	}
	return qs, nil
}

// untold is the card of p, named to `magpie quota`, that no reading gave.
// A subscription's account (p.Account) has nothing read of it yet, which
// is never a key with no balance endpoint: agy-cli's card, gone while its
// read was still under way, was called "kind: balance" (#9061).
func untold(p provider.Provider) provider.Quota {

	return provider.Quota{Provider: p.ID, Name: p.Name, Kind: "balance", Windows: []provider.QuotaSpan{},
		Error: "not configured · no balance endpoint known for it; set Balance URL and Balance field in its editor"}
}

// quotaHistoryCmd: magpie quota history [<provider|account>…] [--days <n>] [--json]
func quotaHistoryCmd(args []string) error {
	asJSON, days, daysSeen := false, "", false
	var only []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--json" || a == "-j":
			asJSON = true
		case a == "--days" && i+1 < len(args):
			i++
			days, daysSeen = args[i], true
		case strings.HasPrefix(a, "--days="):
			days, daysSeen = strings.TrimPrefix(a, "--days="), true
		case a == "help" || a == "-h" || a == "--help":
			fmt.Println(quotaUsage)
			return nil
		case strings.HasPrefix(a, "-"):
			return fmt.Errorf("unknown flag %s\n%s", a, quotaUsage)
		default:
			only = append(only, strings.ToLower(a))
		}
	}
	// an empty --days= is a mistake, not the default window (#10030)
	if daysSeen {
		if n, err := strconv.ParseFloat(days, 64); err != nil || n <= 0 {
			return fmt.Errorf("--days takes a number of days, such as 1 or 7, not %q", days)
		}
	}
	now := time.Now()
	hs := []provider.QuotaHistory{}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	all := provider.QuotaHistories(provider.QuotaHistorySince(days, now), "", "")
	// and each remote magpie's, as it keeps them (office/codex)
	all = append(all, provider.RemoteQuotaHistories(ctx, days)...)
	for _, h := range all {
		rid, there, _ := strings.Cut(h.Provider, "/")
		if len(only) == 0 || slices.ContainsFunc(only, func(o string) bool {
			return o == h.Provider || o == h.User || o == h.Provider+"/"+h.User || there != "" && (o == rid || o == there || o == there+"/"+h.User)
		}) {
			hs = append(hs, h)
		}
	}
	if asJSON {
		b, _ := json.MarshalIndent(hs, "", "  ")
		fmt.Println(string(b))
		return nil
	}
	if len(hs) == 0 {
		if len(only) > 0 {
			return fmt.Errorf("no readings kept of %s", strings.Join(only, ", "))
		}
		fmt.Println(muted.Render("nothing kept yet ·"), "a subscription's or plan's windows are kept here as magpie reads them")
		return nil
	}
	for _, h := range hs {
		title := h.Provider
		if h.User != "" {
			title += " · " + shownAccount(h.Provider, h.User)
		}
		fmt.Println(bold.Render(title))
		for _, l := range h.Lines {
			fmt.Println("  " + l.Name + "  " + quotaPointsCell(l.Points, 8))
		}
	}
	fmt.Println(faint.Render("  % is how much was left · ↻ a new run of the window · --json for every reading, or GET /v1/magpie/quotas/history on the gateway"))
	return nil
}

// quotaPointsCell is a window's last n readings, oldest first: "Oct 4
// 09:12 80% · 10:40 61% · ↻ 14:02 100%", a day only where it changes.
func quotaPointsCell(pts []provider.QuotaPoint, n int) string {
	if len(pts) > n {
		pts = pts[len(pts)-n:]
	}
	cells := []string{}
	day := ""
	for i, p := range pts {
		at := p.At.Local()
		cell := ""
		if i > 0 && quotaNewRun(pts[i-1], p) {
			cell = "↻ "
		}
		if d := at.Format("Jan 2"); d != day {
			day = d
			cell += muted.Render(d+" ") + at.Format("15:04")
		} else {
			cell += at.Format("15:04")
		}
		cells = append(cells, cell+" "+bold.Render(strconv.FormatFloat(p.Left, 'f', -1, 64)+"%"))
	}
	return strings.Join(cells, muted.Render(" · "))
}

// quotaNewRun is whether b is in a run of its window after a's: it resets
// at another time, or has more left with no reset to go by.
func quotaNewRun(a, b provider.QuotaPoint) bool {
	if a.ResetsAt != nil && b.ResetsAt != nil {
		d := b.ResetsAt.Sub(*a.ResetsAt)
		return d > 10*time.Minute || d < -10*time.Minute
	}
	return b.Left > a.Left+5
}
