package provider

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCommandCodeKeyBalanceSharesPlanCache(t *testing.T) {
	const key = "cmd-balance-cache-4774"
	cmdKeyPlans.Lock()
	cmdKeyPlans.m[key] = cmdSeen{plan: "individual-goat-monthly", at: time.Now()}
	cmdKeyPlans.Unlock()
	defer func() {
		cmdKeyPlans.Lock()
		delete(cmdKeyPlans.m, key)
		cmdKeyPlans.Unlock()
	}()
	var subscriptions atomic.Int32
	old := http.DefaultClient.Transport
	http.DefaultClient.Transport = cmdBalanceTransport(func(r *http.Request) (*http.Response, error) {
		status, body := http.StatusOK, `{"credits":{"monthlyCredits":41.2,"purchasedCredits":5,"freeCredits":0}}`
		if r.URL.Host != "api.commandcode.ai" {
			t.Errorf("unexpected host: %s", r.URL)
		}
		switch r.URL.Path {
		case "/alpha/billing/subscriptions":
			subscriptions.Add(1)
			status, body = http.StatusServiceUnavailable, `{"error":"fixture unavailable"}`
		case "/alpha/billing/credits":
		default:
			t.Errorf("unexpected path: %s", r.URL)
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})
	t.Cleanup(func() { http.DefaultClient.Transport = old })
	p := Provider{ID: "commandcode", Key: key, Chat: "https://api.commandcode.ai/provider/v1"}
	for _, stale := range []bool{false, true} {
		if stale {
			cmdKeyPlans.Lock()
			seen := cmdKeyPlans.m[key]
			seen.at = time.Now().Add(-11 * time.Minute)
			cmdKeyPlans.m[key] = seen
			cmdKeyPlans.Unlock()
		}
		if amount, ok, err := Balance(context.Background(), p); !ok || err != nil || amount != "$5.00" {
			t.Errorf("cached units lost, stale=%v: %q %v %v", stale, amount, ok, err)
		}
	}
	if got := subscriptions.Load(); got != 1 {
		t.Errorf("subscription reads %d, want one refresh after the cached period", got)
	}
}

type cmdBalanceTransport func(*http.Request) (*http.Response, error)

func (f cmdBalanceTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
