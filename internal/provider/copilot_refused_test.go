package provider

import (
	"github.com/yetone/magpie/internal/catalog"
)

func modelIDs(ms []catalog.Model) []string {
	var out []string
	for _, m := range ms {
		out = append(out, m.ID)
	}
	return out
}
