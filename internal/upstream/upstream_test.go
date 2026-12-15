package upstream

import (
	"testing"
)

// DeepSeek's page has nothing to read: it is only linked, never asked
func TestLinkedOnly(t *testing.T) {
	s := Of("deepseek")
	if len(s) != 1 || s[0].Level != "" || s[0].Error != "" || s[0].Page != "https://status.deepseek.com" {
		t.Fatalf("got %+v", s)
	}
}

func TestVendorOf(t *testing.T) {
	for _, c := range []struct {
		bases []string
		want  string
	}{
		{[]string{"", "", "https://api.anthropic.com"}, "anthropic"},
		{[]string{"https://api.openai.com/v1"}, "openai"},
		{[]string{"", "https://chatgpt.com/backend-api/codex"}, "openai"},
		{[]string{"https://api.deepseek.com/v1", "", "https://api.deepseek.com/anthropic"}, "deepseek"},
		{[]string{"https://api.moonshot.cn/v1"}, "moonshot"},
		{[]string{"https://API.Moonshot.ai:443/v1"}, "moonshot"},
		// a relay that serves the same models is not the vendor
		{[]string{"https://relay.example.com/v1", "", "https://relay.example.com"}, ""},
		{[]string{"https://api.anthropic.com.evil.example/v1"}, ""},
		{[]string{"http://127.0.0.1:11434/v1"}, ""},
	} {
		if got := VendorOf(c.bases...); got != c.want {
			t.Errorf("VendorOf(%q) = %q, want %q", c.bases, got, c.want)
		}
	}
}
