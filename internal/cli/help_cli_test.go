package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"time"
)

// helpHome points the home and every config, cache and data folder into
// one new folder, and gives it.
func helpHome(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for k, v := range map[string]string{
		"HOME": root, "USERPROFILE": root,
		"XDG_CONFIG_HOME": filepath.Join(root, ".config"),
		"XDG_CACHE_HOME":  filepath.Join(root, ".cache"),
		"XDG_DATA_HOME":   filepath.Join(root, ".local", "share"),
		"XDG_STATE_HOME":  filepath.Join(root, ".local", "state"),
		"APPDATA":         filepath.Join(root, "AppData", "Roaming"),
		"LOCALAPPDATA":    filepath.Join(root, "AppData", "Local"),
		"SNOW_CONFIG_DIR": "",
		"DSH_HOME":        "",
	} {
		t.Setenv(k, v)
	}
	return root
}

// tree is every file and folder under root, with each file's bytes and
// time.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		if d.IsDir() {
			out[rel] = "dir"
			return nil
		}
		b, _ := os.ReadFile(p)
		info, _ := d.Info()
		out[rel] = string(b) + "@" + info.ModTime().String()
		return nil
	})
	return out
}

// runHung is how long a run a test started may take before it is called
// hung (a gateway started, a window waited on): far past what a loaded
// machine takes, where 20s wasn't (#8611, load ~140 on 32 cores).
const runHung = 5 * time.Minute

// endHung ends the test binary when a run a test started never came back,
// as go test's -timeout does, with every goroutine's stack. A test can't
// fail and go on beside its run: the run outlives the fakes the test's
// Cleanup takes back and calls the real ones under the tests after it
// (#8611: the real plugin.EndHosts ended the plugin hosts of every later
// test). The panic is raised off the test's goroutine, so no Cleanup runs
// under the run either.
func endHung(what string) {
	debug.SetTraceback("all")
	go func() { panic(what + " didn't come back in " + runHung.String()) }()
	select {}
}

// runOut runs magpie with args and gives what it printed. It waits for
// the run however long a loaded machine takes, so the run never outlives
// the test's fakes; one that doesn't come back in runHung ends the binary.
func runOut(t *testing.T, args ...string) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	var out strings.Builder
	read := make(chan struct{})
	go func() {
		b, _ := io.ReadAll(r)
		out.Write(b)
		close(read)
	}()
	done := make(chan error, 1)
	go func() { done <- run(args) }()
	select {
	case err = <-done:
	case <-time.After(runHung):
		os.Stdout = old
		endHung("magpie " + strings.Join(args, " "))
	}
	w.Close()
	os.Stdout = old
	<-read
	r.Close()
	return out.String(), err
}

// runCommands are the commands run's switch dispatches on, read from
// main.go, so a command added there is covered without a list to keep.
func runCommands(t *testing.T) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var cmds []string
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "run" {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			sw, ok := n.(*ast.SwitchStmt)
			if !ok {
				return true
			}
			if ix, ok := sw.Tag.(*ast.IndexExpr); !ok || types(ix) != "args[0]" {
				return true
			}
			for _, s := range sw.Body.List {
				for _, e := range s.(*ast.CaseClause).List {
					if lit, ok := e.(*ast.BasicLit); ok {
						v, _ := strconv.Unquote(lit.Value)
						cmds = append(cmds, v)
					}
				}
			}
			return false
		})
	}
	if len(cmds) < 24 {
		t.Fatalf("read %d commands from run's switch: %v", len(cmds), cmds)
	}
	return append(cmds, "healthcheck", "heap", "cpu", "goroutines", "mtls", "https", "lan")
}

func types(ix *ast.IndexExpr) string {
	id, ok := ix.X.(*ast.Ident)
	lit, ok2 := ix.Index.(*ast.BasicLit)
	if !ok || !ok2 {
		return ""
	}
	return id.Name + "[" + lit.Value + "]"
}
