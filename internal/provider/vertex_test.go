package provider

import (
	"testing"
)

// A request made for Anthropic's Messages API goes to Vertex AI as
// Anthropic's Vertex SDK sends it: streamed at :streamRawPredict, whole at
// :rawPredict, beta=true dropped, the model out of the body; a count at
// count-tokens:rawPredict with the model kept; anthropic_version added
// unless the body has one, and the rest of the body as it came.
func TestVertexClaudeRequest(t *testing.T) {
	for _, c := range []struct{ path, body, at, want string }{
		{"/v1/messages", `{"model":"claude-opus-5-5","max_tokens":5,"stream":true,"messages":[{"role":"user","content":"<a> & b"}]}`,
			"/publishers/anthropic/models/claude-opus-5-5:streamRawPredict",
			`{"anthropic_version":"vertex-2023-10-16","max_tokens":5,"messages":[{"role":"user","content":"<a> & b"}],"stream":true}`},
		{"/v1/messages?beta=true", `{"model":"claude-sonnet-4-5@20250929","max_tokens":5,"stream":false}`,
			"/publishers/anthropic/models/claude-sonnet-4-5@20250929:rawPredict",
			`{"anthropic_version":"vertex-2023-10-16","max_tokens":5,"stream":false}`},
		{"/v1/messages", `{"model":"claude-haiku-5-5","anthropic_version":"vertex-2099-01-01"}`,
			"/publishers/anthropic/models/claude-haiku-5-5:rawPredict",
			`{"anthropic_version":"vertex-2099-01-01"}`},
		{"/v1/messages/count_tokens?beta=true", `{"model":"claude-opus-5-5","messages":[]}`,
			"/publishers/anthropic/models/count-tokens:rawPredict",
			`{"anthropic_version":"vertex-2023-10-16","messages":[],"model":"claude-opus-5-5"}`},
	} {
		at, b, ok := VertexClaudeRequest(c.path, []byte(c.body))
		if !ok || at != c.at || string(b) != c.want {
			t.Errorf("%s %s: %v %s %s", c.path, c.body, ok, at, b)
		}
	}
	if _, _, ok := VertexClaudeRequest("/v1/messages", []byte(`{"max_tokens":5}`)); ok {
		t.Error("a body with no model was given a path")
	}
}
