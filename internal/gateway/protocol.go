package gateway

import (
	"encoding/json"
	"net/http"

	"github.com/boris-w/magpie-lite/internal/config"
)

func parse(proto config.Protocol, body []byte) (*Request, error) {
	switch proto {
	case config.Chat:
		return parseChat(body)
	case config.Responses:
		return parseResponses(body)
	case config.Gemini:
		return parseGemini(body)
	}
	return parseAnthropic(body)
}

func build(proto config.Protocol, r *Request, model, host string) []byte {
	switch proto {
	case config.Chat:
		return buildChat(r, model, host, false)
	case config.Gemini:
		return buildGemini(r)
	case config.Responses:
		return buildResponses(r, model, false)
	}
	return buildAnthropic(r, model)
}

func decoder(proto config.Protocol) func(data string, emit func(Event)) error {
	switch proto {
	case config.Gemini:
		return new(geminiDecoder).decode
	case config.Chat:
		d := &chatDecoder{}
		return d.decode
	case config.Responses:
		d := &responsesDecoder{}
		return d.decode
	}
	return decodeAnthropic
}

type streamEncoder interface {
	event(Event)
	finish()
}

func encoder(proto config.Protocol, w *sseWriter, model string) streamEncoder {
	switch proto {
	case config.Chat:
		return &chatEncoder{w: w, model: model}
	case config.Responses:
		return &responsesEncoder{w: w, model: model}
	case config.Gemini:
		return &geminiEncoder{w: w, model: model}
	}
	return &anthropicEncoder{w: w, model: model}
}

func render(proto config.Protocol, res Result, model string) []byte {
	switch proto {
	case config.Chat:
		return renderChat(res, model)
	case config.Responses:
		return renderResponses(res, model)
	case config.Gemini:
		return renderGemini(res, model)
	}
	return renderAnthropic(res, model)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// writeError answers in the client's own error shape.
func writeError(w http.ResponseWriter, proto config.Protocol, status int, msg string) int {
	typ := "api_error"
	switch {
	case status == 400:
		typ = "invalid_request_error"
	case status == 401:
		typ = "authentication_error"
	case status == 403:
		typ = "permission_error"
	case status == 404:
		typ = "not_found_error"
	case status == 429:
		typ = "rate_limit_error"
	case status == 529:
		typ = "overloaded_error"
	}
	var v any
	switch proto {
	case config.Anthropic:
		v = map[string]any{"type": "error", "error": map[string]any{"type": typ, "message": msg}}
	case config.Gemini:
		st := map[int]string{400: "INVALID_ARGUMENT", 401: "UNAUTHENTICATED", 403: "PERMISSION_DENIED", 404: "NOT_FOUND",
			429: "RESOURCE_EXHAUSTED", 500: "INTERNAL", 502: "UNAVAILABLE", 503: "UNAVAILABLE", 529: "UNAVAILABLE"}[status]
		if st == "" {
			st = "UNKNOWN"
		}
		v = map[string]any{"error": map[string]any{"code": status, "message": msg, "status": st}}
	default:
		v = map[string]any{"error": map[string]any{"message": msg, "type": typ, "code": nil, "param": nil}}
	}
	writeJSON(w, status, v)
	return status
}

// estimate is a token count from sizes, for clients that ask before sending.
func estimate(req *Request) int {
	n := len(req.System)
	for _, m := range req.Messages {
		for _, p := range m.Parts {
			n += len(p.Text) + len(p.Args) + len(p.Name)
		}
	}
	for _, t := range req.Tools {
		n += len(t.Name) + len(t.Description) + len(t.Schema)
	}
	return (n + 3) / 4
}
