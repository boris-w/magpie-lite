package gateway

import (
	"testing"
)

// Each kind toldFail gives: the vendor overloaded, whether said by a 529
// or a 5xx's words, the agent's prompt turned away, and the rest as
// failure reads them.
func TestToldFailKinds(t *testing.T) {
	for _, c := range []struct {
		o    Try
		want string
	}{
		{Try{Status: 529, Error: `Codex: {"message":"Our servers are currently overloaded. Please try again later.","type":"service_unavailable_error","param":null,"code":"server_is_overloaded"}`}, failOverloaded},
		{Try{Status: 503, Error: `Gemini: The model is overloaded. Please try again later.`}, failOverloaded},
		{Try{Status: 503, Error: `Relay: upstream busy`}, failOther},
		{Try{Status: turnedAwayStatus, Error: "Antigravity: turned away", errType: turnedAwayErrType}, failPrompt},
		{Try{Status: 429, Error: "Relay: Rate limit exceeded, please retry after 1 minute"}, failRate},
		{Try{Status: 401, Error: "Relay: invalid api key"}, failOther},
	} {
		if got := toldFail(&c.o); got != c.want {
			t.Errorf("toldFail(%d %q) = %q, want %q", c.o.Status, c.o.Error, got, c.want)
		}
	}
}
