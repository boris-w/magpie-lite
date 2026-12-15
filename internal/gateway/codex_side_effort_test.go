package gateway

import (
	"testing"
)

const effortRequiredBody = `{"error":{"message":"Reasoning effort is required for this model","type":"invalid_request_error","param":"reasoning.effort"}}`

func TestEffortRequiredWords(t *testing.T) {
	for _, m := range []string{
		"Reasoning effort is required for this model",
		"Missing required parameter: 'reasoning.effort'.",
		"This model requires a reasoning effort",
		"reasoning_effort is mandatory",
		"Reasoning is mandatory for this endpoint and cannot be disabled.",
		"reasoning cannot be disabled for this model",
	} {
		if !effortRequired.MatchString(m) {
			t.Errorf("%q not read as an effort required", m)
		}
	}
	for _, m := range []string{
		"Unsupported parameter: 'reasoning.effort' is not supported with this model.",
		"Reasoning effort 'none' is not supported for this model. Supported values are: 'low', 'medium', 'high'.",
		"max_output_tokens is too large",
		"This model does not support reasoning",
	} {
		if effortRequired.MatchString(m) {
			t.Errorf("%q read as an effort required", m)
		}
	}
}
