package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/budget"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/usage"
)

// limitedUpstream is a provider whose every call uses 300 input and 50
// output tokens, counting the calls it is sent.
func limitedUpstream(t *testing.T, delay time.Duration) *atomic.Int64 {
	t.Helper()
	var calls atomic.Int64
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(delay)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":300,"completion_tokens":50}}`)
	}))
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "plan", Name: "Plan", Key: "upstream-secret", Chat: up.URL + "/v1", Models: []string{"m1"}}); err != nil {
		t.Fatal(err)
	}
	return &calls
}

func setLimit(t *testing.T, id string, l *access.Limit) {
	t.Helper()
	if _, err := access.Update("limit-key", access.Change{Key: id, Limit: l}); err != nil {
		t.Fatal(err)
	}
}

// pinLimitClock holds the gateway's limit checks at a fixed past noon, so
// a test can't see its calls split across a midnight, a Monday or a 1st.
// The calls are still recorded at the real time, later than that, and a
// window counts every call from its start, so they all count in its window.
func pinLimitClock(t *testing.T) time.Time {
	t.Helper()
	at := time.Date(2026, 9, 30, 12, 0, 0, 0, time.Local)
	limitClock = func() time.Time { return at }
	t.Cleanup(func() { limitClock = time.Now })
	return at
}

// A window ends at the calendar's: what was used today counts nothing
// tomorrow, and a call before the window started never counts.
func TestKeyLimitWindowResets(t *testing.T) {
	fresh(t)
	budget.Forget()
	now := pinLimitClock(t)
	limitedUpstream(t, 0)
	keys, secrets := newCaller(t, "Daily")
	lim := &access.Limit{Period: "day", Tokens: 350}
	setLimit(t, keys[0].ID, lim)
	// yesterday's call
	budget.Append(usage.Record{Time: now.AddDate(0, 0, -1), Provider: "plan", Model: "m1", Input: 5000, Status: 200, CallerKeyID: keys[0].ID})
	h := New().Handler()
	call := func() int {
		r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(chatReq))
		r.Header.Set("Authorization", "Bearer "+secrets[0])
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if call() != 200 {
		t.Fatal("yesterday's use counted today")
	}
	if call() != 429 {
		t.Fatal("spent key let in")
	}
	who := access.Identity{KeyID: keys[0].ID, KeyName: "Daily", Limit: lim}
	if _, refused := budget.Reserve(who, 10, "", now); refused == nil {
		t.Fatal("spent today")
	}
	// the calls were recorded at the real time, so the next window that has
	// none of them is the one after the real now
	_, reset := access.Window("day", time.Now())
	release, refused := budget.Reserve(who, 10, "", reset.Add(time.Minute))
	if refused != nil {
		t.Fatal("tomorrow's window still spent", refused)
	}
	release()
}

