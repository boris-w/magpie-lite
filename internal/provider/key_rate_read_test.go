package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// sub2api's own replies to GET /v1/sub2api/billing, as its handler writes
// them (backend/internal/handler/gateway_key_billing.go, schema 1): a key
// on a group of its own, one the user has a rate of their own on, with a
// peak window.
const (
	sub2APIBillingGroup = `{"object":"sub2api.key_billing","schema_version":1,"billing_scope":"token","group_rate_multiplier":0.08,"resolved_rate_multiplier":0.08,"peak_rate_enabled":false,"effective_rate_multiplier":0.08,"observed_at":"2026-11-20T03:00:00Z"}`
	sub2APIBillingUser  = `{"object":"sub2api.key_billing","schema_version":1,"billing_scope":"token","group_rate_multiplier":1.2,"user_rate_multiplier":0.8,"resolved_rate_multiplier":0.8,"peak_rate_enabled":true,"peak_start":"09:00","peak_end":"18:00","peak_rate_multiplier":1.5,"applied_peak_multiplier":1,"effective_rate_multiplier":0.8,"timezone":"Asia/Shanghai","observed_at":"2026-11-20T03:00:00Z"}`
)

func TestParseKeyBilling(t *testing.T) {
	for in, want := range map[string]float64{
		sub2APIBillingGroup: 0.08,
		sub2APIBillingUser:  0.8,
		`{"object":"sub2api.key_billing","group_rate_multiplier":2}`:                              2,
		`{"object":"sub2api.key_billing","group_rate_multiplier":0,"resolved_rate_multiplier":0}`: 0,
	} {
		got, err := parseKeyBilling([]byte(in))
		if err != nil || got != want {
			t.Errorf("%s: %v %v, want %v", in, got, err, want)
		}
	}
	for _, in := range []string{
		``, `<html>`, `{}`, `{"error":{"code":"not_found"}}`,
		`{"object":"balance","resolved_rate_multiplier":1}`,
		`{"object":"sub2api.key_billing"}`,
		`{"object":"sub2api.key_billing","resolved_rate_multiplier":-1}`,
	} {
		if r, err := parseKeyBilling([]byte(in)); err == nil {
			t.Errorf("%q read as %v", in, r)
		}
	}
}

// relayKeys is a fake sub2api relay: each key's reply by its value, and
// the keys it was asked with.
type relayKeys struct {
	sync.Mutex
	reply map[string]func(w http.ResponseWriter)
	asked []string
}

