package agent

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Every HTTP client magpie reaches a running agent with goes through
// liveTransport, and every other connection is one of those known to be
// kept from the preview: a new one is judged for it here.
func TestAgentConnectionsKnowThePreview(t *testing.T) {
	// magpie's own gateway, asked whether it answers, and the release
	// channels CLIs update from: no agent's
	gateway := map[string]bool{"reach.go": true, "codex_proxy.go": true, "cliupdate.go": true}
	// connections that aren't HTTP clients, each kept from the preview
	// where it is made (miniqRPC, dimConnect), or magpie's own gateway
	// (wsl.go's wslViaListening)
	dials := map[string]bool{"miniq.go": true, "dim_daemon_other.go": true, "dim_daemon_windows.go": true, "wsl.go": true, "avibe.go": true, "shelley.go": true}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var bad, dialed []string
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CompositeLit:
				if !isSel(n.Type, "http", "Client") || gateway[name] {
					return true
				}
				guarded := false
				for _, e := range n.Elts {
					if kv, ok := e.(*ast.KeyValueExpr); ok && isIdent(kv.Key, "Transport") {
						if call, ok := kv.Value.(*ast.CallExpr); ok && isIdent(call.Fun, "liveTransport") {
							guarded = true
						}
					}
				}
				if !guarded {
					bad = append(bad, fset.Position(n.Pos()).String())
				}
			case *ast.CallExpr:
				if s, ok := n.Fun.(*ast.SelectorExpr); ok && (strings.HasPrefix(s.Sel.Name, "Dial") || s.Sel.Name == "DialContext") && !dials[name] {
					dialed = append(dialed, fset.Position(n.Pos()).String())
				}
			}
			return true
		})
	}
	sort.Strings(bad)
	for _, p := range bad {
		t.Errorf("%s: an http.Client without Transport: liveTransport(…) reaches a running agent from the disconnect preview", p)
	}
	for _, p := range dialed {
		t.Errorf("%s: a connection made outside an HTTP client: keep it from the disconnect preview (disconnectDryRun) and list the file here", p)
	}
}

func isSel(e ast.Expr, pkg, name string) bool {
	s, ok := e.(*ast.SelectorExpr)
	return ok && s.Sel.Name == name && isIdent(s.X, pkg)
}

func isIdent(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}
