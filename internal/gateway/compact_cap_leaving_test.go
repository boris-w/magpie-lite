package gateway

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// A request serve answers itself before routing it (an unknown model, a
// switched-off one, an account held at its cap...) has its row on the
// Routing page, as in the usage log, with the status and why. Before, it
// was in the usage log alone.
func TestTurnedAwayRequestHasARoute(t *testing.T) {
	s := New()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"nobody-serves-this","messages":[{"role":"user","content":"hi"}]}`))
	s.Handler().ServeHTTP(rec, req)
	if rec.Code < 400 {
		t.Fatalf("an unknown model answered %d %s", rec.Code, rec.Body.String())
	}
	s.trace.mu.Lock()
	defer s.trace.mu.Unlock()
	for _, r := range s.trace.routes {
		if r.Model == "nobody-serves-this" && r.Done && r.Status == rec.Code && r.Error != "" {
			return
		}
	}
	var got []string
	for _, r := range s.trace.routes {
		got = append(got, r.Model)
	}
	t.Fatalf("no finished row for the refused request (%d): %v", rec.Code, got)
}