func (f *relayKeys) serve(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != sub2APIKeyBilling {
			http.NotFound(w, r)
			return
		}
		key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		f.Lock()
		f.asked = append(f.asked, key)
		do := f.reply[key]
		f.Unlock()
		if do == nil {
			http.Error(w, `{"error":"invalid api key"}`, http.StatusUnauthorized)
			return
		}
		do(w)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func (f *relayKeys) set(key string, do func(w http.ResponseWriter)) {
	f.Lock()
	defer f.Unlock()
	f.reply[key] = do
}

func (f *relayKeys) count() int {
	f.Lock()
	defer f.Unlock()
	return len(f.asked)
}

func billing(rate string) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"sub2api.key_billing","schema_version":1,"billing_scope":"token","group_rate_multiplier":` + rate + `,"resolved_rate_multiplier":` + rate + `,"peak_rate_enabled":false,"effective_rate_multiplier":` + rate + `,"observed_at":"2026-11-20T03:00:00Z"}`))
	}
}

// keyRateHome is a sandbox home with the models.dev cache of priceCatalog
// and a relay on loopback that may be asked.
func keyRateHome(t *testing.T) {
	t.Helper()
	priceHome(t)
	priceCatalog(t)
	probeLocal = true
	t.Cleanup(func() { probeLocal = false })
}

func near(a, b float64) bool { return a-b < 1e-9 && b-a < 1e-9 }

func TestTopUpRateOK(t *testing.T) {
	for _, r := range []float64{0, 0.07, 0.0714, 1, 1000} {
		if e := TopUpRateOK(r); e != "" {
			t.Errorf("%v: %s", r, e)
		}
	}
	for _, r := range []float64{-0.1, 1000.5, 0.07142} {
		if TopUpRateOK(r) == "" {
			t.Errorf("%v taken", r)
		}
	}
	// a rate kept wrong in the file is dropped on Save
	priceHome(t)
	if err := Save(Provider{ID: "relay", Name: "Relay", Chat: "https://relay.test/v1", Key: "sk-a", TopUpRate: 0.07142}); err != nil {
		t.Fatal(err)
	}
	if p, _ := Find("relay"); p.TopUpRate != 0 {
		t.Fatalf("kept %v", p.TopUpRate)
	}
}

// KeepKeyRatesRead ends with its context.
func TestKeepKeyRatesReadEnds(t *testing.T) {
	priceHome(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { KeepKeyRatesRead(ctx); close(done) }()
	ReadKeyRatesSoon()
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("still running")
	}
}

// @YIXIE233 on X asked to read group rates every 3 hours, not 6: a
// provider's RateReadHours is how long a reading stands; none is six.
func TestKeyGroupRateReadEvery(t *testing.T) {
	keyRateHome(t)
	f := &relayKeys{reply: map[string]func(w http.ResponseWriter){"sk-a": billing("2"), "sk-b": billing("3")}}
	srv := f.serve(t)
	if err := Save(Provider{ID: "every3", Name: "Every 3", Chat: srv.URL + "/v1", Key: "sk-a", Models: []string{"sol"}, TopUpRate: 0.07, RateReadHours: 3}); err != nil {
		t.Fatal(err)
	}
	if err := Save(Provider{ID: "plain", Name: "Plain", Chat: srv.URL + "/v2", Key: "sk-b", Models: []string{"sol"}, TopUpRate: 0.07}); err != nil {
		t.Fatal(err)
	}
	readKeyRatesDue(t.Context())
	if n := f.count(); n != 2 {
		t.Fatalf("asked %d times, want each key once", n)
	}
	aged := func(id, key string, d time.Duration) {
		keyRates.Lock()
		m := keyRatesLocked()
		r := m[keyRateKey(id, keyID(key))]
		r.At = time.Now().Add(-d)
		m[keyRateKey(id, keyID(key))] = r
		keyRates.Unlock()
	}
	due := func(now time.Time) []string {
		var ids []string
		for _, j := range keyRatesDue(now) {
			ids = append(ids, j.p.ID)
		}
		slices.Sort(ids)
		return ids
	}
	now := time.Now()
	if got := due(now); len(got) != 0 {
		t.Fatalf("due at once: %v", got)
	}
	// 3h1m on: the 3-hour provider is due, the other not
	if got := due(now.Add(3*time.Hour + time.Minute)); !slices.Equal(got, []string{"every3"}) {
		t.Fatalf("at 3h1m: %v", got)
	}
	// 2h59m on: neither
	if got := due(now.Add(3*time.Hour - time.Minute)); len(got) != 0 {
		t.Fatalf("at 2h59m: %v", got)
	}
	// 6h1m on: both
	if got := due(now.Add(6*time.Hour + time.Minute)); !slices.Equal(got, []string{"every3", "plain"}) {
		t.Fatalf("at 6h1m: %v", got)
	}
	// and a read run then asks the 3-hour one again
	aged("every3", "sk-a", 3*time.Hour+time.Minute)
	aged("plain", "sk-b", 3*time.Hour+time.Minute)
	readKeyRatesDue(t.Context())
	f.Lock()
	asked := slices.Clone(f.asked)
	f.Unlock()
	if !slices.Equal(asked[2:], []string{"sk-a"}) {
		t.Fatalf("asked %v after 3h1m, want sk-a again only", asked)
	}
	// hours kept wrong in the file are dropped on Save
	if err := Save(Provider{ID: "bad", Name: "Bad", Chat: srv.URL + "/v3", Key: "sk-c", TopUpRate: 0.07, RateReadHours: 169}); err != nil {
		t.Fatal(err)
	}
	if p, _ := Find("bad"); p.RateReadHours != 0 {
		t.Fatalf("kept %v", p.RateReadHours)
	}
}

func TestRateReadHoursOK(t *testing.T) {
	for _, h := range []int{0, 1, 3, 6, 168} {
		if e := RateReadHoursOK(h); e != "" {
			t.Errorf("%v: %s", h, e)
		}
	}
	for _, h := range []int{-1, 169} {
		if RateReadHoursOK(h) == "" {
			t.Errorf("%v taken", h)
		}
	}
}
