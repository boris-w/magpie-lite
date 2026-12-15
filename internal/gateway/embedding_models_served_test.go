package gateway

import (
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// With no embedding model anywhere, a request for one is told how to get
// one, not the chat models.
func TestNoEmbeddingModelSaysHowToGetOne(t *testing.T) {
	fresh(t)
	if err := provider.Save(provider.Provider{ID: "custom", Name: "Custom", Chat: "https://custom.invalid/v1", Key: "k", Models: []string{"qwen4-max"}}); err != nil {
		t.Fatal(err)
	}
	code, raw := postRetrieval(t, New(), "/v1/embeddings", `{"model":"qwen-cn/text-embedding-v4","input":"hi"}`)
	if code != 404 || !strings.Contains(raw, "magpie serves no embedding model now") || strings.Contains(raw, "custom/qwen4-max") {
		t.Errorf("%d %s", code, raw)
	}
}
