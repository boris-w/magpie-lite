package gateway

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/boris-w/magpie-lite/internal/config"
)

func makeRequest(s *Server, path, body string) *http.Request {
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+s.store.Load().GatewayKey)
	return req
}
func send(t *testing.T, s *Server, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, makeRequest(s, path, body))
	return w
}
func local(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	up := httptest.NewServer(handler)
	t.Cleanup(up.Close)
	return up.URL
}

func TestAliasFallback(t *testing.T) {
	for _, code := range []int{400, 401, 403, 404, 408, 422, 429, 500, 501, 502, 503, 504, 529} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			var seen atomic.Int32
			a := local(t, func(w http.ResponseWriter, r *http.Request) {
				b, _ := io.ReadAll(r.Body)
				if !strings.Contains(string(b), `"model":"first"`) || r.URL.Path != "/v1/chat/completions" {
					t.Errorf("unexpected primary %s %s", r.URL.Path, b)
				}
				w.Header().Set("Retry-After", "3")
				w.WriteHeader(code)
				io.WriteString(w, `{"error":{"message":"private-vendor-text"}}`)
			})
			b := local(t, func(w http.ResponseWriter, r *http.Request) {
				seen.Add(1)
				b, _ := io.ReadAll(r.Body)
				if !strings.Contains(string(b), `"model":"second"`) || r.URL.Path != "/v1/messages" {
					t.Errorf("unexpected fallback %s %s", r.URL.Path, b)
				}
				if r.Header.Get("x-api-key") != "b-key" || r.Header.Get("Authorization") != "" {
					t.Error("incorrect fallback auth")
				}
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, wires[2].sse)
			})
			s := testServer(t, []config.Provider{
				{ID: "a", BaseURL: a, Protocol: config.Chat, Key: "a-key", Models: []string{"first"}},
				{ID: "b", BaseURL: b, Protocol: config.Anthropic, Key: "b-key", Models: []string{"second"}},
			}, config.Route{Name: "daily", Targets: []string{"a/first", "b/second"}})
			w := send(t, s, "/v1/chat/completions", `{"model":"daily","messages":[{"role":"user","content":"private-input"}]}`)
			stats := s.Stats()
			if stats.Requests != 1 || len(stats.Recent) != 1 {
				t.Fatalf("expected one record, got %+v", stats)
			}
			c := stats.Recent[0]
			switch code {
			case 429, 500, 502, 503, 504, 529:
				if seen.Load() != 1 || w.Code != 200 || !strings.Contains(w.Body.String(), "world") || c.Target != "b/second" || c.Attempts != 2 || stats.Failed != 0 {
					t.Errorf("missed fallback %d: %s %+v", w.Code, w.Body, stats)
				}
			default:
				if seen.Load() != 0 || w.Code != code || c.Target != "a/first" || stats.Failed != 1 || w.Header().Get("Retry-After") != "3" {
					t.Errorf("unexpected retry %d: %s %+v", w.Code, w.Body, stats)
				}
			}
			raw, _ := json.Marshal(stats)
			for _, private := range []string{"private-input", "a-key", "b-key", "private-vendor-text", a, b, s.store.Load().GatewayKey} {
				if strings.Contains(string(raw), private) || strings.Contains(w.Body.String(), private) {
					t.Fatal("private input in usage or error output")
				}
			}
		})
	}
}

func TestNoReplayOnInterruptedStream(t *testing.T) {
	for _, tail := range []string{"", `{"error":{"code":503,"message":"private-vendor-text"}}`, "data: invalid\n\n"} {
		primary := local(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, sse(`data: {"choices":[{"delta":{"content":"partial"}}]}`)+tail)
		})
		secondary := local(t, func(w http.ResponseWriter, r *http.Request) { t.Error("second provider called after a stream began") })
		s := testServer(t, []config.Provider{
			{ID: "p", BaseURL: primary, Protocol: config.Chat, Models: []string{"m"}},
			{ID: "q", BaseURL: secondary, Protocol: config.Chat, Models: []string{"m"}},
		}, config.Route{Name: "daily", Targets: []string{"p/m", "q/m"}})
		for _, stream := range []bool{true, false} {
			w := send(t, s, "/v1/responses", fmt.Sprintf(`{"model":"daily","input":"hello","stream":%t}`, stream))
			body := w.Body.String()
			if stream {
				if w.Code != 200 || !strings.Contains(body, "partial") || !strings.Contains(body, "response.failed") || strings.Contains(body, "response.completed") {
					t.Fatalf("wrong termination %s", body)
				}
			} else if w.Code != 502 || strings.Contains(body, "partial") {
				t.Fatalf("partial JSON delivered %d %s", w.Code, body)
			}
			if strings.Contains(body, "private-vendor-text") {
				t.Error("raw error exposed")
			}
		}
		if s.Stats().Failed != 2 {
			t.Fatal("lost failure in stats")
		}
	}
}

