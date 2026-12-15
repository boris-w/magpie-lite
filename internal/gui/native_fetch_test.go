package gui

import (
	"os"
	"strings"
	"testing"
)

func TestNativeFetchI18nComplete(t *testing.T) {
	words, err := os.ReadFile("assets/i18n.js")
	if err != nil {
		t.Fatal(err)
	}
	src := string(words)
	for _, key := range []string{
		"Web fetch in native search",
		"Off: search turns run plain web search without reading pages. On: uses DeepSeek's own web tools and Fetch API.",
	} {
		quoted := `"` + key + `":`
		if n := strings.Count(src, quoted); n != 4 {
			t.Errorf("i18n.js has %q in %d languages, want 4 (zh, zh-TW, ja, de)", key, n)
		}
	}
	if !strings.Contains(src, `"Web fetch in native search": "原生搜索附带网页抓取"`) {
		t.Errorf("zh translation for Web fetch in native search must be 原生搜索附带网页抓取")
	}
}
