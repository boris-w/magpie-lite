package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// clineFreeLimitMsg is Cline's refusal of a free model whose day's
// allowance is used up, as Cline's own clients' tests quote it (cline/cline
// sdk/packages/llms/src/providers/errors.test.ts, apps/vscode ClineError
// tests: "Error 429: Daily free limit reached on model …").
const clineFreeLimitMsg = "Daily free limit reached on model deepseek/deepseek-v4-flash. Try again in 23h 59m"

// clineRestsCleared starts t with nobody resting, and leaves nobody resting after
// it: a Cline model it rested would be held from the next test's request.
func clineRestsCleared(t *testing.T) {
	clear := func() {
		restingUntil.Lock()
		restingUntil.m, restingUntil.note = map[string]time.Time{}, map[string]Rest{}
		restingUntil.Unlock()
	}
	clear()
	t.Cleanup(clear)
}

// Through the gateway, as the reporter's agent asks it: once a free model
// of a Cline key is out of its day, a request for another of its models
// still reaches Cline and is answered, and the one out of its day is
// answered with its refusal without asking Cline again.
func TestClineFreeLimitLeavesOtherModels(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	clineRestsCleared(t)
	cline, err := provider.FromPreset("clinepass")
	if err != nil {
		t.Fatal(err)
	}
	cline.ID, cline.Key = "cline", "clp_key"
	cline.Models = []string{"cline-free/deepseek-v4.1-flash", "cline-free/mimo-v2.6-flash"}
	if err := provider.Save(cline); err != nil {
		t.Fatal(err)
	}
	const completion = `{"id":"gen_1","object":"chat.completion","model":"cline-free/mimo-v2.6-flash","choices":[{"index":0,"message":{"role":"assistant","content":"pong"},"finish_reason":"stop"}],"usage":{"prompt_tokens":5,"completion_tokens":1,"total_tokens":6}}`
	var mu sync.Mutex
	var asked []string
	s := New()
	s.client = &http.Client{Transport: countTransport(func(r *http.Request) (*http.Response, error) {
		var q struct {
			Model string `json:"model"`
		}
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &q)
		mu.Lock()
		asked = append(asked, q.Model)
		mu.Unlock()
		h := http.Header{"Content-Type": {"application/json; charset=utf-8"}}
		if q.Model == "cline-free/deepseek-v4.1-flash" {
			return &http.Response{StatusCode: 429, Header: h,
				Body: io.NopCloser(strings.NewReader(`{"success":false,"error":"` + clineFreeLimitMsg + `"}`))}, nil
		}
		return &http.Response{StatusCode: 200, Header: h,
			Body: io.NopCloser(strings.NewReader(`{"success":true,"data":` + completion + `}`))}, nil
	})}
	ask := func(model string) (int, string) {
		t.Helper()
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/v1/chat/completions",
			strings.NewReader(`{"model":"cline/`+model+`","stream":false,"messages":[{"role":"user","content":"Say pong"}]}`)))
		return rec.Code, rec.Body.String()
	}
	if code, body := ask("cline-free/deepseek-v4.1-flash"); code != 429 || !strings.Contains(body, "Daily free limit") {
		t.Fatalf("free model out of its day: %d %s", code, body)
	}
	if code, body := ask("cline-free/mimo-v2.6-flash"); code != 200 || !strings.Contains(body, "pong") {
		t.Fatalf("another free model of the key: %d %s", code, body)
	}
	if code, body := ask("cline-free/deepseek-v4.1-flash"); code != 429 || !strings.Contains(body, "Daily free limit") {
		t.Fatalf("free model out of its day, again: %d %s", code, body)
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(asked, ",") != "cline-free/deepseek-v4.1-flash,cline-free/mimo-v2.6-flash" {
		t.Fatalf("Cline was asked for %v, want deepseek once, then mimo", asked)
	}
}
