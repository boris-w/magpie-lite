package gui

import (
	"encoding/json"
	"github.com/yetone/magpie/internal/provider"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestQuotaHistoryHoldsRequiresCompletedRange(t *testing.T) {
	sandboxHome(t)
	now := holdUsageClock(t, time.Date(2026, 10, 14, 12, 0, 0, 0, time.UTC))
	mux := http.NewServeMux()
	usageRoutes(mux, folderOnly{})
	base := "/api/usage/quotas/history/holds?provider=codex&user=sample%40example.com"
	for _, query := range []string{"", "&from=bad&to=bad", "&from=2026-10-08T00:00:00Z&to=2026-10-07T00:00:00Z", "&from=2026-10-08T00:00:00Z&to=2026-10-15T00:00:00Z"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", base+query, nil))
		if w.Code != http.StatusBadRequest {
			t.Errorf("invalid range %q: %d %s", query, w.Code, w.Body)
		}
	}
	w := httptest.NewRecorder()
	path := base + "&from=" + now.Add(-7*24*time.Hour).Format(time.RFC3339) + "&to=" + now.Add(-time.Hour).Format(time.RFC3339)
	mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	var cards []provider.SubscriptionQuota
	if err := json.Unmarshal(w.Body.Bytes(), &cards); w.Code != 200 || err != nil || len(cards) != 0 {
		t.Fatalf("unknown history: %d %s (%v)", w.Code, w.Body, err)
	}
}