// A key with several limits (#2227) is let in only while every one has
// something left: any one spent refuses it, and the 429 names the spent
// one that resets last, as the key is refused until then. A request held
// in flight counts in each limit's window; /v1/magpie/limit reports each.
func TestKeyLimitSeveralLimits(t *testing.T) {
	fresh(t)
	budget.Forget()
	t.Cleanup(budget.Forget)
	now := pinLimitClock(t)
	calls := limitedUpstream(t, 0)
	keys, secrets := newCaller(t, "Shared")
	at := func(n int, l *access.Limit) {
		t.Helper()
		if _, err := access.Update("limit-key", access.Change{Key: keys[0].ID, Limit: l, Index: &n}); err != nil {
			t.Fatal(err)
		}
	}
	at(0, &access.Limit{Period: "day", Tokens: 700})
	at(1, &access.Limit{Period: "week", Tokens: 5000})
	h := New().Handler()
	call := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+secrets[0])
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	ks, _ := access.List()
	who := access.Identity{KeyID: keys[0].ID, KeyName: "Shared", Limit: ks[0].Limit, More: ks[0].More}
	// one in flight is held in the day's window and the week's
	release, refused := budget.Reserve(who, 400, "", now)
	if refused != nil {
		t.Fatal(refused)
	}
	all := budget.All(ks[0], now)
	if len(all) != 2 || all[0].InFlight != 1 || all[1].InFlight != 1 || all[0].Period != "day" || all[1].Period != "week" {
		t.Fatalf("in flight: %+v", all)
	}
	release()
	if all := budget.All(ks[0], now); all[0].InFlight != 0 || all[1].InFlight != 0 {
		t.Fatalf("released: %+v", all)
	}
	for i := range 2 {
		if w := call("POST", "/v1/chat/completions", chatReq); w.Code != 200 {
			t.Fatal("within both limits", i, w.Code, w.Body.String())
		}
	}
	// the day is spent, the week isn't: refused, until the day resets
	_, endOfDay := access.Window("day", now)
	_, endOfWeek := access.Window("week", now)
	w := call("POST", "/v1/chat/completions", chatReq)
	if w.Code != 429 || calls.Load() != 2 || w.Header().Get("X-Magpie-Limit-Reset") != endOfDay.Format(time.RFC3339) {
		t.Fatal("day spent:", w.Code, calls.Load(), w.Header(), w.Body.String())
	}
	// both spent: the week is the one that holds it longest
	at(1, &access.Limit{Period: "week", Tokens: 700})
	w = call("POST", "/v1/chat/completions", chatReq)
	if w.Code != 429 || w.Header().Get("X-Magpie-Limit-Reset") != endOfWeek.Format(time.RFC3339) ||
		w.Header().Get("Retry-After") != strconv.Itoa(int(endOfWeek.Sub(now).Seconds())) {
		t.Fatal("both spent:", w.Code, w.Header(), w.Body.String())
	}
	var got struct {
		Limited bool
		Limit   budget.Status
		Limits  []budget.Status
	}
	lim := call("GET", "/v1/magpie/limit", "")
	json.Unmarshal(lim.Body.Bytes(), &got)
	if !got.Limited || len(got.Limits) != 2 || got.Limit.Period != "week" || !got.Limits[0].Spent || !got.Limits[1].Spent || got.Limits[0].Tokens != 700 {
		t.Fatal("/v1/magpie/limit:", lim.Body.String())
	}
	// the day's limit raised: the week still refuses
	at(0, &access.Limit{Period: "day", Tokens: 5000})
	if w := call("POST", "/v1/chat/completions", chatReq); w.Code != 429 || w.Header().Get("X-Magpie-Limit-Reset") != endOfWeek.Format(time.RFC3339) {
		t.Fatal("week spent:", w.Code, w.Body.String())
	}
	// the week's taken off: in again
	at(1, nil)
	if w := call("POST", "/v1/chat/completions", chatReq); w.Code != 200 {
		t.Fatal("the day alone has room:", w.Code, w.Body.String())
	}
}

// Limits whose windows start at the same moment (a day and a week on a
// Monday, a day and a month on the 1st) count a call once in the window
// they share. budget kept such a window once on the key's first request,
// and once a limit from its second on, and Append added each call to it
// that many times: a day and week key was refused on a Monday at half its
// day, while limit list and Usage showed the right sum (#2942).
func TestKeyLimitWindowsThatStartTogetherCountACallOnce(t *testing.T) {
	zone := time.FixedZone("UTC+8", 8*3600)
	for _, c := range []struct {
		name string
		at   time.Time
		more []string
	}{
		{"monday", time.Date(2026, 10, 19, 12, 0, 0, 0, zone), []string{"week"}},
		{"the 1st", time.Date(2026, 10, 1, 12, 0, 0, 0, zone), []string{"month"}},
		{"monday the 1st", time.Date(2026, 6, 1, 12, 0, 0, 0, zone), []string{"week", "month"}},
	} {
		// the reporter's caps are a cost: 100 input tokens are $1 here
		for _, cost := range []bool{false, true} {
			name := c.name + "/tokens"
			if cost {
				name = c.name + "/cost"
			}
			t.Run(name, func(t *testing.T) {
				fresh(t)
				budget.Forget()
				t.Cleanup(budget.Forget)
				input, zero := 10_000.0, 0.0
				if err := settings.Save(settings.Settings{ModelPrices: map[string]settings.ModelPrice{
					"plan/m1": {Input: &input, Output: &zero, CacheRead: &zero, CacheWrite: &zero},
				}}); err != nil {
					t.Fatal(err)
				}
				// each call is 100 tokens, $1: the day lets in 400 ($4), the others plenty
				cap := func(period string, n int) access.Limit {
					if cost {
						return access.Limit{Period: period, Cost: float64(n) / 100}
					}
					return access.Limit{Period: period, Tokens: int64(n)}
				}
				first := cap("day", 400)
				who := access.Identity{KeyID: "key", KeyName: "Key", Limit: &first}
				day, _ := access.Window("day", c.at)
				for _, p := range c.more {
					if start, _ := access.Window(p, c.at); !start.Equal(day) {
						t.Fatalf("the %s starts %v, the day %v", p, start, day)
					}
					who.More = append(who.More, cap(p, 100_000))
				}
				used := func(r *budget.Refusal) float64 {
					if cost {
						return r.Cost * 100
					}
					return float64(r.Tokens)
				}
				call := func() *budget.Refusal {
					release, refused := budget.Reserve(who, 0, "plan/m1", c.at)
					if refused != nil {
						return refused
					}
					budget.Append(usage.Record{Time: c.at, Provider: "plan", Model: "m1", Input: 100, Status: 200, CallerKeyID: "key"})
					release()
					return nil
				}
				for i := range 4 {
					if refused := call(); refused != nil {
						t.Fatalf("call %d refused with %d of 400 used; it counts %.0f", i+1, 100*i, used(refused))
					}
				}
				// the day is spent now, and says the 400 it holds
				refused := call()
				if refused == nil {
					t.Fatal("a fifth call let in past the day's 400")
				}
				if refused.Period != "day" || used(refused) < 399.5 || used(refused) > 400.5 {
					t.Fatalf("refused on the %s at %.0f, want the day's 400", refused.Period, used(refused))
				}
				// the calls and tokens are counted once too, not only the
				// cost (xiedekai), as limit list reads them from the file
				if refused.Calls != 4 || refused.Tokens != 400 {
					t.Fatalf("refused with %d calls and %d tokens, want 4 and 400", refused.Calls, refused.Tokens)
				}
				for _, st := range budget.All(access.Key{ID: who.KeyID, Limit: who.Limit, More: who.More}, c.at) {
					if st.Calls != refused.Calls || st.Tokens != refused.Tokens {
						t.Fatalf("the %s's list says %d calls and %d tokens, the gateway %d and %d", st.Period, st.Calls, st.Tokens, refused.Calls, refused.Tokens)
					}
				}
			})
		}
	}
}

