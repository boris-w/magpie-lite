package provider

import (
	"testing"
	"time"

	"github.com/yetone/magpie/internal/settings"
)

// The API a call went out on, as its record's Endpoint says it: the
// agent's path, or the one after " → " when magpie translated it
// (gateway's endpointOf), Gemini's with its model and ?alt=sse.
func TestEndpointCalled(t *testing.T) {
	for path, want := range map[string]Protocol{
		"/v1/chat/completions":                        Chat,
		"/chat/completions":                           Chat,
		"/v1/responses":                               Responses,
		"/backend-api/codex/responses":                Responses,
		"/v1/responses/compact":                       Responses,
		"/v1/messages":                                Anthropic,
		"/v1/messages?beta=true":                      Anthropic,
		"/v1beta/models/gemini-3-pro:generateContent": Gemini,
		"/v1beta/models/gemini-3-pro:streamGenerateContent?alt=sse":                 Gemini,
		"/v1/messages → /v1/chat/completions":                                       Chat,
		"/v1/chat/completions → /models/gemini-3-pro:streamGenerateContent?alt=sse": Gemini,
		"/v1/responses → /v1/messages":                                              Anthropic,
		// the API is the one after the arrow, a query before it cut off
		// with the rest of what the agent asked
		"/v1beta/models/gemini-3-pro:generateContent?alt=sse → /v1/chat/completions": Chat,
		"/v1/messages/count_tokens": "",
		"/v1/embeddings":            "",
		"/v1/images/generations":    "",
		"/api/chat":                 "",
		"":                          "",
	} {
		if got := EndpointCalled(path); got != want {
			t.Errorf("%q: %q, want %q", path, got, want)
		}
	}
}

// Routing by price prices a model at the rate of the API it is best asked
// on there (Native), else the first the provider has, a call being priced
// before it goes out.
func TestPriceAtTakesTheEndpointRate(t *testing.T) {
	keyRateHome(t)
	if err := Save(Provider{ID: "router", Name: "Router", Gemini: "https://router.example/v1beta", Key: "sk-plain", Models: []string{"sol"}, PriceRate: 0.8,
		EndpointPriceRates: map[string]float64{"gemini": 0.5}}); err != nil {
		t.Fatal(err)
	}
	p, _ := Find("router")
	if ep := p.pricedEndpoint("sol"); ep != Gemini {
		t.Fatalf("pricedEndpoint: %q", ep)
	}
	if pr, ok := p.PriceAt(settings.Load(), "sol", time.Time{}); !ok || !near(pr.Input, 1) {
		t.Fatalf("PriceAt: %+v %v, want $1 in", pr, ok)
	}
}

// EndpointRater names an API only where its provider prices it apart, so
// every other call is priced, and cached, as it was.
func TestEndpointRater(t *testing.T) {
	keyRateHome(t)
	if err := Save(Provider{ID: "router", Name: "Router", Chat: "https://router.example/v1", Gemini: "https://router.example/v1beta", Key: "sk",
		EndpointPriceRates: map[string]float64{"gemini": 0.5}}); err != nil {
		t.Fatal(err)
	}
	if err := Save(Provider{ID: "plain", Name: "Plain", Chat: "https://plain.example/v1", Gemini: "https://plain.example/v1beta", Key: "sk"}); err != nil {
		t.Fatal(err)
	}
	of := EndpointRater()
	for _, c := range []struct{ id, path, want string }{
		{"router", "/v1beta/models/sol:streamGenerateContent?alt=sse", "gemini"},
		{"router", "/v1/chat/completions → /models/sol:generateContent", "gemini"},
		{"router", "/v1/chat/completions", ""},
		{"plain", "/v1beta/models/sol:generateContent", ""},
		{"gone", "/v1beta/models/sol:generateContent", ""},
		{"router", "", ""},
	} {
		if got := of(c.id, c.path); got != c.want {
			t.Errorf("%s %q: %q, want %q", c.id, c.path, got, c.want)
		}
	}
}
