package gateway

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/boris-w/magpie-lite/internal/config"
)

const maxBody = 32 << 20

type Server struct {
	store *config.Store
	http  *http.Client
	history
}

func New(store *config.Store) *Server {
	s := &Server{store: store, http: client()}
	s.stats = Stats{Since: time.Now(), Recent: []Call{}}
	return s
}

type configKey struct{}

func snapshot(r *http.Request) *config.Config { return r.Context().Value(configKey{}).(*config.Config) }

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	for _, prefix := range []string{"", "/v1"} {
		mux.HandleFunc("GET "+prefix+"/models", models)
		mux.HandleFunc("GET "+prefix+"/models/{id...}", models)
		mux.HandleFunc("POST "+prefix+"/chat/completions", s.handle(config.Chat))
		mux.HandleFunc("POST "+prefix+"/responses", s.handle(config.Responses))
		mux.HandleFunc("POST "+prefix+"/messages", s.handle(config.Anthropic))
		mux.HandleFunc("POST "+prefix+"/messages/count_tokens", s.handle(config.Anthropic))
	}
	mux.HandleFunc("GET /v1beta/models", models)
	mux.HandleFunc("GET /v1beta/models/{id...}", models)
	mux.HandleFunc("POST /v1beta/models/{call...}", s.handle(config.Gemini))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := s.store.Load()
		wire := config.Chat
		if strings.HasPrefix(r.URL.Path, "/v1beta/") {
			wire = config.Gemini
		} else if strings.Contains(r.URL.Path, "/messages") {
			wire = config.Anthropic
		}
		key := r.Header.Get("x-api-key")
		if method, v, ok := strings.Cut(r.Header.Get("Authorization"), " "); ok && strings.EqualFold(method, "Bearer") {
			key = strings.TrimSpace(v)
		}
		if wire == config.Gemini && key == "" {
			key = r.Header.Get("x-goog-api-key")
			if key == "" {
				key = r.URL.Query().Get("key")
			}
		}
		if subtle.ConstantTimeCompare([]byte(key), []byte(c.GatewayKey)) != 1 {
			writeError(w, wire, 401, "invalid gateway key")
			return
		}
		mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), configKey{}, c)))
	})
}

func models(w http.ResponseWriter, r *http.Request) {
	c := snapshot(r)
	gemini := strings.HasPrefix(r.URL.Path, "/v1beta/")
	id := r.PathValue("id")
	data := []map[string]any{}
	add := func(name, owner string) {
		if id != "" && name != id {
			return
		}
		if gemini {
			data = append(data, geminiModel(name, name))
		} else {
			data = append(data, map[string]any{"id": name, "object": "model", "type": "model", "created": 0, "created_at": "1970-01-01T00:00:00Z", "owned_by": owner, "display_name": name})
		}
	}
	for _, p := range c.Providers {
		if !p.Disabled {
			for _, m := range p.Models {
				add(p.ID+"/"+m, p.ID)
			}
		}
	}
	for _, route := range c.Routes {
		if _, err := c.Resolve(route.Name); err == nil {
			add(route.Name, "magpie-lite")
		}
	}
	if id != "" {
		if len(data) == 0 {
			wire := config.Chat
			if gemini {
				wire = config.Gemini
			}
			writeError(w, wire, 404, "unknown model")
		} else {
			writeJSON(w, 200, data[0])
		}
		return
	}
	if gemini {
		writeJSON(w, 200, map[string]any{"models": data})
		return
	}
	out := map[string]any{"object": "list", "data": data, "has_more": false}
	if len(data) > 0 {
		out["first_id"], out["last_id"] = data[0]["id"], data[len(data)-1]["id"]
	}
	writeJSON(w, 200, out)
}

type input struct {
	wire          config.Protocol
	model         string
	stream, count bool
	body          []byte
	fields        map[string]json.RawMessage
}