// A Gemini call names its model in its path, not its body: calls at once
// to a model a key's limit counts are held to that limit while they run,
// as chat's are, where each read as naming no model and every one went
// on (#8933's sibling). The provider holds each call it is sent until
// every one has either reached it or been refused.
func TestKeyModelLimitHoldsGeminiCallsAtOnce(t *testing.T) {
	fresh(t)
	budget.Forget()
	pinLimitClock(t)
	const n = 10
	var reached, refused atomic.Int64
	gate := make(chan struct{})
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		reached.Add(1)
		<-gate
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":300,"completion_tokens":50}}`)
	}))
	t.Cleanup(up.Close)
	var once sync.Once
	open := func() { once.Do(func() { close(gate) }) }
	t.Cleanup(open)
	if err := provider.Save(provider.Provider{ID: "plan", Name: "Plan", Key: "k", Chat: up.URL + "/v1", Models: []string{"m1"}}); err != nil {
		t.Fatal(err)
	}
	keys, secrets := newCaller(t, "Capped")
	setLimit(t, keys[0].ID, &access.Limit{Period: "day", Tokens: 700, Models: []string{"plan/*"}})
	h := New().Handler()
	// ~290 tokens a call: three are let in under 700, the rest refused
	body := `{"contents":[{"role":"user","parts":[{"text":"` + strings.Repeat("x", 1130) + `"}]}]}`
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			r := httptest.NewRequest("POST", "/v1beta/models/plan/m1:generateContent", strings.NewReader(body))
			r.Header.Set("Authorization", "Bearer "+secrets[0])
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code == http.StatusTooManyRequests {
				refused.Add(1)
			}
		})
	}
	for deadline := time.Now().Add(30 * time.Second); reached.Load()+refused.Load() < n; {
		if time.Now().After(deadline) {
			t.Fatalf("%d calls neither reached the provider nor were refused", n-reached.Load()-refused.Load())
		}
		runtime.Gosched()
	}
	open()
	wg.Wait()
	if reached.Load() != 3 || refused.Load() != n-3 {
		t.Fatalf("%d Gemini calls at once on a 700-token limit of their model: %d reached the provider, %d refused; want 3 and %d", n, reached.Load(), refused.Load(), n-3)
	}
}

// geminiPathModel reads the model up to the method's colon, a colon in
// the model's own id included.
func TestGeminiPathModel(t *testing.T) {
	for path, want := range map[string]string{
		"/v1beta/models/plan/m1:generateContent":            "plan/m1",
		"/v1beta/models/gemini-3-pro:streamGenerateContent": "gemini-3-pro",
		"/v1beta/models/ollama/qwen3:8b:generateContent":    "ollama/qwen3:8b",
		"/v1beta/models/:generateContent":                   "",
		"/v1beta/models/m1":                                 "",
		"/v1/chat/completions":                              "",
	} {
		if got, _ := geminiPathModel(path); got != want {
			t.Errorf("geminiPathModel(%q) = %q, want %q", path, got, want)
		}
	}
}
