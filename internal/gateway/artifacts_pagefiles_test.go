package gateway

import (
	"testing"
)

func paths(t *testing.T, out map[string]any) []string {
	t.Helper()
	var ps []string
	for _, e := range out["entries"].([]any) {
		m := e.(map[string]any)
		p := m["path"].(string)
		if m["isDirectory"] == true {
			p += "/"
		}
		ps = append(ps, p)
	}
	return ps
}