func (s *Server) handle(wire config.Protocol) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		in := input{wire: wire, count: strings.HasSuffix(r.URL.Path, "/count_tokens")}
		b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil {
			var limit *http.MaxBytesError
			if errors.As(err, &limit) {
				writeError(w, wire, 413, "request exceeds 32 MiB")
			} else {
				writeError(w, wire, 400, "cannot read request")
			}
			return
		}
		if json.Unmarshal(b, &in.fields) != nil || in.fields == nil {
			writeError(w, wire, 400, "expected a JSON object")
			return
		}
		in.body = b
		if wire == config.Gemini {
			call := r.PathValue("call")
			i := strings.LastIndexByte(call, ':')
			if i <= 0 {
				writeError(w, wire, 400, "expected model:method")
				return
			}
			in.model = call[:i]
			switch call[i+1:] {
			case "generateContent":
			case "streamGenerateContent":
				in.stream = true
			case "countTokens":
				in.count = true
			default:
				writeError(w, wire, 404, "unknown Gemini method")
				return
			}
		} else {
			if json.Unmarshal(in.fields["model"], &in.model) != nil || in.model == "" {
				writeError(w, wire, 400, "model is required")
				return
			}
			if v, ok := in.fields["stream"]; ok && json.Unmarshal(v, &in.stream) != nil {
				writeError(w, wire, 400, "stream must be a boolean")
				return
			}
		}
		targets, err := snapshot(r).Resolve(in.model)
		if err != nil {
			status := 404
			if err == config.ErrAmbiguous {
				status = 400
			}
			if err == config.ErrOffline {
				status = 503
			}
			writeError(w, wire, status, err.Error())
			return
		}
		if in.count {
			if inner := in.fields["generateContentRequest"]; wire == config.Gemini && len(inner) > 0 {
				b = inner
			}
			req, err := parse(wire, b)
			if err != nil {
				writeError(w, wire, 400, "invalid token count request")
				return
			}
			field := "input_tokens"
			if wire == config.Gemini {
				field = "totalTokens"
			}
			w.Header().Set("X-Magpie-Estimated", "true")
			writeJSON(w, 200, map[string]int{field: estimate(req)})
			return
		}
		s.serve(w, r, in, targets)
	}
}

func (in input) outgoing(to config.Protocol, t config.Target) ([]byte, error) {
	if in.wire == to {
		if to == config.Gemini {
			return in.body, nil
		}
		// RawMessage keeps numbers, vendor fields and nested tools intact.
		in.fields["model"], _ = json.Marshal(t.Model)
		return json.Marshal(in.fields)
	}
	if in.wire == config.Responses && carries(in.fields["previous_response_id"]) {
		return nil, errors.New("previous_response_id requires a native Responses provider")
	}
	req, err := parse(in.wire, in.body)
	if err != nil || len(req.Messages) == 0 {
		return nil, errors.New("request has no translatable messages")
	}
	req.Stream = true
	u, _ := url.Parse(t.Provider.BaseURL)
	b := build(to, req, t.Model, u.Hostname())
	if len(b) == 0 {
		return nil, errors.New("cannot translate request")
	}
	return b, nil
}

func retryable(status int) bool {
	switch status {
	case 429, 500, 502, 503, 504, 529:
		return true
	}
	return false
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request, in input, targets []config.Target) {
	call := Call{Time: time.Now(), From: in.wire, Model: in.model, Stream: in.stream}
	var usage Usage
	defer func() { s.record(call, usage) }()
	for i, t := range targets {
		call.Target = t.ID()
		call.Attempts = i + 1
		call.To = t.Provider.Wire(in.wire)
		next := i+1 < len(targets)
		body, err := in.outgoing(call.To, t)
		if err != nil {
			call.Status = writeError(w, in.wire, 400, err.Error())
			return
		}
		path := endpoint(call.To, t.Model, in.stream || call.To != in.wire)
		res, err := s.send(r.Context(), t.Provider, call.To, path, body, r.Header)
		if err != nil {
			if r.Context().Err() != nil {
				call.Status = 499
				return
			}
			if next {
				continue
			}
			call.Status = writeError(w, in.wire, 502, t.Provider.ID+": upstream connection failed")
			return
		}
		if res.StatusCode < 200 || res.StatusCode >= 300 {
			res.Body.Close()
			status := res.StatusCode
			if next && retryable(status) {
				continue
			}
			if status < 400 {
				status = 502
			}
			if v := res.Header.Get("Retry-After"); v != "" {
				w.Header().Set("Retry-After", v)
			}
			// Vendor errors sometimes include the API key or original prompt.
			msg := fmt.Sprintf("%s: upstream HTTP %d (%s)", t.Provider.ID, res.StatusCode, http.StatusText(res.StatusCode))
			call.Status = writeError(w, in.wire, status, msg)
			return
		}
		// Once an upstream accepted the request there is no replay, even
		// when the stream is interrupted or a client disconnects.
		defer res.Body.Close()
		if res.StatusCode == http.StatusNoContent || strings.HasPrefix(strings.ToLower(res.Header.Get("Content-Type")), "text/html") {
			call.Status = writeError(w, in.wire, 502, "expected a model reply; check the provider API base URL")
			return
		}
		if call.To == in.wire {
			call.Status = relay(w, res, call.To, &usage)
		} else {
			call.Status = translate(w, res, in, call.To, &usage)
		}
		if r.Context().Err() != nil {
			call.Status = 499
		}
		return
	}
}
