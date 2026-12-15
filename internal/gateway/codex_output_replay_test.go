package gateway

import (
	"encoding/json"
	"slices"
	"testing"
)

// A request magpie builds again for a Responses upstream asks for output
// token replay only of OpenAI's API and the ChatGPT backend.
func TestResponsesOutputReplayOnlyToOpenAI(t *testing.T) {
	r, err := parseResponses([]byte(`{"model":"m","input":"hi","reasoning":{"effort":"low"},"include":["reasoning.encrypted_content","output.encrypted_content"]}`))
	if err != nil {
		t.Fatal(err)
	}
	for host, want := range map[string][]string{
		"api.githubcopilot.com": {"reasoning.encrypted_content"},
		"relay.example":         {"reasoning.encrypted_content"},
		"api.x.ai":              {"reasoning.encrypted_content"},
		"api.openai.com":        {"reasoning.encrypted_content", "output.encrypted_content"},
		"chatgpt.com":           {"reasoning.encrypted_content", "output.encrypted_content"},
	} {
		var q struct {
			Include []string `json:"include"`
		}
		json.Unmarshal(buildResponses(r, "m", host, false), &q)
		if !slices.Equal(q.Include, want) {
			t.Errorf("%s: include %q, want %q", host, q.Include, want)
		}
	}
}
