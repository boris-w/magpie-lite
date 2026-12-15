package access

import (
	"strings"
)

// NamesProvider says who's accounts name some account of provider pid.
func (who Identity) NamesProvider(pid string) bool {
	for _, a := range who.Accounts {
		if p, _ := cutEntry(a); p != "" && strings.EqualFold(p, pid) {
			return true
		}
	}
	return false
}
