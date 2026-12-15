package gateway

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

const copilotInputEnumRefusal = `{"error":{"message":"Copilot: Invalid value: 'other'. Supported values are: 'additional_tools', 'agent_message', 'apply_patch_call', 'message', 'reasoning', and 'web_search_call'.","param":"input[1].type"}}`

func TestCodexOtherItemsNotSentToVendors(t *testing.T) {
	const body = `{"model":"m1","reasoning":{"effort":"low"},"input":[{"type":"message","role":"user","content":"keep other as text"},{"type":"other"},{"type":"configuration_update","reasoning":{"effort":"high"}},{"type":"function_call","name":"exec","call_id":"c1","arguments":"{\"type\":\"other\"}"}]}`
	vendor := provider.Provider{Responses: "https://relay.example/v1"}
	for _, compact := range []bool{false, true} {
		got := forVendor(vendor, []byte(body), compact)
		var q struct {
			Input     []map[string]any `json:"input"`
			Reasoning map[string]any   `json:"reasoning"`
		}
		if err := json.Unmarshal(got, &q); err != nil {
			t.Fatal(err)
		}
		if len(q.Input) != 2 || q.Input[0]["content"] != "keep other as text" || q.Input[1]["arguments"] != `{"type":"other"}` || q.Reasoning["effort"] != "high" {
			t.Errorf("compact %t: vendor received %s", compact, got)
		}
	}
	for _, p := range []provider.Provider{
		{Responses: "https://api.openai.com/v1"},
	} {
		if got := forVendor(p, []byte(body), false); string(got) != body {
			t.Errorf("OpenAI received a changed history: %s", got)
		}
	}
	for _, body := range []string{
		`{"input":[{"type":"message","role":"user","content":"other"}]}`,
		`{"input":[{"type":"function_call","name":"other","arguments":"{\"type\":\"other\"}"}]}`,
	} {
		if got := forVendor(vendor, []byte(body), false); string(got) != body {
			t.Errorf("ordinary text or call changed: %s", got)
		}
	}
	// With no other OpenAI-only field, the fast scan must still find the item
	if got := forVendor(vendor, []byte(`{"input":[{"type":"other"}]}`), false); string(got) != `{"input":[]}` {
		t.Errorf("other-only input: %s", got)
	}
}

func TestCodexOtherHistoryReachesVendorOnFirstTry(t *testing.T) {
	f := &fake{t: t, reply: wholeSummary(provider.Responses)}
	f.refuse = func(b []byte) (int, string) {
		if strings.Contains(string(b), `"type":"other"`) {
			return http.StatusBadRequest, copilotInputEnumRefusal
		}
		return 0, ""
	}
	setup(t, provider.Responses, f)
	code, body := post(t, "/v1/responses", `{"model":"fake/m1","stream":true,"input":[{"type":"message","role":"user","content":"hello"},{"type":"other"}]}`)
	if code != 200 || f.calls != 1 || strings.Contains(string(f.got), `"type":"other"`) {
		t.Fatalf("status %d, %d calls, sent %s, reply %s", code, f.calls, f.got, body)
	}
}
