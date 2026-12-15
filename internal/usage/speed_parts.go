package usage

import (
	"strconv"
)

// Grouped is n with its thousands grouped by commas, as the app's numbers
// are in English and Chinese (ledNum).
func Grouped(n int64) string {
	s := strconv.FormatInt(n, 10)
	end := 0
	if n < 0 {
		end = 1
	}
	for i := len(s) - 3; i > end; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
