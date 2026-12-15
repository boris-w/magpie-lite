package apprun

import (
	"os"
	"regexp"
	"testing"
)

// Lite packages the built-in pages with a headless gateway.
func TestLiteImageBuild(t *testing.T) {
	b, err := os.ReadFile("../../Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`go build -tags [^\s]*nogui[^\s]*packedassets`).Match(b) {
		t.Error("the image needs the headless binary with embedded assets")
	}
	if regexp.MustCompile(`(?m)^FROM (node:|ghcr.io/astral-sh/uv:)`).Match(b) {
		t.Error("unused tool runtimes in the gateway image")
	}
}
