package usage

import (
	"testing"
)

// FormatCost stays in dollars unless cny is asked for and a usable rate is
// given; it keeps the same 0/2/3-decimal rule either currency, and a rate
// that's missing or non-positive falls back to USD rather than hiding the
// number or dividing by zero.
func TestFormatCost(t *testing.T) {
	for _, c := range []struct {
		amount   float64
		currency string
		rate     float64
		want     string
	}{
		{0.019, "usd", 0, "$0.019"},
		{1.23, "usd", 0, "$1.23"},
		{123, "usd", 0, "$123"},
		{0.019, "cny", 7.2, "¥0.137"},
		{1.23, "cny", 7.2, "¥8.86"},
		{123, "cny", 7.2, "¥886"},
		{1.23, "cny", 0, "$1.23"},   // no rate: stays USD
		{1.23, "cny", -1, "$1.23"},  // a bad rate: stays USD
		{1.23, "eur", 7.2, "$1.23"}, // any other currency: USD
	} {
		if got := FormatCost(c.amount, c.currency, c.rate); got != c.want {
			t.Errorf("FormatCost(%v, %q, %v) = %q, want %q", c.amount, c.currency, c.rate, got, c.want)
		}
	}
}

// A client named by an HTTP library, a runtime or an SDK is no agent
// (theforeveriris on X), as AgentOf names it from its User-Agent; an
// agent's or an app's own name is not one.
func TestIsLibrary(t *testing.T) {
	for _, ua := range []string{"curl/8.7.1", "Bun/1.4.2", "python-httpx/0.28.1", "Go-http-client/1.1", "node-fetch/1.0",
		"undici", "axios/1.7.2", "okhttp/4.12.0", "python-requests/2.32.3", "Python/3.12 aiohttp/3.10.5",
		"OpenAI/Python 1.54.0", "AsyncOpenAI/Python 1.54.0", "Anthropic/JS 0.32.1"} {
		if a := AgentOf(ua); !IsLibrary(a) {
			t.Errorf("%q (%q) is not a library", ua, a)
		}
	}
	for _, ua := range []string{"SillyTavern/1.12", "MyApp/2.0 (Linux)", "Mozilla/5.0 (Macintosh)", ""} {
		if a := AgentOf(ua); IsLibrary(a) {
			t.Errorf("%q (%q) is a library", ua, a)
		}
	}
}

func TestBrowserUserAgentNeedsAnAgentName(t *testing.T) {
	old := Agents
	Agents = func() []Known { return []Known{{ID: "test-editor", Names: []string{"test-editor"}}} }
	t.Cleanup(func() { Agents = old })
	for ua, want := range map[string]string{
		"Mozilla/5.0 (Macintosh) AppleWebKit/537.36 Chrome/144 Safari/537.36": "other",
		"Mozilla/5.0 (test-editor/2)":                                         "other",
		"Mozilla/5.0 (Macintosh) test-editor/2":                               "test-editor",
		"MyApp/2.0 (Linux)":                                                   "MyApp",
	} {
		if got := AgentOf(ua); got != want {
			t.Errorf("AgentOf(%q) = %q, want %q", ua, got, want)
		}
	}
}
