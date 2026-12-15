package gateway

import (
	"net/http"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// cyberPolicyMsg is what the ChatGPT backend said refusing CartethyiaQwQ's
// Codex turn (#3274), as the reporter quoted it from magpie, without
// magpie's cut at 300 characters ("bef…").
const cyberPolicyMsg = `This content was flagged for possible cybersecurity risk. If this seems wrong, try rephrasing your request. If you're doing authorized security work that requires more cyber permissive safeguards, apply for Daybreak access via https://platform.openai.com/settings/organization/status-and-access`

// liveRests is every candidate resting now, by its rest key.
func liveRests() []string {
	restingUntil.Lock()
	defer restingUntil.Unlock()
	var out []string
	for k, u := range restingUntil.m {
		if time.Now().Before(u) {
			out = append(out, k+" by "+restingUntil.note[k].By)
		}
	}
	return out
}

// restAfter, wherever it is reached, rests nobody for a 400 whose error
// object is the safety filter's (#3274's cyber_policy), counting no
// failure; read from the error's code, a 400 that only echoes the same
// words of the request in its message still rests, as a plain 400 does.
func TestRestAfterPolicyRefusal(t *testing.T) {
	for _, x := range []struct {
		name string
		body string
		rest bool
	}{
		{"cyber_policy", `{"error":{"type":"invalid_request_error","code":"cyber_policy","message":"` + cyberPolicyMsg + `","param":null}}`, false},
		{"plain", `{"error":{"message":"bad request","type":"invalid_request_error"}}`, true},
		// the user's own prompt quoted back in an unrelated 400
		{"words echoed", `{"error":{"type":"invalid_request_error","code":"string_above_max_length","message":"Invalid 'input[0].content': string too long. Got 'safety filter: cyber_policy — apply for Daybreak access …'","param":"input[0].content"}}`, true},
		{"words, no code", `{"error":{"type":"invalid_request_error","code":null,"message":"Unsupported value in 'instructions': safety filter: cyber_policy, Daybreak access"}}`, true},
	} {
		t.Run(x.name, func(t *testing.T) {
			s := &Server{}
			c := candidate{p: provider.Provider{ID: "codex", Key: "key"}, model: "gpt-5.5", rest: "codex#" + x.name}
			t.Cleanup(func() {
				clearRest(c.restKey())
				clearRest(c.restID())
				routed.Lock()
				delete(routed.failures, c.restKey())
				delete(routed.failures, c.restID())
				routed.Unlock()
			})
			for i := 0; i < 3; i++ {
				r := s.restAfter(c, 400, http.Header{}, []byte(x.body))
				if !x.rest {
					if r.By != "off" || r.Why != failRefused || r.Until.After(time.Now()) || resting(c) {
						t.Fatalf("refusal #%d rests by %s (%s) until %v", i+1, r.By, r.Why, r.Until)
					}
					continue
				}
				if r.By != "backoff" || time.Until(r.Until) <= 0 {
					t.Fatalf("400 #%d rests by %s until %v; want backoff", i+1, r.By, r.Until)
				}
				break
			}
			if x.rest {
				return
			}
			routed.Lock()
			n, m := routed.failures[c.restKey()], routed.failures[c.restID()]
			routed.Unlock()
			if n != 0 || m != 0 {
				t.Fatalf("refusal counted %d account and %d model failures", n, m)
			}
		})
	}
}
