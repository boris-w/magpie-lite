package gateway

import (
	"net/http/httptest"
	"testing"
)

// The requests in flight (/v1/magpie/concurrency) name another magpie's
// request by its agent too: they are counted before withCaller runs.
func TestRemoteMagpieActiveNamesTheAgent(t *testing.T) {
	s := New()
	req := httptest.NewRequest("POST", "/v1/chat/completions", nil)
	req.Header.Set("User-Agent", "magpie/0.1.0")
	req.Header.Set(AgentHeader, "pi")
	_, done := s.active.add(req)
	defer done()
	if as := s.Active(); len(as) != 1 || as[0].Agent != "pi" {
		t.Errorf("in flight: %+v, want pi's", as)
	}
}
