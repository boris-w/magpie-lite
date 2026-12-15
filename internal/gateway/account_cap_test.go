package gateway

import (
	"testing"
)

func TestTraceCap(t *testing.T) {
	for share, want := range map[float64][2]float64{0: {0, 0}, 70: {70, 0}, 99.9: {99, 99.9}, 0.5: {1, 0.5}, 100: {100, 0}} {
		whole, fine := traceCap(share)
		if float64(whole) != want[0] || fine != want[1] {
			t.Errorf("traceCap(%v) = %d %v", share, whole, fine)
		}
		if share > 0 && (Weighed{Capped: whole, CapShare: fine}).capShare() != share {
			t.Errorf("capShare of %v", share)
		}
	}
	for _, c := range []struct {
		used, cap float64
		want      string
	}{{75, 70, "75"}, {99.95, 99.9, "99.9"}, {99.99, 99.9, "99.9"}, {60.4, 50, "60"}, {0.57, 0.5, "0.5"}} {
		if got := capUsedText(c.used, c.cap); got != c.want {
			t.Errorf("capUsedText(%v, %v) = %q", c.used, c.cap, got)
		}
	}
}
