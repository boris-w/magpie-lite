package gateway

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/tidwall/gjson"
	"github.com/yetone/magpie/internal/provider"
)

// Usage.chat tells searches as magpie_searches beside magpie_deferred,
// leaves it out at zero, and never in the context counts; a relayed
// usage's count is told as searchTally reads it.
func TestChatUsageTellsSearches(t *testing.T) {
	u := Usage{Input: 10, Output: 3, searches: 3, Deferred: &Usage{Input: 7, Output: 1}}
	m := u.chat()
	if m["magpie_searches"] != 3 || m["prompt_tokens"] != 10 || m["magpie_deferred"] == nil {
		t.Fatalf("Usage.chat() = %v", m)
	}
	if _, ok := (Usage{Input: 10}).chat()["magpie_searches"]; ok {
		t.Fatal("Usage.chat() told magpie_searches with no search")
	}
	for raw, want := range map[string]string{
		`{"prompt_tokens":1,"magpie_searches":2}`:   `{"prompt_tokens":1,"magpie_searches":2}`,
		`{"prompt_tokens":1,"magpie_searches":0}`:   `{"prompt_tokens":1}`,
		`{"prompt_tokens":1,"magpie_searches":-3}`:  `{"prompt_tokens":1}`,
		`{"prompt_tokens":1,"magpie_searches":"2"}`: `{"prompt_tokens":1,"magpie_searches":2}`,
		`{"prompt_tokens":1}`:                       `{"prompt_tokens":1}`,
	} {
		out, _ := tidyUsage(json.RawMessage(raw))
		var got, w map[string]any
		json.Unmarshal(out, &got)
		json.Unmarshal([]byte(want), &w)
		if fmt.Sprint(got) != fmt.Sprint(w) {
			t.Errorf("tidyUsage(%s) = %s, want %s", raw, out, want)
		}
		var tally searchTally
		tally.see(provider.Chat, []byte(`{"usage":`+raw+`}`))
		if n := int(gjson.GetBytes(out, "magpie_searches").Int()); n != tally.count() {
			t.Errorf("tidyUsage(%s) told %d searches, magpie booked %d", raw, n, tally.count())
		}
	}
}
