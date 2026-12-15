package gateway

import (
	"testing"
)

func kinds(input []map[string]any) map[string]int {
	out := map[string]int{}
	for _, it := range input {
		k, _ := it["type"].(string)
		out[k]++
	}
	return out
}

func TestRefusesInput(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   bool
	}{
		{400, `{"error":{"message":"bad response status code 400 (request id: x)","type":"invalid_request_error","param":"input","code":null}}`, true},
		{400, `{"error":{"message":"Invalid 'input[3].id'","type":"invalid_request_error","param":"input[3].id"}}`, true},
		{400, `{"error":{"code":null,"message":"Item with id 'rs_1' not found.","param":null,"type":"invalid_request_error"}}`, true},
		{400, `{"error":{"message":"OpenCode Go: Referenced reasoning item 'rs_18e02568274e11f100000242' was not found or has expired.","type":"invalid_request_error"}}`, true},
		{400, `{"error":{"message":"bad response status code 400","type":"invalid_request_error"}}`, false},
		{400, `{"error":{"message":"Invalid value for 'reasoning.effort'","param":"reasoning.effort"}}`, false},
		{400, `{"error":{"message":"bad","param":"inputs"}}`, false},
		{429, `{"error":{"param":"input"}}`, false},
	} {
		if got := refusesInput(tc.status, []byte(tc.body)); got != tc.want {
			t.Errorf("%d %s: %v", tc.status, tc.body, got)
		}
	}
}
