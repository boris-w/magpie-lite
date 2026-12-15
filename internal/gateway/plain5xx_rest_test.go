package gateway

import (
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// What two tries' 5xx are compared by: the words, ids left out, and the
// status; a body that says nothing is never alike, nor an overload, which
// rests the model a moment on its own path.
func TestPlainUnavailableWords(t *testing.T) {
	c := candidate{p: provider.Provider{ID: "relay"}, model: "m"}
	a := refusalWords(503, []byte(`{"error":{"message":"AIError AI服务异常 req 9f8e7d6c5b4a3f2e1d0c"}}`))
	b := refusalWords(503, []byte(`{"error":{"message":"AIError  AI服务异常 req 0a1b2c3d4e5f60718293"}}`))
	if a == "" || a != b {
		t.Fatalf("ids kept apart: %q vs %q", a, b)
	}
	if refusalWords(502, []byte(`{"error":{"message":"AIError AI服务异常"}}`)) == a {
		t.Fatal("a 502 is alike to a 503")
	}
	for _, x := range []struct {
		status int
		body   string
		want   bool
	}{
		{503, `{"error":{"message":"AIError AI服务异常"}}`, true},
		{500, `{"error":{"message":"Internal error"}}`, true},
		{502, `{"error":{"message":"bad upstream"}}`, true},
		{504, `{"error":{"message":"timed out"}}`, false},
		{503, ``, false},
		{503, `{"error":{"message":"The model is overloaded"}}`, false},
		{529, `{"error":{"message":"busy"}}`, false},
		{429, `{"error":{"message":"slow down"}}`, false},
		// no reply at all: Go's words about the connection, as magpie
		// writes them (Zanghaihuase6m on X)
		{502, `{"error":{"code":null,"message":"Codex: Post \"https://chatgpt.com/backend-api/codex/responses\": EOF","param":null,"type":"api_error"}}`, false},
		{502, `{"error":{"message":"relay: Post \"https://api.example.com/v1/chat/completions\": read tcp 10.0.0.2:51234->1.2.3.4:443: read: connection reset by peer"}}`, false},
		{502, `relay: Post "http://127.0.0.1:8080/v1/responses": unexpected EOF`, false},
		{502, `{"error":{"message":"upstream said: Post failed, try again"}}`, true},
	} {
		if got := plainUnavailable(c, x.status, []byte(x.body)); got != x.want {
			t.Errorf("%d %s: %v, want %v", x.status, x.body, got, x.want)
		}
	}
}