func TestInvalidRequestsStayLocal(t *testing.T) {
	up := local(t, func(w http.ResponseWriter, r *http.Request) { t.Error("invalid request reached provider") })
	s := testServer(t, []config.Provider{{ID: "p", Protocol: config.Chat, BaseURL: up, Models: []string{"m"}}})
	h := s.Handler()
	for _, tc := range []struct {
		path, body string
		status     int
	}{
		{"/v1/responses", "", 400}, {"/v1/responses", "null", 400}, {"/v1/responses", "{}{}", 400},
		{"/v1/chat/completions", `{"model":"m","stream":"no"}`, 400},
		{"/v1/responses", `{"model":"m","previous_response_id":"z","input":"test"}`, 400},
		{"/v1beta/models/wrong:generateContent", `{}`, 404},
		{"/v1beta/models/m:unknown", `{}`, 404},
		{"/v1/chat/completions", `{"model":"p/hidden"}`, 404},
	} {
		w := send(t, s, tc.path, tc.body)
		if w.Code != tc.status || !json.Valid(w.Body.Bytes()) {
			t.Errorf("%s got %d %s", tc.path, w.Code, w.Body)
		}
	}
	req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"m"}`))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 401 {
		t.Errorf("unauthenticated %d", w.Code)
	}
}

func TestNoRedirects(t *testing.T) {
	second := local(t, func(w http.ResponseWriter, r *http.Request) { t.Error("followed redirect") })
	first := local(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, second+"/v1/models", http.StatusTemporaryRedirect)
	})
	p := config.Provider{ID: "p", BaseURL: first, Protocol: config.Anthropic, Key: "private", Models: []string{"m"}}
	s := testServer(t, []config.Provider{p})
	if _, err := s.Discover(t.Context(), p); err == nil {
		t.Error("model discovery followed redirect")
	}
	w := send(t, s, "/v1/messages", `{"model":"p/m","messages":[]}`)
	if w.Code != 502 {
		t.Fatalf("got %d", w.Code)
	}
}

func TestFlushBeforeCompletion(t *testing.T) {
	for _, wire := range []string{"chat/completions", "messages"} {
		t.Run(wire, func(t *testing.T) {
			gate := make(chan struct{})
			var release sync.Once
			unblock := func() { release.Do(func() { close(gate) }) }
			up := local(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, sse(`data: {"choices":[{"delta":{"content":"first-chunk"}}]}`))
				w.(http.Flusher).Flush()
				select {
				case <-gate:
				case <-r.Context().Done():
					return
				}
				io.WriteString(w, sse(`data: {"choices":[{"delta":{"content":"last-chunk"},"finish_reason":"stop"}]}`, `data: [DONE]`))
			})
			s := testServer(t, []config.Provider{{ID: "a", BaseURL: up, Protocol: config.Chat, Models: []string{"first"}}})
			server := httptest.NewServer(s.Handler())
			defer server.Close()
			defer unblock()
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, "POST", server.URL+"/v1/"+wire, strings.NewReader(`{"model":"first","stream":true,"messages":[{"role":"user","content":"hello"}]}`))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+s.store.Load().GatewayKey)
			res, err := server.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			reader := bufio.NewReader(res.Body)
			for {
				line, err := reader.ReadString('\n')
				if err != nil {
					t.Fatal("first fragment not flushed", err)
				}
				if strings.Contains(line, "first-chunk") {
					break
				}
			}
			unblock()
			rest, err := io.ReadAll(reader)
			if err != nil || !strings.Contains(string(rest), "last-chunk") {
				t.Fatalf("missing last fragment %s %v", rest, err)
			}
		})
	}
}
