package gui

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/yetone/magpie/internal/agent"
	"github.com/yetone/magpie/internal/clientapp"
	"github.com/yetone/magpie/internal/edit"
	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/usage"
	"github.com/yetone/magpie/internal/usageapi"
)

var (
	usageState   = usageapi.PageIn
	ledgerPage   = usageapi.LedgerPage
	periodOf     = usageapi.PeriodOf
	ledgerFilter = usageapi.FilterIn
)

func init() {
	usageapi.Clients = func() []usageapi.Client {
		var out []usageapi.Client
		for _, a := range slices.Concat(agent.Looks(), namedClients()) {
			out = append(out, usageapi.Client{ID: a.ID, Name: a.Name, Icon: a.Icon})
		}
		return out
	}
}

// namedClients are the clients the user named from a request's details
// (settings.ClientLooks), and the apps found holding a caller's
// connection (clientapp.Found), as agent looks: a client magpie knows as
// an agent is left out, so its own name stands. What the user gave wins,
// name and icon each: a found app's name or icon is the client's only
// where the user gave none. One with no icon at all is drawn by the
// generic one.
func namedClients() []agent.Look {
	m := settings.ClientLooksNow()
	found := clientapp.Found()
	if len(m) == 0 && len(found) == 0 {
		return nil
	}
	looks := make(map[string]settings.ClientLook, len(m)+len(found))
	for id, f := range found {
		looks[id] = settings.ClientLook{Name: f.Name, Icon: f.Icon}
	}
	for id, l := range m {
		f := looks[id]
		if l.Name == "" {
			l.Name = f.Name
		}
		if l.Icon == "" {
			l.Icon = f.Icon
		}
		looks[id] = l
	}
	out := make([]agent.Look, 0, len(looks))
	for id, l := range looks {
		if usage.IsAgent(id) || usage.IsAgent(strings.ToLower(id)) || l.Name == "" {
			continue
		}
		if l.Icon == "" {
			l.Icon = "generic"
		}
		out = append(out, agent.Look{ID: id, Name: l.Name, Shared: l.Name, Icon: l.Icon})
	}
	slices.SortFunc(out, func(a, b agent.Look) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// csvStamp names the selected day, or, when no day is selected, the period
// and the day of now, the moment its rows were read at.
func csvStamp(p usage.Period, day string, now time.Time) string {
	if _, err := time.Parse(time.DateOnly, day); err == nil {
		return "magpie-requests-day-" + day
	}
	if p.IsRange() { // the days picked, which already say when
		// a minute an end names ("T09:30") without the colon Windows
		// doesn't take in a file name
		return "magpie-requests-" + strings.ReplaceAll(strings.Replace(string(p), "..", "-to-", 1), ":", "")
	}
	// a rolling window ("last:24h0m0s") without the colon, which Windows
	// doesn't take in a file name (#2075)
	return "magpie-requests-" + strings.ReplaceAll(string(p), ":", "-") + "-" + now.Format(time.DateOnly)
}

// usageUnread answers a page of usage that wasn't worked out, and says
// whether it was one: a reader gone is answered nothing, and one past
// those waiting their turn (usage.ErrQueryBusy) is told to ask again.
func usageUnread(rw http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, usage.ErrQueryBusy) {
		rw.Header().Set("Retry-After", "1")
		http.Error(rw, err.Error(), http.StatusServiceUnavailable)
	}
	return true
}

func usageRoutes(mux *http.ServeMux, w Windows) {
	mux.HandleFunc("GET /api/usage", func(rw http.ResponseWriter, r *http.Request) {
		// the days and hours of the reader's zone, which the page names
		writeJSON(rw, usageState(periodOf(r.URL.Query().Get("period")), usageapi.ZoneOf(r)))
	})
	// the providers a deleted one's calls can be merged into: those there
	// are now and shown, by name
	mux.HandleFunc("GET /api/usage/deleted/into", func(rw http.ResponseWriter, r *http.Request) {
		type target struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Icon string `json:"icon"`
		}
		out := []target{}
		for _, p := range provider.All() {
			if p.Hidden {
				continue
			}
			name, icon := p.Name, p.Icon
			if name == "" {
				n, i := provider.KnownFace(p.ID)
				name = n
				if icon == "" {
					icon = i
				}
			}
			if name == "" {
				name = p.ID
			}
			out = append(out, target{p.ID, name, icon})
		}
		writeJSON(rw, out)
	})
	// a clear of usage from the Usage page (CrazyMouse_TT on X): the calls up to
	// now of one provider's model, or of everything with both "", stop
	// being counted on the usage pages. usage.jsonl keeps them, and a key's
	// spending limit and the allowances still count them
	// (settings.UsageCleared).
	mux.HandleFunc("POST /api/usage/clear", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Provider, Model string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := settings.ClearUsage(in.Provider, in.Model, usage.Clock()); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]bool{"ok": true})
	})
	// a deleted provider's calls, as the Usage page lists them under id:
	// merged into a provider there is now (Into, "" to part them again)
	// or shown by a name of the user's (Name, "" for its own); one not
	// sent stays as it is (CyberCaius on Discord)
	mux.HandleFunc("POST /api/usage/deleted", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			ID   string
			Into *string
			Name *string
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if in.Into != nil {
			if err := provider.MergeDeleted(in.ID, *in.Into); err != nil {
				fail(rw, err)
				return
			}
		}
		if in.Name != nil {
			if err := provider.NameDeleted(in.ID, *in.Name); err != nil {
				fail(rw, err)
				return
			}
		}
		writeJSON(rw, map[string]bool{"ok": true})
	})
	// the ledger: the period's calls, newest first, a page at a time
	mux.HandleFunc("GET /api/usage/requests", func(rw http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		offset, _ := strconv.Atoi(q.Get("offset"))
		limit, _ := strconv.Atoi(q.Get("limit"))
		l, err := usageapi.LedgerPageContext(r.Context(), periodOf(q.Get("period")), ledgerFilter(r), offset, limit)
		if usageUnread(rw, err) {
			return
		}
		writeJSON(rw, l)
	})
	// the MCP tool calls magpie saw over a period (24h, 7d, 30d), by server
	// and tool: the Library's MCP page counts each server's from it, and
	// its activity view draws it
	mux.HandleFunc("GET /api/usage/mcp", func(rw http.ResponseWriter, r *http.Request) {
		writeJSON(rw, usage.MCPActivityOf(r.URL.Query().Get("period"), time.Now()))
	})
	// the gateway's bytes up and down so far and its requests in flight,
	// which the Requests read a moment apart for how fast its traffic flows
	// now; {} when another magpie serves the gateway
	mux.HandleFunc("GET /api/usage/traffic", func(rw http.ResponseWriter, r *http.Request) {
		writeJSON(rw, trafficNow())
	})
	// the heatmap (#1369): the last 53 weeks a day each, of the requests the
	// page's filters keep, read from the same index as the page, coalesced
	// and kept briefly while the log is actively written (#10229)
	mux.HandleFunc("GET /api/usage/heatmap", func(rw http.ResponseWriter, r *http.Request) {
		h, err := usageapi.HeatmapContext(r.Context(), ledgerFilter(r))
		if usageUnread(rw, err) {
			return
		}
		writeJSON(rw, h)
	})
	// what was said in one request, read from the agent's session file when the
	// row is opened, between two times (the call's own, or a gateway request's
	// span): magpie keeps no copy
	// the same CSV to a browser (magpie web), which saves it itself
	mux.HandleFunc("GET /api/usage/requests.csv", func(rw http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		p := periodOf(q.Get("period"))
		// one moment for the rows and the day in the file's name, the
		// reader's day
		f := ledgerFilter(r)
		now := usage.Clock().In(f.Zone)
		rows := usage.LedgerOfAt(p, f, now).Rows
		rw.Header().Set("Content-Type", "text/csv; charset=utf-8")
		rw.Header().Set("Content-Disposition", `attachment; filename="`+csvStamp(p, q.Get("day"), now)+`.csv"`)
		usage.WriteCSV(rw, rows)
	})
	// the rows the ledger shows, all its pages, as a CSV in Downloads
	mux.HandleFunc("POST /api/usage/requests/export", func(rw http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		p := periodOf(q.Get("period"))
		f := ledgerFilter(r)
		now := usage.Clock().In(f.Zone)
		rows := usage.LedgerOfAt(p, f, now).Rows
		var b bytes.Buffer
		if err := usage.WriteCSV(&b, rows); err != nil {
			fail(rw, err)
			return
		}
		dir := downloads()
		stamp := csvStamp(p, q.Get("day"), now)
		name := filepath.Join(dir, stamp+".csv")
		for i := 2; ; i++ { // never over an earlier one
			if _, err := os.Stat(name); err != nil {
				break
			}
			name = filepath.Join(dir, fmt.Sprintf("%s-%d.csv", stamp, i))
		}
		if err := edit.WriteAtomic(name, b.Bytes()); err != nil {
			fail(rw, err)
			return
		}
		_ = w.OpenFolder(dir) // saved either way; the path is in the answer
		writeJSON(rw, map[string]any{"path": tilde(name), "rows": len(rows)})
	})
	// The subscriptions' quotas, the plans' bought with a key, and the
	// keys' balances come from the
	// vendors, which can be slow or unreachable, so the page asks for them
	// apart from the local log.
	// ?asked=1 is the user opening or refreshing the page: Claude Code's
	// own /usage is run at once (provider.AskClaudeUsage).
	// Only then are they read while the user has allowances read only
	// when asked (#1518).
	// &all=1 is the user's Refresh of every allowance by hand (the tray
	// panel's, the Usage page's, routing's): each saved Claude account's
	// /usage is run too, as its card's refresh runs it (#5380); opening
	// the page asks without it.
	// &open=1 is the tray panel's Allowances opened: with the background
	// refresh on (provider.QuotaEvery), what it read last comes back at
	// once, and no vendor is asked (Axel Burks on Discord).
	mux.HandleFunc("GET /api/usage/quotas", func(rw http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if q := r.URL.Query(); q.Get("open") != "" && provider.QuotaEvery() > 0 {
			ctx = provider.KeptOnly(ctx)
		} else if q.Get("asked") != "" {
			ctx = provider.Asked(ctx)
		}
		ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
		defer cancel()
		qs := provider.InProviderOrder(provider.Quotas(ctx))
		// and what each window holds whole, by what magpie routed in it
		qs = usage.WithWindowHolds(qs, usage.Clock())
		// and when each began, for its Pace number (fflake33)
		qs = provider.WithWindowStarts(qs, usage.Clock())
		// and how long each runs, for the table's columns (LotusDecoder on X)
		qs = provider.WithWindowPeriods(qs)
		// and which an account can't spend for another window used up,
		// for the accounts' sum (#4791)
		qs = provider.WithHeldWindows(qs, usage.Clock())
		// and which count only models the account was set not to serve,
		// for the Overview and the tray panel to leave out (Axel Burks on
		// Discord)
		qs = provider.WithModelsOff(qs)
		// and which models each of the rest counts, when not every one,
		// for a Routing seat to show only its model's (chen on Discord)
		qs = provider.WithModelScope(qs)
		// and which of the rest the menu bar can show, by kind, for
		// Settings to pick among (settings.TrayWindows)
		qs = withTrayKinds(qs)
		writeJSON(rw, qs)
	})
	// One card read again, from its refresh button (#840): ?provider= and,
	// of a card with several accounts, &user=; the others are left as they
	// were read. The answer is every card, as GET's.
	mux.HandleFunc("POST /api/usage/quotas/refresh", func(rw http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("provider")
		if id == "" {
			http.Error(rw, "provider is required", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		provider.RefreshUsage(ctx, id, r.URL.Query().Get("user"))
		qs := provider.InProviderOrder(provider.Quotas(ctx))
		qs = usage.WithWindowHolds(qs, usage.Clock())
		qs = provider.WithWindowStarts(qs, usage.Clock())
		qs = provider.WithWindowPeriods(qs)
		qs = provider.WithHeldWindows(qs, usage.Clock())
		writeJSON(rw, withTrayKinds(provider.WithModelScope(provider.WithModelsOff(qs))))
	})

	// what was left of each window over time, for the quota cards' curves
	// (#651); ?days= back
	mux.HandleFunc("GET /api/usage/quotas/history", func(rw http.ResponseWriter, r *http.Request) {
		days := r.URL.Query().Get("days")
		since := provider.QuotaHistorySince(days, time.Now())
		// with why a stretch has no readings, where this computer knows
		hs := provider.WithQuotaMisses(provider.QuotaHistories(since, "", ""), since)
		// and a remote magpie's, for its cards (office/codex)
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		writeJSON(rw, append(hs, provider.RemoteQuotaHistories(ctx, days)...))
	})
	// Historical whole-window estimates come only from this computer's
	// readings and ledger. Selecting a cycle never asks a vendor.
	mux.HandleFunc("GET /api/usage/quotas/history/holds", func(rw http.ResponseWriter, r *http.Request) {
		args := r.URL.Query()
		from, e1 := time.Parse(time.RFC3339Nano, args.Get("from"))
		to, e2 := time.Parse(time.RFC3339Nano, args.Get("to"))
		now := usage.Clock()
		if e1 != nil || e2 != nil || !from.Before(to) || to.After(now) || args.Get("provider") == "" || args.Get("user") == "" {
			http.Error(rw, "provider, user and a completed time range are required", http.StatusBadRequest)
			return
		}
		hist := provider.QuotaHistories(now.Add(-45*24*time.Hour), args.Get("provider"), args.Get("user"))
		writeJSON(rw, usage.HistoricalWindowHolds(provider.CachedCards(now), hist, from, to))
	})

	return

}

// trafficJSON is the gateway's bytes so far (gateway.Traffic) with its
// requests in flight; all left out when this process serves no gateway.
type trafficJSON struct {
	*gateway.Traffic
	Requests *int `json:"requests,omitempty"`
}

// trafficNow is what /api/usage/traffic answers.
func trafficNow() trafficJSON {
	gw := served.Load()
	if gw == nil {
		return trafficJSON{}
	}
	t, n := gw.Traffic(), gw.Busy().Requests
	return trafficJSON{Traffic: &t, Requests: &n}
}
