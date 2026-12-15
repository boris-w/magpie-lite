package gateway

import (
	"strings"
)

// systemText is a request body's system prompt, on any protocol.
func systemText(m map[string]any) string {
	var out []string
	add := func(v any) {
		switch v := v.(type) {
		case string:
			out = append(out, v)
		case []any:
			for _, p := range v {
				if pm, ok := p.(map[string]any); ok {
					if s, ok := pm["text"].(string); ok {
						out = append(out, s)
					}
				}
			}
		}
	}
	add(m["system"])
	add(m["instructions"])
	for _, key := range []string{"messages", "input"} {
		msgs, _ := m[key].([]any)
		for _, x := range msgs {
			mm, _ := x.(map[string]any)
			if r := mm["role"]; r == "system" || r == "developer" {
				add(mm["content"])
			}
		}
	}
	return strings.Join(out, "\n")
}
