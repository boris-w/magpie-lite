package gateway

import (
	"testing"
)

// Only an overload is said as one: another failure told in a stream
// keeps server_error, which Codex retries.
func TestStreamErrorOverloadOnly(t *testing.T) {
	for _, c := range []struct {
		status int
		msg    string
		want   bool
	}{
		{529, "busy", true},
		{503, "Our servers are currently overloaded.", true},
		{503, "Service Unavailable", false},
		{502, "upstream connect error", false},
		{429, "overloaded with requests", false},
		{400, "overloaded", false},
	} {
		if got := saidOverloaded(c.status, c.msg); got != c.want {
			t.Errorf("%d %q: %v, want %v", c.status, c.msg, got, c.want)
		}
	}
}
