package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/usage"
)

// OpenAI's safety filter refusing a Codex turn, as the ChatGPT backend said
// it to Koohoko (#248): a 400 invalid_request_error with code bio_policy.
const bioPolicy = `{"error":{"type":"invalid_request_error","code":"bio_policy","message":"This content was flagged for possible biological risk. If this seems wrong, try rephrasing your request.","param":null}}`

// A keyed Anthropic provider with two keys in order, asked by Codex over a
// stream: Claude's stop_reason "refusal" on the first key, with nothing
// said, is answered by the second, both tries on the Routing page.
func TestClaudeRefusalMovesToNextKey(t *testing.T) {
	fresh(t)
	var keys []string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.ReadAll(r.Body)
		k := r.Header.Get("x-api-key") + r.Header.Get("Authorization")
		keys = append(keys, k)
		w.Header().Set("Content-Type", "text/event-stream")
		if strings.Contains(k, "k1") {
			io.WriteString(w, anthropicRefusal)
			return
		}
		io.WriteString(w, anthropicAnswer)
	}))
	defer up.Close()
	if err := provider.Save(provider.Provider{ID: "a", Name: "A", Models: []string{"m"}, Anthropic: up.URL, Routing: provider.Ordered,
		Key: "k1", Keys: []provider.KeyAccount{{Key: "k2"}}}); err != nil {
		t.Fatal(err)
	}
	s := New()
	code, body := sendTo(s, "/v1/responses", `{"model":"a/m","stream":true,"input":[{"role":"user","content":[{"type":"input_text","text":"hi"}]}]}`)
	if code != 200 || !strings.Contains(body, "from b") || len(keys) != 2 {
		t.Fatalf("status %d: %s (keys %v)", code, body, keys)
	}
	r := lastRoute(s)
	if len(r.Tries) != 2 || r.Tries[0].Fail != failRefused || r.Tries[0].Rest != nil || r.Tries[1].Status != 200 {
		t.Fatalf("tries: %+v", r.Tries)
	}
	recs := usage.Load(time.Time{})
	if len(recs) != 2 || recs[0].ProviderKeyID != provider.KeyID("k1") || recs[1].ProviderKeyID != provider.KeyID("k2") {
		t.Fatalf("refusal and answer must keep their own keys: %+v", recs)
	}
}

// Which errors are the safety filter's, and which are the request's own.
func TestPolicyRefusalShapes(t *testing.T) {
	for body, want := range map[string]bool{
		bioPolicy: true,
		`{"type":"invalid_request_error","code":"bio_policy","message":"flagged"}`:                                                           true,
		`{"error":{"code":"cyber_policy","message":"x"}}`:                                                                                    true,
		`{"error":{"code":"content_filter","message":"The response was filtered","innererror":{"code":"ResponsibleAIPolicyViolation"}}}`:     true,
		`{"error":{"code":"invalid_prompt","message":"Invalid prompt: your prompt was flagged as potentially violating our usage policy."}}`: true,
		`{"error":{"code":"invalid_prompt","message":"Invalid prompt: missing field"}}`:                                                      false,
		`{"error":{"type":"invalid_request_error","message":"max_tokens: too large"}}`:                                                       false,
		`not json`: false,
	} {
		if _, got := policyRefusal([]byte(body)); got != want {
			t.Errorf("%s: %v", body, got)
		}
	}
}
