package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// flagLiteral is a string a parser compares a word to: a flag, maybe with
// the "=" its value follows.
var flagLiteral = regexp.MustCompile(`^--?[A-Za-z][A-Za-z0-9-]*=?$`)

// parsedFlags is every flag the parsers in these files compare a word
// to; a folder stands for its files but its tests.
func parsedFlags(t *testing.T, paths ...string) map[string]string {
	t.Helper()
	var files []string
	for _, p := range paths {
		if !strings.HasSuffix(p, ".go") {
			m, err := filepath.Glob(filepath.Join(p, "*.go"))
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range m {
				if !strings.HasSuffix(f, "_test.go") {
					files = append(files, f)
				}
			}
			continue
		}
		files = append(files, p)
	}
	out := map[string]string{}
	for _, name := range files {
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err == nil && flagLiteral.MatchString(s) {
				out[strings.TrimSuffix(s, "=")] = name
			}
			return true
		})
	}
	return out
}

// Every flag a command's parser takes is one the gate in run lets
// through: a flag missing from knownFlags would be refused as unknown
// before its command read it. The library's MCP server words (--local)
// are parsed in internal/library's mcp_options.go.
func TestKnownFlagsCoverParsers(t *testing.T) {
	flags := parsedFlags(t, ".", "../library/mcp_options.go")
	if len(flags) < 70 {
		t.Fatalf("read %d flags from the parsers: %v", len(flags), flags)
	}
	var missing []string
	for f, file := range flags {
		if !knownFlags[f] {
			missing = append(missing, f+" ("+file+")")
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("flags parsed but not in knownFlags, so refused as unknown: %s", strings.Join(missing, ", "))
	}
}

// What stays a value: "-" (stdin), a number, a word after "--", and the
// words of a command that passes them on to another program, a tool or a
// provider's model edits (-id takes one out).
func TestStrayFlagLeavesValues(t *testing.T) {
	for _, args := range [][]string{
		{"provider", "key", "fake", "-"},
		{"provider", "key", "fake", "--stdin"},
		{"gateway-key", "limit", "k", "day", "--cost", "-1"},
		{"provider", "models", "fake", "-m1", "+m2"},
		{"library", "mcp", "add", "fs", "npx", "-y", "@modelcontextprotocol/server-filesystem", "--root"},
		{"library", "mcp", "here", "fs", "npx", "-y", "server", "--port"},
		{"-Embedding"},
		{"gateway-key", "add", "work", "--key=sk-1"},
	} {
		if f := strayFlag(args); f != "" {
			t.Errorf("magpie %s: %s refused", strings.Join(args, " "), f)
		}
	}
}

// `magpie provider add <preset> -` and `--stdin` read the key from stdin,
// as `magpie provider key <id> -` does: neither is saved as the key.
func TestProviderAddReadsKeyFromStdin(t *testing.T) {
	for _, word := range []string{"-", "--stdin"} {
		t.Run(word, func(t *testing.T) {
			helpHome(t)
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, `{"data":[{"id":"lib/m1"}]}`)
			}))
			t.Cleanup(up.Close)
			swapStdin(t, "rk-from-stdin\n")
			if _, err := stdoutOf(t, func() error {
				return providerCmd([]string{"provider", "add", "remote-magpie", word, "url=" + up.URL, "id=office"})
			}); err != nil {
				t.Fatal(err)
			}
			p, err := provider.Find("office")
			if err != nil || p.Key != "rk-from-stdin" {
				t.Fatalf("office's key = %v %v; want rk-from-stdin", p, err)
			}
		})
	}
	t.Run("empty", func(t *testing.T) {
		helpHome(t)
		swapStdin(t, "\n")
		if err := providerCmd([]string{"provider", "add", "remote-magpie", "-", "url=http://127.0.0.1:1", "id=office"}); err == nil {
			t.Fatal("an empty stdin taken as a key")
		}
		if _, err := provider.Find("office"); err == nil {
			t.Fatal("added with no key")
		}
	})
}
