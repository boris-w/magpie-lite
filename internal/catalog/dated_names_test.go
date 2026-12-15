package catalog

import (
	"testing"
)

// The dates and releases an id carries, and the names that say them.
func TestStampsAndCarries(t *testing.T) {
	for id, want := range map[string]string{
		"deepseek-v4.1-flash-1214":                "1214",
		"deepseek/deepseek-v4.1-flash-1017":       "1017",
		"deepseek-v4-1-flash-261017":              "261017",
		"claude-haiku-4-5-20251001":               "20251001",
		"gpt-4o-2024-08-06":                       "20240806",
		"qwen3-30b-a3b-instruct-2507":             "2507",
		"deepseek-v4.1-flash":                     "",
		"qwen3-30b-a3b":                           "",
		"claude-opus-5-5[1m]":                     "",
		"deepseek-v4.1-flash:1017":                "1017",
		"2048-model":                              "",
		"deepseek-v4.1-flash-1017-ultrafast":      "1017",
		"anthropic.claude-sonnet-4-20250514-v1:0": "20250514",
	} {
		st := stamps(id)
		got := ""
		if len(st) > 0 {
			got = st[0]
		}
		if got != want || len(st) > 1 {
			t.Errorf("stamps(%q) = %q, want [%s]", id, st, want)
		}
	}
	for _, c := range []struct {
		name, stamp string
		want        bool
	}{
		{"DeepSeek V4.1 Flash 1214", "1214", true},
		{"DeepSeek V4.1 Flash", "1214", false},
		{"DeepSeek-V4.1-Flash-1017", "1017", true},
		{"GPT-4o (2024-08-06)", "20240806", true},
		{"Mistral Large 24.11", "2411", true},
		{"DeepSeek V4.1 Flash 1017", "261017", true},
		{"DeepSeek V4.1 Flash 1214", "261017", false},
		{"Claude Haiku 4.5", "20251001", false},
	} {
		if got := carries(c.name, []string{c.stamp}); got != c.want {
			t.Errorf("carries(%q, %s) = %v, want %v", c.name, c.stamp, got, c.want)
		}
	}
}
