package gateway

import (
	"testing"
)

// The billing line's cut, read in place, is withoutBillingLine's as it
// was for every shape of system, short bodies too.
func TestSystemWithoutBillingAsBefore(t *testing.T) {
	line := `x-anthropic-billing-header: cc_version=2.1.325.382; cc_entrypoint=cli;`
	for _, c := range []struct{ body, want string }{
		{`{"system":[{"type":"text","text":"` + line + `"},{"type":"text","text":"a"}],"m":1}`, `{"system":[{"type":"text","text":"a"}],"m":1}`},
		{`{"system":[ {"type":"text","text":"` + line + `\nYou are <x>."} ,{"type":"image"}],"m":1}`, `{"system":[{"type":"text","text":"You are <x>."},{"type":"image"}],"m":1}`},
		{`{"system":[{"type":"text","text":"a"},{"type":"text","text":"` + line + `"}],"m":1}`, `{"system":[{"type":"text","text":"a"}],"m":1}`},
		{`{"system":[{"type":"text","text":"` + line + `"}],"m":1}`, `{"m":1}`},
		{`{"system":"` + line + `\nhi","m":1}`, `{"system":"hi","m":1}`},
		{`{"system":[{"type":"text","text":"` + line + `"},],"m":1}`, ``},
		{`{"system":[{"type":"text","text":"b"}],"m":"` + line + `"}`, ``},
	} {
		got := withoutBillingLine([]byte(c.body))
		if c.want == "" {
			c.want = c.body
		}
		if string(got) != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.body, got, c.want)
		}
	}
}
