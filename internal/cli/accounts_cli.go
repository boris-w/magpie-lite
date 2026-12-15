package cli

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/yetone/magpie/internal/proc"
	"github.com/yetone/magpie/internal/provider"
)

type quotaSpan = provider.QuotaSpan

// quotaCell is one window in a line as of now: "5h 42% ↻2h13m 14:13".
func quotaCell(w quotaSpan, now time.Time) string {
	name := strings.NewReplacer(" hours", "h", " hour", "h", " days", "d", " day", "d", " · ", " ").Replace(w.Name)
	if w.Unlimited {
		// no cap is not 0% of one: a remote magpie's gateway key held to
		// no limit (#1547) read "Limit 0%"
		return name + " unlimited"
	}
	if w.NotReadSince != nil {
		// started again since the reading kept for it: unknown, not 0%
		// (plugins#1923)
		return name + " " + muted.Render("reset "+w.NotReadSince.Local().Format("Jan 2 15:04")+", not read since")
	}
	cell := fmt.Sprintf("%s %.0f%%", name, w.Used)
	if w.Balance != nil {
		// a wallet tells what is left, never a share (#3950)
		cell = name + " " + provider.WalletText(*w.Balance, w.Unit, w.BalanceText)
	} else if w.Text {
		// a row of text alone has no share to tell
		cell = name + " " + w.Display
	} else if c := (provider.QuotaWindow{Display: w.Display, Amount: w.Amount, Limit: w.Limit, Unit: w.Unit}).Count(false); c != "" {
		// the window's own count, as the card says it: a ChatGPT seat's
		// spend limit "12.34 / 100 USD" (#8431)
		cell += " (" + c + ")"
	}
	if w.ResetsAt != nil {
		if !w.ResetsAt.After(now) {
			cell += muted.Render(" · reset time passed " + w.ResetsAt.Local().Format("Jan 2 15:04"))
		} else {
			cell += muted.Render(" ↻" + untilShort(w.ResetsAt.Sub(now)) + " " + provider.ResetClock(*w.ResetsAt, now))
		}
	}
	return cell
}

// quotaReadingCell says when a line was read: "as of … (cached)" for a
// reading kept in place of one that failed, "read 12m ago" for one a
// cache handed back (a Claude account's waits for Claude Code to tell it
// again), nothing for one just read.
func quotaReadingCell(at, readAt *time.Time, ws []quotaSpan) string {
	if at == nil {
		if readAt != nil && time.Since(*readAt) >= 2*time.Minute {
			return "  " + muted.Render("read "+ago(*readAt))
		}
		return ""
	}
	cell := "  " + muted.Render("as of "+at.Local().Format("Jan 2 15:04")+" (cached)")
	if slices.ContainsFunc(ws, func(w quotaSpan) bool {
		return w.NotReadSince != nil || w.ResetsAt != nil && !w.ResetsAt.After(time.Now())
	}) {
		cell += muted.Render(" · expired window; current allowance unknown")
	}
	return cell
}

// untilShort is a time left as "45m", "2h13m" or "3d4h".
func untilShort(d time.Duration) string {
	switch {
	case d <= 0:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh%dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd%dh", int(d.Hours())/24, int(d.Hours())%24)
}

// openInBrowser opens url in the user's browser. It is a variable so the
// tests can have it go nowhere without starting a program (noBrowser).
var openInBrowser = openURLInBrowser

func openURLInBrowser(url string) {
	// the link is printed beside it, to open by hand when this fails (#2043)
	if err := proc.OpenBrowser(url); err != nil {
		fmt.Fprintln(os.Stderr, "magpie couldn't open the browser:", err)
	}
}

// shownAccount is the account user of id (an agent's or a provider's) as
// a message names it: by the name the user gave it, the account itself
// beside it, as a command takes either ("work (a@b.com)"); user alone
// when it has none (quentin_hsu on X).
func shownAccount(id, user string) string {
	if n := provider.AccountLabelOf(id, user); n != "" && n != user {
		return n + " (" + user + ")"
	}
	return user
}
