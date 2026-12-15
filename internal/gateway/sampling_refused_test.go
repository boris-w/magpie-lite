package gateway

import (
	"slices"
	"testing"
)

// copilotTemperatureRefusal is the reporter's error, word for word
// (plugins#2053, AlanWu-lab's app.log: "Copilot: Unsupported parameter:
// 'temperature' is not supported with this model."), in the envelope
// Copilot's API gives an error in.
const copilotTemperatureRefusal = `{"error":{"message":"Unsupported parameter: 'temperature' is not supported with this model."}}`

func TestRefusedSamplingNamesTheField(t *testing.T) {
	request := []byte(`{"model":"gpt-5-mini","temperature":0.2,"top_p":0.9,"store":false}`)
	for _, tt := range []struct {
		name, reply string
		status      int
		body        []byte
		want        []string
	}{
		{"copilot-auto", copilotTemperatureRefusal, 400, request, []string{"temperature"}},
		{"openai-coded", `{"error":{"message":"Unsupported parameter: 'temperature' is not supported with this model.","type":"invalid_request_error","param":"temperature","code":"unsupported_parameter"}}`, 400, request, []string{"temperature"}},
		{"top-p", `{"error":{"message":"Unsupported parameter: 'top_p' is not supported with this model."}}`, 400, request, []string{"top_p"}},
		// a value's refusal names the field but takes it: it goes back as it came
		{"value", `{"error":{"message":"Unsupported value: 'temperature' does not support 0.2 with this model.","type":"invalid_request_error","param":"temperature","code":"unsupported_value"}}`, 400, request, nil},
		// unless the default is the one value it takes: without the
		// field the model runs at it (#7867)
		{"only-default", `{"error":{"message":"Unsupported value: 'temperature' does not support 0.2 with this model. Only the default (1) value is supported.","type":"invalid_request_error","param":"temperature","code":"unsupported_value"}}`, 400, request, []string{"temperature"}},
		{"not-sent", copilotTemperatureRefusal, 400, []byte(`{"model":"gpt-5-mini"}`), nil},
		{"rate-limit", copilotTemperatureRefusal, 429, request, nil},
		{"optional-field", `{"error":{"message":"Unsupported parameter: 'store' is not supported with this model."}}`, 400, request, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := refusedSampling(tt.status, []byte(tt.reply), tt.body); !slices.Equal(got, tt.want) {
				t.Errorf("refused %v, want %v", got, tt.want)
			}
			// never remembered for the provider as an optional field is
			if got := refusedOptional(tt.status, []byte(tt.reply), tt.body); slices.Contains(got, "temperature") || slices.Contains(got, "top_p") {
				t.Errorf("optional fields %v name a sampling field", got)
			}
		})
	}
}

// The same refusal to a request relayed on Claude's API is asked once more
// without the sampling parameters (samplingDeprecated), as Claude's own
// "is deprecated for this model" is.
func TestSamplingNotSupportedWithThisModel(t *testing.T) {
	for _, msg := range []string{
		"Unsupported parameter: 'temperature' is not supported with this model.",
		"`temperature` is deprecated for this model.",
		"`top_p` is not supported for this model.",
	} {
		if !samplingDeprecated.MatchString(msg) {
			t.Errorf("%q not read as a sampling refusal", msg)
		}
	}
	for _, msg := range []string{
		"Unsupported value: 'temperature' does not support 0.2 with this model.",
		"The model 'temperature-1' is not supported.",
	} {
		if samplingDeprecated.MatchString(msg) {
			t.Errorf("%q read as a sampling refusal", msg)
		}
	}
}
