package gateway

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

// zenDeprecated is OpenCode Zen's answer to a request for exo-free, as it
// was on 2026-10-10 (HTTP/2 410, content-type: application/json), while
// its /zen/v1/models still listed exo-free (MOMO on Discord).
const zenDeprecated = `{"type":"error","error":{"type":"ModelDeprecated","message":"Model exo-free has been deprecated."},"metadata":{"model":"exo-free"}}`

// zenUnsupported is OpenCode Zen's answer to a request for glm-5-free, a
// free model it had stopped serving, as it was on 2026-10-10 (HTTP 401,
// application/json), with the public key (Jeremy.Zhou on Discord: models
// no longer free should leave the list).
const zenUnsupported = `{"type":"error","error":{"type":"ModelError","message":"Model glm-5-free is not supported"}}`

func listedModels(t *testing.T, s *Server) []string {
	t.Helper()
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/v1/models", nil))
	var got struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("/v1/models: %v %s", err, rec.Body.String())
	}
	var ids []string
	for _, m := range got.Data {
		ids = append(ids, m.ID)
	}
	return ids
}

func TestRetiredWords(t *testing.T) {
	for _, c := range []struct {
		status int
		body   string
		want   bool
	}{
		{410, zenDeprecated, true},
		{404, `{"error":{"message":"The model text-davinci-003 has been deprecated","type":"invalid_request_error","code":"model_not_found"}}`, true},
		{400, `{"error":{"message":"max_tokens is deprecated, use max_completion_tokens"}}`, false},
		{410, `{"error":{"message":"gone"}}`, false},
		{429, zenDeprecated, false},
		{401, zenUnsupported, true},
		// Zen's own words for a bad key, and for a model served on another API
		{401, `{"type":"error","error":{"type":"AuthError","message":"Invalid API key."}}`, false},
		{401, `{"type":"error","error":{"type":"ModelError","message":"Model grok-4.7 is not supported for format anthropic"}}`, false},
		{403, zenUnsupported, false},
		{401, `Model glm-5-free is not supported`, true},
		// as the gateway holds it, put in its own words
		{401, `{"error":{"code":null,"message":"OpenCode Zen Free: Model glm-5-free is not supported","param":null,"type":"authentication_error"}}`, true},
		{401, `Model grok-4.7 is not supported for format anthropic`, false},
		{401, `Invalid API key.`, false},
		// the safety filter's refusal, whatever its message says of the
		// model, is about the request (#3274)
		{400, `{"error":{"type":"invalid_request_error","code":"cyber_policy","message":"This request was flagged by our safety filter. The model m1 is retired.","param":null}}`, false},
		{400, `{"error":{"code":"content_filter","message":"The model m1 has been deprecated."}}`, false},
		{400, `{"error":{"type":"invalid_request_error","code":"model_deprecated","message":"The model m1 is retired."}}`, true},
		// OpenCode Go's, to AlanWu-lab (plugins#1818)
		{410, goHungergDeprecated, true},
		{400, goHy4NotIncluded, true},
		{400, `{"error":{"message":"OpenCode Go: Model hy4-flash-free isn't included in OpenCode Go. See the models it includes at ... — OpenCode Go doesn't serve hy4-flash-free: pick a model the OpenCode Go provider lists"}}`, true},
		{429, goHy4NotIncluded, false},
		{400, `{"error":{"message":"tools aren't included in this request"}}`, false},
	} {
		if got := modelRetired(c.status, []byte(c.body)); got != c.want {
			t.Errorf("modelRetired(%d, %s) = %v", c.status, c.body, got)
		}
	}
}
