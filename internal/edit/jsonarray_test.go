package edit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// a key with a dot in it, as VS Code's settings.json keeps chat.defaultModel
func TestJSONEscapedDot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte("{\n\t// mine\n\t\"editor.fontSize\": 14\n}\n"), 0o644)
	if err := SetJSON(path, KV{Path: `chat\.defaultModel`, Value: "a/b"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), `"chat.defaultModel": "a/b"`) || !strings.Contains(string(b), "// mine") {
		t.Fatalf("set:\n%s", b)
	}
	if v, _ := GetJSON(path, `chat\.defaultModel`); v != "a/b" {
		t.Fatalf("get %q", v)
	}
	if err := SetJSON(path, KV{Path: `chat\.defaultModel`, Value: "c/d"}); err != nil {
		t.Fatal(err)
	}
	if v, _ := GetJSON(path, `chat\.defaultModel`); v != "c/d" {
		t.Fatalf("replace %q", v)
	}
	if err := DelJSON(path, `chat\.defaultModel`); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(path)
	if string(b) != "{\n\t// mine\n\t\"editor.fontSize\": 14\n}\n" {
		t.Fatalf("delete:\n%q", b)
	}
}
