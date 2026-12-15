//go:build !windows

package proc

import (
	"slices"
	"testing"
)

func TestParseResidents(t *testing.T) {
	got := parseResidents("    1     0  12345\n  501     1   2048\nnope\n 7 1\n 8 1 x\n 9 1 -4\n\n")
	want := []resident{{1, 0, 12345 << 10}, {501, 1, 2048 << 10}}
	if !slices.Equal(got, want) {
		t.Fatalf("%+v", got)
	}
}
