package gateway

import (
	"net/http"
	"testing"
	"time"
)

// How long a refusal rests a key: Retry-After held within its bounds,
// and 432/433 out of credit only from Tavily, whose codes they are.
func TestSearchRestFor(t *testing.T) {
	now := time.Date(2026, 10, 14, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		vendor     string
		status     int
		retryAfter string
		d          time.Duration
		why        string
	}{
		{"tavily", 401, "", turnedAwayRest, "turned away"},
		{"brave", 403, "", turnedAwayRest, "turned away"},
		{"exa", 402, "", outOfCreditRest, "out of credit"},
		{"tavily", 432, "", outOfCreditRest, "out of credit"},
		{"tavily", 433, "", outOfCreditRest, "out of credit"},
		{"brave", 432, "", rateLimitRest, "rate limited"},
		{"tavily", 429, "", rateLimitRest, "rate limited"},
		{"tavily", 429, "120", 2 * time.Minute, "rate limited"},
		{"tavily", 429, "1", rateLimitRestMin, "rate limited"},
		{"tavily", 429, "86400", rateLimitRestMax, "rate limited"},
		{"tavily", 429, now.Add(3 * time.Minute).Format(http.TimeFormat), 3 * time.Minute, "rate limited"},
		{"tavily", 429, "soon", rateLimitRest, "rate limited"},
	} {
		if d, why := searchRestFor(c.vendor, c.status, c.retryAfter, now); d != c.d || why != c.why {
			t.Errorf("%s %d %q: %v %q, want %v %q", c.vendor, c.status, c.retryAfter, d, why, c.d, c.why)
		}
	}
}
