package gateway

import (
	"slices"
	"testing"

	"github.com/tidwall/gjson"
)

// A name already offered keeps its first definition: the request's own,
// then the earliest message's. A system message with content and tools
// keeps its place and words.
func TestMessageToolsFirstDefinitionWins(t *testing.T) {
	body := `{"model":"m","messages":[
		{"role":"system","content":"base"},
		{"role":"user","content":"hi"},
		{"role":"system","content":"note","tools":[{"type":"function","function":{"name":"a","description":"again"}},{"type":"function","function":{"name":"b","description":"first b"}}]},
		{"role":"developer","tools":[{"type":"function","function":{"name":"b","description":"second b"}}]},
		{"role":"user","content":"go"}],
		"tools":[{"type":"function","function":{"name":"a","description":"own"}}]}`
	req, err := parseChat([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, tl := range req.Tools {
		got = append(got, tl.Name+":"+tl.Description)
	}
	if want := []string{"a:own", "b:first b"}; !slices.Equal(got, want) {
		t.Errorf("tools %v, want %v", got, want)
	}
	if req.System != "base\n\nnote" {
		t.Errorf("system %q", req.System)
	}
	lifted := string(liftMessageTools([]byte(body)))
	if n := len(gjson.Get(lifted, "messages").Array()); n != 4 {
		t.Errorf("%d messages, want 4 (the tools-only one left out): %s", n, lifted)
	}
	if m := gjson.Get(lifted, "messages.2"); m.Get("content").String() != "note" || m.Get("tools").Exists() {
		t.Errorf("the system message with content: %s", m.Raw)
	}
	// a request without message tools is as it came
	plain := `{"model":"m","messages":[{"role":"user","content":"hi"}],"tools":[{"type":"function","function":{"name":"a"}}]}`
	if out := string(liftMessageTools([]byte(plain))); out != plain {
		t.Errorf("changed: %s", out)
	}
}
