package lite

import (
	"slices"
	"testing"

	"github.com/yetone/magpie/internal/pluginrt"
)

func TestGatewayOnlyBuiltins(t *testing.T) {
	var got []string
	for _, m := range pluginrt.Registered() {
		got = append(got, m.ID)
	}
	want := []string{"budget", "gateway", "groups", "middleware", "redact", "rotation", "routing", "usage"}
	if !slices.Equal(got, want) {
		t.Fatalf("registered %v, want %v", got, want)
	}
}
