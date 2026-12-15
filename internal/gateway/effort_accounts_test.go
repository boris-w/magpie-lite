package gateway

import (
	"strings"
	"testing"
)

// freeRefusesHigh is the ChatGPT backend's 400 for a reasoning level the
// account's plan doesn't take.
const freeRefusesHigh = `{"error":{"message":"Unsupported value: 'high' is not supported with the 'gpt-6-luna' model. Supported values are: 'none', 'low', and 'medium'.","type":"invalid_request_error","param":"reasoning.effort","code":"unsupported_value"}}`

// Only a refusal of the reasoning level sent is one: another field's
// value, or another level, isn't.
func TestEffortRefusedWords(t *testing.T) {
	if takes, ok := effortRefused([]byte(freeRefusesHigh), "high"); !ok || strings.Join(takes, ",") != "none,low,medium" {
		t.Fatalf("not read: %v %v", takes, ok)
	}
	for _, c := range []struct{ body, sent string }{
		{freeRefusesHigh, "medium"},
		{`{"error":{"message":"Unsupported value: 'high' is not supported with this model.","param":"text.verbosity","code":"unsupported_value"}}`, "high"},
		{`{"error":{"message":"Unsupported value: 'priority' is not supported with this model.","param":"service_tier","code":"unsupported_value"}}`, "high"},
		{`{"error":{"message":"Invalid 'input[0].content': string too long."}}`, "high"},
		{freeRefusesHigh, ""},
	} {
		if _, ok := effortRefused([]byte(c.body), c.sent); ok {
			t.Errorf("read as a refusal of %q: %s", c.sent, c.body)
		}
	}
	// as a stream's error says it, the message alone
	if takes, ok := effortRefused([]byte("Codex: Unsupported value: 'xhigh' is not supported with the 'gpt-6-luna' model. Supported values are: 'low' and 'medium'."), "xhigh"); !ok || strings.Join(takes, ",") != "low,medium" {
		t.Errorf("message alone not read: %v %v", takes, ok)
	}
	if _, ok := effortRefused([]byte(`{"detail":"reasoning.effort 'high' is not available on your plan"}`), "high"); !ok {
		t.Error("a refusal naming reasoning.effort not read")
	}
	// a relay's, in Chinese, its levels unquoted (@EmotionAurora on X);
	// magpie may have sent max where it names the xhigh it read it as
	for _, sent := range []string{"xhigh", "max"} {
		if takes, ok := effortRefused([]byte(minicodeRefusal), sent); !ok || strings.Join(takes, ",") != "high,low,medium,minimal" {
			t.Errorf("minicode's refusal of %s not read: %v %v", sent, takes, ok)
		}
	}
	if _, ok := effortRefused([]byte(minicodeRefusal), "high"); ok {
		t.Error("read as a refusal of a level it lists")
	}
	if takes, ok := effortRefused([]byte(`{"error":{"message":"invalid reasoning_effort \"max\": expected one of \"low\"|\"medium\"|\"high\""}}`), "max"); !ok || strings.Join(takes, ",") != "low,medium,high" {
		t.Errorf("expected one of not read: %v %v", takes, ok)
	}
}
