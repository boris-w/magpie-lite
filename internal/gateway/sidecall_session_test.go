package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/usage"
)

// Both an answer's review and a stall check have their own purpose, so they
// appear beside the request without adding a turn or replacing its context
func TestGroupReviewCallsInTheirRequestsSession(t *testing.T) {
	for _, verdict := range []string{"APPROVE", "REDO: check again"} {
		t.Run(verdict, func(t *testing.T) {
			s, _, reviewer := reviewGroup(t)
			reviewer.verdict = verdict
			r := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(chat("what is 2+2", nil, reviewLeast, "")))
			r.RemoteAddr = "127.0.0.1:50000"
			r.Header.Set("Authorization", "Bearer "+Token)
			r.Header.Set(SessionHeader, "review-session")
			r.Header.Set("X-Claude-Code-Session-Id", "native-review-session")
			w := httptest.NewRecorder()
			lanGuard(s.Handler()).ServeHTTP(w, r)
			if w.Code != 200 {
				t.Fatalf("%d %s", w.Code, w.Body)
			}
			routes := s.Trace(t.Context(), 0, 0).Routes
			n := 0
			for _, route := range routes {
				if route.Model != "b/big" {
					continue
				}
				n++
				if route.Session != "review-session" || route.Kind != "group_review" || route.turn {
					t.Errorf("review route session %q, kind %q, turn %t", route.Session, route.Kind, route.turn)
				}
				rows, _ := loggedRows(t)
				found := false
				for _, row := range rows {
					if row.RouteID == route.ID {
						found = true
						if row.Session != "review-session" || row.NativeSession != "native-review-session" || row.Kind != "group_review" {
							t.Errorf("review row session %q, native %q, kind %q", row.Session, row.NativeSession, row.Kind)
						}
					}
				}
				if !found {
					t.Fatal("no usage row for the review route")
				}
			}
			if n != 1 {
				t.Fatalf("got %d review routes, want 1", n)
			}
		})
	}
}

// Only magpie's internal asks may read the attribution context, and an ask
// that names its own session keeps it
func TestSideCallSessionContextIsScoped(t *testing.T) {
	fresh(t)
	h := http.Header{}
	h.Set(SessionHeader, "parent-session")
	h.Set("X-Claude-Code-Session-Id", "parent-native")
	ctx := withAdviseFor(t.Context(), h)
	// a search made inside an advisor call, whose own request carries no
	// session, is still the asking request's
	if f, _ := withAdviseFor(ctx, http.Header{}).Value(adviseForKey{}).(adviseFor); f.session != "parent-session" || f.native != "parent-native" {
		t.Errorf("a nested side call's session = %+v, want the asking request's", f)
	}
	for _, agent := range []string{AdvisorAgent, SearchAgent, ReviewAgent, "ordinary-client", SearchAgent + " extra"} {
		t.Run(agent, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/v1/messages", nil).WithContext(ctx)
			r.Header.Set("User-Agent", agent)
			want := "parent-session"
			if agent == "ordinary-client" || agent == SearchAgent+" extra" {
				want = ""
			}
			if got, _ := advisedFor(r); got != want {
				t.Errorf("attributed session %q, want %q", got, want)
			}
			if sessionOf(r.Header) != "" || stickKey("group/r", r.Header, nil) != stickKey("group/r", http.Header{}, nil) {
				t.Fatal("attribution changed session headers or affinity")
			}
			r.Header.Set(SessionHeader, "own-session")
			s := New()
			route := s.trace.beginFor(r, Route{Session: "own-session"})
			if route.Session != "own-session" {
				t.Errorf("explicit route session %q", route.Session)
			}
			appendUsage(r, usage.Record{Time: time.Now(), RouteID: route.ID, Session: "own-session", NativeSession: "own-native"})
			rows, _ := loggedRows(t)
			for _, row := range rows {
				if row.RouteID == route.ID && (row.Session != "own-session" || row.NativeSession != "own-native") {
					t.Errorf("explicit usage session %q, native %q", row.Session, row.NativeSession)
				}
			}
		})
	}
}
