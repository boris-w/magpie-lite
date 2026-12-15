package edit

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

const tomlDoc = `model = "gpt-6-astra"   # keep
approval_policy = "never"

[notice]
hide = true

[projects."/x"]
trust_level = "trusted"
`

func tmpToml(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(p, []byte(tomlDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDelTOMLTableKeepsChildArrayTables(t *testing.T) {
	const array = "[[a.b]]\ny = 2\n"
	p := tmpFile(t, "config.toml", "[a]\nx = 1\n\n"+array)
	if err := DelTOMLTable(p, "a"); err != nil {
		t.Fatal(err)
	}
	assertTOMLContent(t, p, array)
}

func TestSetTOMLTableMiddle(t *testing.T) {
	p := tmpToml(t)
	if err := SetTOMLTable(p, "notice", KV{Path: "hide", Value: false}, KV{Path: "n", Value: 3}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(p)
	want := "[notice]\nhide = false\nn = 3\n\n[projects.\"/x\"]"
	if !strings.Contains(string(raw), want) {
		t.Fatalf("got:\n%s", raw)
	}
}

func TestTOMLParseErrorWithNilHighlight(t *testing.T) {
	var p unstable.Parser
	p.Reset([]byte("[a]\nvalue ="))
	parseErr := &unstable.ParserError{Message: "expected value"}
	err := tomlParseError(&p, parseErr)
	if !strings.HasPrefix(err.Error(), "line 2, column 8:") || !errors.Is(err, parseErr) {
		t.Fatalf("EOF error without a highlight: %v", err)
	}
}

func TestTOMLKeyMultilineValueSpans(t *testing.T) {
	for _, value := range []struct {
		name, text string
	}{
		{"basic_string", "\"\"\"\ntext\n\n# still a string\"\"\""},
		{"literal_string", "'''\ntext\n\n# still a string'''"},
		{"continued_string", "\"\"\"text \\\n\n  continued\"\"\""},
		{"empty_array", "[\n# empty array\n\n]"},
		{"nested_arrays", "[\n[[1, 2], [3, 4]],\n[[1]],\n# inside the array\n]"},
		{"string_in_array", "[\n'''\n# still a string''']"},
		{"string_in_inline_table", "{ text = '''\n# still a string''' }"},
	} {
		t.Run(value.name, func(t *testing.T) {
			for _, ending := range []struct {
				name, text string
			}{
				{"EOF", ""},
				{"following_table", "\n# after\n\n[b]\nkeep = true\n"},
			} {
				t.Run(ending.name, func(t *testing.T) {
					const prefix = "[a]\n# before\n"
					body := "v = " + value.text + " # inline\n"
					for _, tc := range []struct {
						name string
						edit func(string) error
						want string
					}{
						{"insert", func(p string) error { return SetTOMLKey(p, "a", "new", true) }, body + "new = true\n"},
						{"replace", func(p string) error { return SetTOMLKey(p, "a", "v", "NEW") }, "v = \"NEW\" # inline\n"},
						{"delete", func(p string) error { return DelTOMLKey(p, "a", "v") }, ""},
					} {
						t.Run(tc.name, func(t *testing.T) {
							p := tmpFile(t, "config.toml", prefix+body+ending.text)
							if err := tc.edit(p); err != nil {
								t.Fatal(err)
							}
							assertTOMLContent(t, p, prefix+tc.want+ending.text)
						})
					}
				})
			}
			t.Run("delete last key", func(t *testing.T) {
				const tail = "[b]\nkeep = true\n"
				p := tmpFile(t, "config.toml", "[a]\nv = "+value.text+"\n\n"+tail)
				if err := DelTOMLKey(p, "a", "v"); err != nil {
					t.Fatal(err)
				}
				assertTOMLContent(t, p, tail)
			})
		})
	}
}

func TestSetTOMLKeyPreservesValueSurroundings(t *testing.T) {
	for _, ending := range []string{"\n", "\r\n"} {
		for _, value := range []string{`"old # text"`, "'''\n# still a value'''", "[\n1, # inside\n2\n]"} {
			prefix := "[a]\n\t\"na=me\" \t=\t "
			suffix := " \t# keep this comment\n\n[b]\nname = \"other\"\n"
			input := strings.ReplaceAll(prefix+value+suffix, "\n", ending)
			p := tmpFile(t, "config.toml", input)
			if err := SetTOMLKey(p, "a", "na=me", "NEW"); err != nil {
				t.Fatal(err)
			}
			assertTOMLContent(t, p, strings.ReplaceAll(prefix+`"NEW"`+suffix, "\n", ending))
		}
	}
}

func assertTOMLContent(t *testing.T, path, want string) {
	t.Helper()
	got := read(t, path)
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	var decoded map[string]any
	if err := toml.Unmarshal([]byte(got), &decoded); err != nil {
		t.Fatalf("invalid TOML after editing: %v\n%s", err, got)
	}
}

func TestSetTOMLTables(t *testing.T) {
	p := tmpToml(t)
	os.WriteFile(p, []byte("top = 1\n\n[a]\nx = 1\n\n[own.\"m/1\"]\nk = \"old\"\n\n[own.\"m/1\".sub]\ny = 2\n\n[b]\nz = 3\n"), 0o644)
	ts := []Table{{Name: `own."m/2"`, KVs: []KV{{Path: "k", Value: "v"}, {Path: "n", Value: 5}}}}
	if err := SetTOMLTables(p, []string{`own."m/`}, ts); err != nil {
		t.Fatal(err)
	}
	// where the owned tables were, not at the end
	want := "top = 1\n\n[a]\nx = 1\n\n[own.\"m/2\"]\nk = \"v\"\nn = 5\n\n[b]\nz = 3\n"
	if b, _ := os.ReadFile(p); string(b) != want {
		t.Fatalf("got:\n%s", b)
	}
	if err := SetTOMLTables(p, []string{`own."m/`}, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "top = 1\n\n[a]\nx = 1\n\n[b]\nz = 3\n" {
		t.Fatalf("removed:\n%s", b)
	}
}

func TestSetTOMLTablesUsesParsedBlocks(t *testing.T) {
	const before = `note = """
[model."magpie/top-fake"]
"""

[user]
note = '''
[model."magpie/body-fake"]
'''
matrix = [
[[1, 2], [3, 4]]
]

`
	const old = `[model."magpie/old"]
note = '''
[user.fake]
'''

[model."magpie/old".sub]
value = "old"

[[model."magpie/array"]]
value = "owned array"

`
	const after = `  [[skills.config]] # keep this array table
path = "/skill"
note = '''
[model."magpie/another-fake"]
'''

[last]
enabled = true
`
	for _, tc := range []struct {
		name   string
		input  string
		tables []Table
		want   string
	}{
		{"replace", before + old + after, []Table{{Name: `model."magpie/new"`, KVs: []KV{{Path: "model", Value: "new"}}}}, before + "[model.\"magpie/new\"]\nmodel = \"new\"\n\n" + after},
		{"remove", before + old + after, nil, before + after},
		{"only fake headers", before + after, nil, before + after},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := tmpFile(t, "config.toml", tc.input)
			if err := SetTOMLTables(p, []string{`model."magpie/`}, tc.tables); err != nil {
				t.Fatal(err)
			}
			assertTOMLContent(t, p, tc.want)
		})
	}
}
