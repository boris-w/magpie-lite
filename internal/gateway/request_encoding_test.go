package gateway

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// postEncoded sends body to the running gateway at path with the given
// Content-Encoding, as Codex sends a custom provider's /v1/responses zstd
// (#1223); Go's client leaves a body it is handed as it is.
func postEncoded(t *testing.T, gw *httptest.Server, path string, body []byte, enc string, header http.Header) (int, string) {
	t.Helper()
	req, err := http.NewRequest("POST", gw.URL+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("Content-Type", "application/json")
	if enc != "" {
		req.Header.Set("Content-Encoding", enc)
	}
	res, err := gw.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// Embeddings and rerank read the agent's body the same way.
func TestEncodedEmbeddingsBody(t *testing.T) {
	for _, enc := range []string{"gzip", "zstd"} {
		t.Run(enc, func(t *testing.T) {
			s, l := shelved(t)
			gw := httptest.NewServer(s.Handler())
			defer gw.Close()
			body := []byte(`{"model":"lib/embed-1","input":["END!","two"]}`)
			if code, got := postEncoded(t, gw, "/v1/embeddings", encodedBody(t, body, enc), enc, nil); code != 200 {
				t.Fatalf("%s embeddings: %d %s", enc, code, got)
			}
			if sent := l.got("/v1/embeddings"); len(sent) != 1 || !strings.Contains(sent[0], `"END!"`) {
				t.Fatalf("provider got %q", sent)
			}
		})
	}
}
