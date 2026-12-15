package gateway

import (
	"testing"
)

func TestCacheZeroFilledPartialUpdateOmitsSplit(t *testing.T) {
	before := Usage{CacheWrite: 30, CacheWrite1h: 10}
	for _, tc := range []struct {
		name  string
		total int
	}{
		{"positiveTotal", 20},
		{"zeroTotal", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := aUsage{CacheCreationInputTokens: tc.total, CacheCreation: &aCacheCreation{}}.usage().plus(before, true)
			got := u.anthropic().CacheCreation
			if tc.total > 0 {
				if got != nil {
					t.Fatalf("zero-filled partial update rendered split %+v, want none", got)
				}
			} else if got == nil || *got != (aCacheCreation{}) {
				t.Fatalf("zero-total split = %+v, want reported zero split", got)
			}
		})
	}
}
