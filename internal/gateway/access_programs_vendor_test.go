package gateway

import (
	"strings"
	"testing"
)

func TestWithoutTopMember(t *testing.T) {
	big := `{"input":"` + strings.Repeat("a", validMemoMin) + `", "access_programs":{"cyber":"standard"},"model":"m"}`
	for _, c := range []struct{ name, body, want string }{
		{"middle", `{"model":"m", "access_programs": {}, "input":"hi"}`, `{"model":"m", "input":"hi"}`},
		{"first", `{"access_programs":{"cyber":"standard"},"model":"m"}`, `{"model":"m"}`},
		{"last", `{"model":"m", "access_programs": null}`, `{"model":"m"}`},
		{"only", `{"access_programs":{"cyber":"standard"}}`, `{}`},
		{"twice", `{"access_programs":1,"x":2,"access_programs":3,"y":4}`, `{"x":2,"y":4}`},
		{"twice in a row, last", `{"x":2,"access_programs":1,"access_programs":3}`, `{"x":2}`},
		{"escaped key", `{"access_programs":1,"x":2}`, `{"x":2}`},
		{"nested kept", `{"x":{"access_programs":1},"access_programs":2}`, `{"x":{"access_programs":1}}`},
		{"spaces around", "\n {\"model\":\"m\", \"access_programs\":{}}\n", "\n {\"model\":\"m\"}\n"},
		{"long body", big, `{"input":"` + strings.Repeat("a", validMemoMin) + `", "model":"m"}`},
		{"absent", `{"model":"m"}`, `{"model":"m"}`},
		{"not an object", `["access_programs"]`, `["access_programs"]`},
		{"cut short", `{"model":"m", "access_programs":`, `{"model":"m", "access_programs":`},
	} {
		if got := string(withoutTopMember([]byte(c.body), "access_programs")); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
