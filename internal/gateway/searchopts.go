package gateway

import (
	"context"
	"strings"
)

// searchScope is what a web_search call narrows its search by, beyond the
// query: the pages' sites, how recent they are, and images instead of pages.
// The ChatGPT backend's search takes these as its own fields (codex-rs
// codex-api search.rs: a query's domains and recency, image_query,
// settings.filters, settings.search_context_size); any other searcher is
// given the sites as search operators in the query, and ignores the rest.
type searchScope struct {
	Allowed, Blocked []string
	RecencyDays      int
	Images           bool
	Size             string // "low", "medium" or "high"
	Original         string // the query before the operators were added
}

type searchScopeKey struct{}

func scopeOf(ctx context.Context) *searchScope {
	s, _ := ctx.Value(searchScopeKey{}).(*searchScope)
	return s
}

// searchScoped is the query a searcher that has no such fields is asked,
// the sites as operators, and ctx holding the scope for the one that has.
func searchScoped(ctx context.Context, query string) (context.Context, string) {
	sc := scopeOf(ctx)
	if sc == nil {
		return ctx, query
	}
	sc.Original = query
	var b strings.Builder
	b.WriteString(query)
	if len(sc.Allowed) > 0 {
		b.WriteString(" (")
		for i, d := range sc.Allowed {
			if i > 0 {
				b.WriteString(" OR ")
			}
			b.WriteString("site:" + d)
		}
		b.WriteString(")")
	}
	for _, d := range sc.Blocked {
		b.WriteString(" -site:" + d)
	}
	return ctx, b.String()
}
