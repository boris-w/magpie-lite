package gateway

import (
	"testing"
)

// The enum predicate on its own: the backend's own names are out, the
// enum's are in, and a frame that names no event (a comment) is not an
// event and goes.
func TestResponsesEnumAllowed(t *testing.T) {
	for _, c := range []struct {
		ev   string
		want bool
	}{
		{"event: codex.rate_limits\ndata: {\"type\":\"codex.rate_limits\"}\n\n", false},
		{"event: response.metadata\ndata: {\"type\":\"response.metadata\"}\n\n", false},
		{"event: keepalive\ndata: {\"type\":\"keepalive\"}\n\n", false},
		// no event line: the data's type decides
		{"data: {\"type\":\"keepalive\"}\n\n", false},
		{"data: {\"type\":\"codex.response.metadata\"}\n\n", false},
		{"event: response.created\ndata: {\"type\":\"response.created\"}\n\n", true},
		{"event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\"}\n\n", true},
		{"data: {\"type\":\"response.completed\"}\n\n", true},
		{"event: error\ndata: {\"type\":\"error\"}\n\n", true},
		// a comment, not an event
		{": keepalive\n\n", true},
	} {
		if got := responsesEnumAllowed([]byte(c.ev)); got != c.want {
			t.Errorf("%q: allowed=%v, want %v", c.ev, got, c.want)
		}
	}
}
