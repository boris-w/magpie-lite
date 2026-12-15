package gateway

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// postAs sends body to path with agent's own token, as the agent wired to
// magpie does.
func postFrom(t *testing.T, s *Server, agent, path, body string) Route {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+TokenFor(agent))
	if strings.HasSuffix(path, "/messages") {
		req.Header.Set("anthropic-version", "2023-06-01")
	}
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
	}
	return lastRoute(s)
}
