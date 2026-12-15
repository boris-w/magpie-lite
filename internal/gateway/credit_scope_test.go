package gateway

import (
	"net/http"
	"testing"
)

// wbExhausted is WorkBuddy's 429 for credits used up, as the WorkBuddy
// plugin's tests quote it (plugins #25), and as the plugin passes it on
// (explained): insufficient_quota, the hint after the message.
const (
	wbExhausted          = `{"error":{"data":{"code":14018,"msg":"Credits exhausted. Please visit the link below to purchase add-on packs and get more credits: https://www.codebuddy.ai/profile/usage ","requestId":"test-req"}}}`
	wbExhaustedExplained = `{"error":{"message":"Credits exhausted. Please visit the link below to purchase add-on packs and get more credits: https://www.codebuddy.ai/profile/usage  — WorkBuddy requires an active credit package even for 0-rate free models; check your account package balance","type":"insufficient_quota","code":14018}}`
)

// WorkBuddy's "Credits exhausted" is out of credit, as the built-in gets it
// and as the plugin passes it on: read as a rate limit, the built-in's
// account was benched a minute, then longer each time.
func TestCreditsExhaustedIsOutOfCredit(t *testing.T) {
	for _, body := range []string{wbExhausted, wbExhaustedExplained} {
		if got := failure(429, []byte(body)); got != failCredit {
			t.Errorf("%s: %s, want %s", body, got, failCredit)
		}
	}
	// a rate limit that names credits in passing is still one
	if got := failure(429, []byte(`{"error":{"message":"Rate limit reached for requests; credits are not affected"}}`)); got != failRate {
		t.Errorf("rate limit naming credits: %s", got)
	}
}

// astronSpent is AStudio's refusal of an account whose points are spent,
// in the words 煮酒 reported on Discord ("Astron points exhausted", on
// DeepSeek, GLM-5.2 and Auto). The words are theirs; the JSON around
// them, the shapes an OpenAI-style gateway gives an error, is not a
// captured reply.
var astronSpent = []string{
	`Astron points exhausted`,
	`{"error":{"message":"Astron points exhausted"}}`,
	`{"error":{"message":"Astron points exhausted","type":"rate_limit_exceeded","code":"429"}}`,
	`{"type":"error","error":{"type":"rate_limit_error","message":"429 Astron points exhausted"}}`,
}

// AStudio's "Astron points exhausted" is the account out of its points,
// not a rate limit: read as one, the account was asked again in place,
// the request held for the provider's patience, and the agent told it was
// rate limited, while 煮酒's second account waited.
// A rate limiter's own "points exhausted" (rate-limiter-flexible counts
// requests as points) is still a rate limit.
func TestAstronPointsExhaustedIsOutOfCredit(t *testing.T) {
	for _, body := range astronSpent {
		b := []byte(body)
		if got := failure(429, b); got != failCredit {
			t.Errorf("%s: %s, want %s", body, got, failCredit)
		}
		if busy(429, b) {
			t.Errorf("%s: waited for as a passing failure", body)
		}
		if _, again := passing(429, http.Header{}, b, 0); again {
			t.Errorf("%s: asked again of the same account", body)
		}
		if !moneySaid(b) {
			t.Errorf("%s: not read as the account's money", body)
		}
	}
	for _, body := range []string{
		`{"error":{"message":"Too many requests: rate limit points exhausted, retry in 10s"}}`,
		`points exhausted`,
	} {
		if got := failure(429, []byte(body)); got != failRate {
			t.Errorf("%s: %s, want %s", body, got, failRate)
		}
	}
}

// OpenAI answers an organization whose prepaid API credits are spent with
// 429 and the code credit_balance_exhausted (hey_boyce on X, 11-06). The
// body here carries OpenAI's documented code alone, not a captured reply:
// it is out of credit, so the next account takes the request, not a rate
// limit that asks the same key again in a minute.
func TestOpenAICreditBalanceExhaustedIsCredit(t *testing.T) {
	for _, body := range []string{
		`{"error":{"code":"credit_balance_exhausted"}}`,
		`{"error":{"code":"credit_balance_exhausted","type":"rate_limit_exceeded"}}`,
	} {
		if got := failure(429, []byte(body)); got != failCredit {
			t.Errorf("%s: %s, want %s", body, got, failCredit)
		}
		if minuteRate([]byte(body)) {
			t.Errorf("%s: read as a minute's rate limit", body)
		}
	}
}
