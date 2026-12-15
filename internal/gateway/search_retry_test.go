package gateway

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// #10225: non-key-refusal search HTTP failures keep their status in usage logs,
// and transient upstream errors (5xx, "temporarily unavailable") retry briefly
// before failing without resting the key/account.
func TestSearchAPIKeysRetriesTransientAndLogsStatus(t *testing.T) {
	fresh(t)
	oldWait := searchRetryWait
	searchRetryWait = 0
	t.Cleanup(func() { searchRetryWait = oldWait })

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if n <= 2 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":"Web search is temporarily unavailable. Please try again in a few moments."}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"title":"Go","url":"https://go.dev","content":"go lang"}]}`))
	}))
	t.Cleanup(srv.Close)

	s := New()
	a := provider.SearchAPI{Vendor: "tavily", Key: "tvly-key", URL: srv.URL}
	pages, err := s.askSearchAPIKeys(context.Background(), a, "golang")
	if err != nil {
		t.Fatalf("transient 503 failed instead of recovering on retry: %v", err)
	}
	if len(pages) != 1 || pages[0].URL != "https://go.dev" {
		t.Fatalf("unexpected pages: %+v", pages)
	}
	if got := hits.Load(); got != 3 {
		t.Fatalf("hits=%d, want 3 (2 transient 503 + 1 success)", got)
	}
	// Key must not be rested after transient 503.
	if r, ok := searchKeyRest("tavily", "tvly-key", time.Now()); ok {
		t.Fatalf("transient 503 rested key: %+v", r)
	}
	rows, _ := searchRows(t)
	var n503, n200 int
	for _, row := range rows {
		if row.Status == http.StatusServiceUnavailable {
			n503++
		}
		if row.Status == http.StatusOK {
			n200++
		}
	}
	if n503 != 2 || n200 != 1 {
		t.Fatalf("logged statuses: 503=%d 200=%d (rows=%+v), want 503=2 200=1", n503, n200, rows)
	}
}

func TestSearchAPIKeysDoesNotRetryPermanent400AndLogsStatus(t *testing.T) {
	fresh(t)
	oldWait := searchRetryWait
	searchRetryWait = 0
	t.Cleanup(func() { searchRetryWait = oldWait })

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid query parameter"}`))
	}))
	t.Cleanup(srv.Close)

	s := New()
	a := provider.SearchAPI{Vendor: "tavily", Key: "tvly-key", URL: srv.URL}
	if _, err := s.askSearchAPIKeys(context.Background(), a, "bad"); err == nil {
		t.Fatal("expected 400 error")
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("permanent 400 tried %d times, want 1", got)
	}
	rows, _ := searchRows(t)
	if len(rows) != 1 || rows[0].Status != http.StatusBadRequest {
		t.Fatalf("logged rows=%+v, want 1 row with status 400", rows)
	}
}
