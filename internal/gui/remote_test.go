package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The Mac app's Info.plist lets its webview load http from ts.net names
// alone: without the exception, App Transport Security refuses them
// (-1022) however plainHTTP judged them.
func TestInfoPlistExceptsTailnetNames(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "build", "darwin", "Info.plist"))
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Join(strings.Fields(string(b)), "")
	for _, want := range []string{
		"<key>NSExceptionDomains</key><dict><key>ts.net</key><dict><key>NSIncludesSubdomains</key><true/><key>NSExceptionAllowsInsecureHTTPLoads</key><true/></dict></dict>",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("Info.plist lacks %s", want)
		}
	}
	for _, wide := range []string{"NSAllowsArbitraryLoads"} {
		if strings.Contains(s, wide) {
			t.Errorf("Info.plist turns App Transport Security off wider than ts.net: %s", wide)
		}
	}
}
