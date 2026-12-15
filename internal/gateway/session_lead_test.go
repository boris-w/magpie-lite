package gateway

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/routes"
)

// #5655 (jerrychoi; iamnil on Discord): two accounts, one session. Claude
// Desktop's own Sonnet calls beside an Opus chat were routed as a session
// of their own, their model's conversations apart from the chat's: put
// on the account the fewest others held, they ran on account B while the
// chat was on A, and B's 5 hours drained on calls the user never made
// there. A session's call to another model now goes to the account its
// main conversation is on (withSession).
func TestSessionSideCallGoesWithItsMainAccount(t *testing.T) {
	fresh(t)
	up := &keyed{}
	serveOn(t, "sl", "k1", []string{"m1", "m2"}, up, "k2")
	if err := provider.SetAffinity("sl", provider.AffinitySession); err != nil {
		t.Fatal(err)
	}
	routes.Forget("sl")
	s := New()
	post := func(session, model, msgs string) string {
		t.Helper()
		n := len(up.tried)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"sl/`+model+`","messages":[`+msgs+`]}`))
		req.Header.Set("x-session-id", session)
		s.Handler().ServeHTTP(rec, req)
		if rec.Code != 200 || len(up.tried) != n+1 {
			t.Fatalf("%s %s: %d %s, tried %v", session, model, rec.Code, rec.Body.String(), up.tried[n:])
		}
		return up.tried[n]
	}
	// another session holds the first account on m2
	other := post("s0", "m2", `{"role":"user","content":"another session's call"}`)
	// the session's chat, on m1
	main := post("s1", "m1", `{"role":"user","content":"the chat"}`)
	if main != other {
		t.Fatalf("setup: the chat went to %s, the other session's call to %s; both were to be on the first", main, other)
	}
	// its own call on m2: on the chat's account, not the one m2's fewest
	// sessions are on
	if k := post("s1", "m2", `{"role":"user","content":"a call of the session's own"}`); k != main {
		t.Errorf("the session's m2 call went to %s while its chat is on %s", k, main)
	}
	// the chat never follows its smaller side call
	if k := post("s1", "m1", `{"role":"user","content":"the chat"},{"role":"assistant","content":"ok"},{"role":"user","content":"more"}`); k != main {
		t.Errorf("the chat's next turn went to %s, not %s", k, main)
	}
}
