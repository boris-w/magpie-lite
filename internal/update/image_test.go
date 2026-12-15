package update

import (
	"os"
	"regexp"
	"testing"
)

// The image a magpie in a container names for a release is that
// release's own tag, the one docker.yml writes, never a floating tag
// (latest, daily, stable) that may hold another release (fishmagic80 on
// X: Daily found 0.1.4479 and the hint said :latest).
func TestImageIsTheReleasesOwnTag(t *testing.T) {
	for in, want := range map[string]string{
		"0.1.4479":  "ghcr.io/yetone/magpie:0.1.4479",
		"v0.1.4479": "ghcr.io/yetone/magpie:0.1.4479",
	} {
		if got := Image(in); got != want {
			t.Errorf("Image(%q) = %q, want %q", in, got, want)
		}
	}
}

// The Lite build has no upstream release workflow and no MCP runtimes.
func TestLiteImageBuild(t *testing.T) {
	b, err := os.ReadFile("../../Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`go build -tags [^\s]*gatewayonly`).Match(b) {
		t.Error("the image needs the gateway-only binary")
	}
	if regexp.MustCompile(`(?m)^FROM (node:|ghcr.io/astral-sh/uv:)`).Match(b) {
		t.Error("unused tool runtimes in the gateway image")
	}
}
