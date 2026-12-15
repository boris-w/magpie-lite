package gui

import (
	"strings"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/provider"
)

// A quota window in the tray uses the same translated name and unit as the usage page.
func TestTrayTooltipSaysWindowWordsAsTheCard(t *testing.T) {
	now := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	at := now.Add(27*24*time.Hour + 13*time.Hour + 20*time.Minute)
	card := provider.SubscriptionQuota{Provider: "workbuddy", Name: "WorkBuddy",
		Windows: []provider.QuotaWindow{{Name: "Credits", Used: 0, ResetsAt: &at, Display: "0 / 500", Amount: 0, Limit: 500, Unit: "credits"}}}
	want := map[string]string{
		"en":    "WorkBuddy\nCredits 0 / 500 credits · 0% used · resets in 27d 13h",
		"zh":    "WorkBuddy\n积分 0 / 500 积分 · 已用 0% · 27 天 13 小时 后重置",
		"zh-TW": "WorkBuddy\n積分 0 / 500 積分 · 已用 0% · 27 天 13 小時 後重設",
		"ja":    "WorkBuddy\nクレジット 0 / 500 クレジット · 使用済み 0% · 27日 13時間 後にリセット",
		"de":    "WorkBuddy\nCredits 0 / 500 Credits · 0% verbraucht · Reset in 27 T 13 h",
	}
	for lang, w := range want {
		if _, tip := trayCardText(lang, card, now, false, false, nil); tip != w {
			t.Errorf("%s tooltip =\n%q, want\n%q", lang, tip, w)
		}
	}

	// a pool's window, named with its pool (trayShared): the pool's name
	// is the vendor's, its window's the page's
	pooled := provider.SubscriptionQuota{Provider: "antigravity", Name: "Antigravity",
		Windows: []provider.QuotaWindow{{Name: "5 hours", Pool: "Gemini", Used: 10, Aside: true}}}
	if _, tip := trayCardText("zh", pooled, now, false, false, nil); !strings.Contains(tip, "Gemini · 5 小时 已用 10%") {
		t.Errorf("zh pooled tooltip = %q", tip)
	}
}

// Keep common usage labels in sync with the tray in all supported languages.
func TestQuotaWindowWordsSaidInEveryLanguage(t *testing.T) {
	words := []string{"credits", "tokens", "requests", "Credits", "5 hours", "7 days"}
	for _, lang := range []string{"zh", "zh-TW", "ja", "de"} {
		for _, w := range words {
			if _, ok := pageWords(lang)[w]; !ok {
				t.Errorf("i18n.js's %s doesn't say %q", lang, w)
			}
		}
	}
}

// parsePageWordsIn reads only the language asked for: the tray holds one
// language's words, not the page's four.
func TestParsePageWordsInOneLanguage(t *testing.T) {
	src := "const I18N = {\n  zh: {\n    \"Credits\": \"积分\",\n  },\n  \"zh-TW\": {\n    \"Credits\": \"積分\",\n  },\n};\n"
	got := parsePageWordsIn(src, "zh-TW")
	if len(got) != 1 || got["zh-TW"]["Credits"] != "積分" {
		t.Errorf("parsed %v", got)
	}
	if pageWords("ja")["Credits"] == "" || pageWords("zh")["Credits"] == pageWords("ja")["Credits"] {
		t.Errorf("ja then zh: %q %q", pageWords("ja")["Credits"], pageWords("zh")["Credits"])
	}
}

// The tray keeps the words it asked for, not the language's whole table:
// a word asked again is not looked up again, and the table a lookup
// parsed is let go a minute later.
func TestPageWordKeepsOnlyAskedWords(t *testing.T) {
	wordsMu.Lock()
	wordsLang, wordsAsked, wordsTable = "", nil, nil
	wordsMu.Unlock()
	t.Cleanup(func() {
		wordsMu.Lock()
		wordsLang, wordsAsked, wordsTable = "", nil, nil
		wordsMu.Unlock()
	})
	parsed := func() int {
		wordsMu.Lock()
		defer wordsMu.Unlock()
		return wordsParsed
	}
	now := time.Now()
	start := parsed()
	if askWord("zh", "Credits", now) == "" || askWord("zh", "5 hours", now) == "" {
		t.Fatal("zh has Credits and 5 hours")
	}
	if askWord("zh", "no such words", now) != "" {
		t.Fatal("a word the page doesn't have")
	}
	if n := parsed() - start; n != 1 {
		t.Fatalf("one card's words parsed the table %d times, want 1", n)
	}
	later := now.Add(wordsTableFor)
	for range 3 {
		askWord("zh", "Credits", later)
		askWord("zh", "no such words", later)
	}
	wordsMu.Lock()
	held := wordsTable != nil
	wordsMu.Unlock()
	if held {
		t.Fatal("the table is still held a minute after the lookup")
	}
	if n := parsed() - start; n != 1 {
		t.Fatalf("words asked before were looked up again: %d parses", n)
	}
	if askWord("ja", "Credits", later) == askWord("zh", "Credits", later) {
		t.Fatal("ja answered with zh's word")
	}
}
