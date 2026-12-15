package gateway

import (
	"github.com/yetone/magpie/internal/provider"
)

// What each of a search API's keys has left (SlouchyQuill on Discord):
// Tavily says it at GET /usage, by the key it is asked with. A read that
// fails is said as unknown with why, never as 0 used.

// CanReadSearchQuota is whether magpie can read what a search API's keys
// have left: Tavily's, with a key.
func CanReadSearchQuota(a provider.SearchAPI) bool {
	return a.Vendor == "tavily" && len(a.Keys()) > 0
}
