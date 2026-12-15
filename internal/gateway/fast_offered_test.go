package gateway

import (
	"testing"
)

// openAITierRefusal is how OpenAI's API turns a service tier away that the
// model doesn't serve (11-18: Ultrafast on GPT-6 Sol), and how a relay in
// front of it passes that on.
const openAITierRefusal = `{"error":{"message":"Invalid service_tier argument","type":"invalid_request_error","param":null,"code":null}}`

func TestTierValueRefused(t *testing.T) {
	for _, c := range []struct {
		status int
		body   string
		want   bool
	}{
		{400, openAITierRefusal, true},
		{400, `{"error":{"message":"Invalid value: 'priority'. Supported values are: 'auto' and 'default'.","param":"service_tier","code":"invalid_value"}}`, true},
		{422, `{"detail":[{"loc":["body","service_tier"],"msg":"Input should be 'auto' or 'default'","type":"literal_error"}]}`, true},
		{400, `{"error":{"message":"service_tier priority is not available for this model"}}`, true},
		{400, `{"error":{"message":"'priority' is not supported for 'service_tier' on this model"}}`, true},
		{400, `{"error":{"message":"服务等级不支持"}}`, true},
		{400, `service_tier is not supported`, true},
		// another field, or no refusal of the tier
		{400, `{"error":{"message":"Unsupported value: 'temperature' does not support 0.2 with this model.","param":"temperature","code":"unsupported_value"}}`, false},
		{422, `{"detail":[{"loc":["body","temperature"],"msg":"service_tier is invalid","type":"value_error"}]}`, false},
		{400, `{"error":{"message":"Your input is too long"}}`, false},
		{400, `{"error":{"message":"the model gpt-6.2-astra does not exist"}}`, false},
		{429, openAITierRefusal, false},
		{500, openAITierRefusal, false},
	} {
		if got := tierValueRefused(c.status, []byte(c.body)); got != c.want {
			t.Errorf("%d %s: %v, want %v", c.status, c.body, got, c.want)
		}
	}
}
