package gateway

import (
	"testing"
)

// The TTL a Messages request asks for is its longest mark's, wherever it
// is: Claude Code marks its system blocks and its last message (Linka).
// bare: the five minutes come only from marks naming no ttl (#8260).
func TestAskedCacheTTL(t *testing.T) {
	for _, c := range []struct {
		body, want string
		bare       bool
	}{
		{`{"model":"m","messages":[{"role":"user","content":"hi"}]}`, "", false},
		{`{"model":"m","system":"rules","messages":[{"role":"user","content":"cache_control"}]}`, "", false},
		{`{"model":"m","system":[{"type":"text","text":"x-anthropic-billing-header: cc_version=2.1.319"},{"type":"text","text":"You are Claude Code.","cache_control":{"type":"ephemeral"}}],"messages":[{"role":"user","content":[{"type":"text","text":"hi","cache_control":{"type":"ephemeral"}}]}]}`, "5m", true},
		{`{"model":"m","system":[{"type":"text","text":"You are Claude Code.","cache_control":{"type":"ephemeral","ttl":"1h"}}],"messages":[{"role":"user","content":[{"type":"text","text":"hi","cache_control":{"type":"ephemeral","ttl":"1h"}}]}]}`, "1h", false},
		{`{"model":"m","tools":[{"name":"read","input_schema":{},"cache_control":{"type":"ephemeral","ttl":"1h"}}],"messages":[{"role":"user","content":[{"type":"text","text":"hi","cache_control":{"type":"ephemeral"}}]}]}`, "1h", false},
		{`{"model":"m","messages":[{"role":"user","content":[{"type":"text","text":"hi","cache_control":{"type":"ephemeral","ttl":"1h"}}]}]}`, "1h", false},
		{`{"model":"m","cache_control":{"type":"ephemeral"},"messages":[{"role":"user","content":"hi"}]}`, "5m", true},
		{`{"model":"m","system":[{"type":"text","text":"rules","cache_control":{"type":"ephemeral","ttl":"5m"}}],"messages":[{"role":"user","content":[{"type":"text","text":"hi","cache_control":{"type":"ephemeral"}}]}]}`, "5m", false},
		{`{"model":"m","system":[{"type":"text","text":"rules","cache_control":{"type":"ephemeral"}}],"messages":[{"role":"user","content":[{"type":"text","text":"hi","cache_control":{"type":"ephemeral","ttl":"5m"}}]}]}`, "5m", false},
	} {
		req, err := parseAnthropic([]byte(c.body))
		if err != nil {
			t.Fatal(err)
		}
		if req.askedTTL != c.want || req.bareTTL != c.bare {
			t.Errorf("%s: %q bare %v, want %q bare %v", c.body, req.askedTTL, req.bareTTL, c.want, c.bare)
		}
	}
}
