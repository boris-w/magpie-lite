package gateway

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/budget"
)

// A key asking after its limit is told its own, whatever the request
// names: nothing in it chooses another key (#1547).
func TestKeyLimitTellsOnlyTheCaller(t *testing.T) {
	fresh(t)
	budget.Forget()
	pinLimitClock(t)
	limitedUpstream(t, 0)
	keys, secrets := newCaller(t, "A", "B")
	setLimit(t, keys[0].ID, &access.Limit{Period: "day", Tokens: 1000})
	setLimit(t, keys[1].ID, &access.Limit{Period: "week", Tokens: 9000})
	h := New().Handler()
	r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(chatReq))
	r.Header.Set("Authorization", "Bearer "+secrets[1])
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, q := range []string{"", "?key=" + keys[1].ID, "?key=B", "?id=" + keys[1].ID + "&name=B"} {
		r := httptest.NewRequest("GET", "/v1/magpie/limit"+q, nil)
		r.Header.Set("Authorization", "Bearer "+secrets[0])
		r.Header.Set("X-Magpie-Key", keys[1].ID)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var got struct {
			Limited bool
			Key     string
			Limit   budget.Status
		}
		json.Unmarshal(w.Body.Bytes(), &got)
		if w.Code != 200 || got.Key != "A" || !got.Limited || got.Limit.TokenLimit != 1000 || got.Limit.Tokens != 0 || got.Limit.Period != "day" {
			t.Errorf("%q: %d %s", q, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), keys[1].ID) || strings.Contains(w.Body.String(), "9000") {
			t.Errorf("%q told B's: %s", q, w.Body.String())
		}
	}
	// without a key, from another machine: nothing
	r = httptest.NewRequest("GET", "/v1/magpie/limit", nil)
	r.RemoteAddr = "192.168.1.9:5000"
	w = httptest.NewRecorder()
	lanGuard(h).ServeHTTP(w, r)
	if w.Code == 200 {
		t.Errorf("no key from another machine: %d %s", w.Code, w.Body.String())
	}
}
