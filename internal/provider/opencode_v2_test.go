package provider

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// opencodeChat is OpenCode 2.4.4's own chat request to Zen's free tier, as a
// recording proxy saw it on 2026-12-02 (CorrectRoad on X; 2.2.5's on
// 2026-11-01 for #3491): its headers in order, its tools and its
// environment block.
type opencodeChat struct {
	Headers     [][2]string `json:"headers"`
	Environment string      `json:"environment"`
	Tools       []struct {
		Function struct {
			Name       string          `json:"name"`
			Parameters json.RawMessage `json:"parameters"`
			Strict     *bool           `json:"strict"`
		} `json:"function"`
	} `json:"tools"`
}

func loadOpenCodeChat(t *testing.T) opencodeChat {
	t.Helper()
	b, err := os.ReadFile("testdata/opencode-2.4.4-chat.json")
	if err != nil {
		t.Fatal(err)
	}
	var c opencodeChat
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func (c opencodeChat) header(name string) string {
	for _, h := range c.Headers {
		if strings.EqualFold(h[0], name) {
			return h[1]
		}
	}
	return ""
}

func sha1Hex(s string) string {
	sum := sha1.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

// OpenCode's project id (packages/core/src/project.ts): sha1 of
// git-remote:host/path in a repository with a remote (origin, else the
// first), else of directory: and the repository's root or the folder.
func TestOpenCodeProjectIs244s(t *testing.T) {
	c := loadOpenCodeChat(t)
	if runtime.GOOS != "windows" {
		// the folder 2.4.4 ran in, not a repository: the id it sent
		if got := OpenCodeProject("/Users/yetone/runs/zencap244/home/work"); got != c.header("x-opencode-project") {
			t.Errorf("project %q, OpenCode sent %q", got, c.header("x-opencode-project"))
		}
	}
	root := t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	repo := func(name, config string) string {
		d := filepath.Join(root, name)
		os.MkdirAll(filepath.Join(d, ".git"), 0o755)
		os.MkdirAll(filepath.Join(d, "src", "deep"), 0o755)
		os.WriteFile(filepath.Join(d, ".git", "config"), []byte(config), 0o644)
		return d
	}
	plain := filepath.Join(root, "plain")
	os.MkdirAll(plain, 0o755)
	scp := repo("scp", "[core]\n\tbare = false\n[remote \"upstream\"]\n\turl = https://other.test/x/y.git\n[remote \"origin\"]\n\turl = git@GitHub.com:Foo/Bar.git\n\tfetch = +refs/heads/*:refs/remotes/origin/*\n")
	first := repo("first", "[remote \"upstream\"]\n\turl = https://GitLab.com/a/b/\n")
	local := repo("local", "[core]\n\tbare = false\n")
	file := repo("file", "[remote \"origin\"]\n\turl = file:///srv/x.git\n")
	// a worktree: .git is a file naming its gitdir, whose commondir is the
	// main repository's
	wt := filepath.Join(root, "wt")
	os.MkdirAll(wt, 0o755)
	own := filepath.Join(scp, ".git", "worktrees", "wt")
	os.MkdirAll(own, 0o755)
	os.WriteFile(filepath.Join(own, "commondir"), []byte("../..\n"), 0o644)
	os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: "+own+"\n"), 0o644)
	for dir, want := range map[string]string{
		plain:                               "directory:" + plain,
		filepath.Join(scp, "src", "deep"):   "git-remote:github.com/Foo/Bar",
		filepath.Join(first, "src"):         "git-remote:gitlab.com/a/b",
		filepath.Join(local, "src", "deep"): "directory:" + local,
		file:                                "directory:" + file,
		wt:                                  "git-remote:github.com/Foo/Bar",
	} {
		if got := OpenCodeProject(dir); got != sha1Hex(want) {
			t.Errorf("%s: %s, want sha1(%q)", dir, got, want)
		}
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	home, _ = filepath.EvalSymlinks(home)
	if got := OpenCodeProject(""); got != sha1Hex("directory:"+home) {
		t.Errorf("no folder: %s, want the home folder's", got)
	}
}

// The environment block is OpenCode 2.4.4's word for word, said for the
// folder given (#3491: Zen's free tier serves a request as OpenCode's only
// with one).
func TestOpenCodeEnvironmentIs244s(t *testing.T) {
	c := loadOpenCodeChat(t)
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TEMP", tmp)
	t.Setenv("TMP", tmp)
	realTmp, _ := filepath.EvalSymlinks(os.TempDir())
	platform := map[string]string{"windows": "win32"}[runtime.GOOS]
	if platform == "" {
		platform = runtime.GOOS
	}
	dir := filepath.Join(t.TempDir(), "work")
	os.MkdirAll(dir, 0o755)
	want := c.Environment
	want = strings.ReplaceAll(want, "/Users/yetone/runs/zencap244/home/work", dir)
	want = strings.Replace(want, "Platform: darwin", "Platform: "+platform, 1)
	want = strings.Replace(want, "/private/tmp/opencode", filepath.Join(realTmp, "opencode"), 1)
	if got := OpenCodeEnvironment(dir); got != want {
		t.Fatalf("block\n%s\nwant\n%s", got, want)
	}
	if !OpenCodeHasEnvironment("You are OpenCode.\n\n"+c.Environment) || OpenCodeHasEnvironment("<ENV>\n  working directory: /x\n</ENV>") {
		t.Fatal("OpenCode's block is told by <env>, Working directory: and </env>")
	}
	// in a repository's subfolder: the root is the workspace
	repo := filepath.Join(t.TempDir(), "repo")
	sub := filepath.Join(repo, "pkg")
	os.MkdirAll(filepath.Join(repo, ".git"), 0o755)
	os.MkdirAll(sub, 0o755)
	repo, _ = filepath.EvalSymlinks(repo)
	sub, _ = filepath.EvalSymlinks(sub)
	got := OpenCodeEnvironment(sub)
	if !strings.Contains(got, "  Working directory: "+sub+"\n  Workspace root folder: "+repo+"\n  Is directory a git repo: yes\n") {
		t.Fatalf("in a repository:\n%s", got)
	}
}

// The tools a free request offers are OpenCode 2.4.4's, by name and
// parameters, strict false on Chat as its are.
func TestOpenCodeToolsAre244s(t *testing.T) {
	c := loadOpenCodeChat(t)
	var names []string
	for _, tl := range c.Tools {
		names = append(names, tl.Function.Name)
		var want, got any
		_ = json.Unmarshal(tl.Function.Parameters, &want)
		if err := json.Unmarshal([]byte(OpenCodeToolSchemas[tl.Function.Name]), &got); err != nil {
			t.Fatalf("%s: %v", tl.Function.Name, err)
		}
		w, _ := json.Marshal(want)
		g, _ := json.Marshal(got)
		if string(w) != string(g) {
			t.Errorf("%s:\n got %s\nwant %s", tl.Function.Name, g, w)
		}
		if tl.Function.Strict == nil || *tl.Function.Strict {
			t.Fatalf("the capture's %s isn't strict false", tl.Function.Name)
		}
	}
	if !slices.Equal(names, OpenCodeTools) {
		t.Fatalf("tools %v, OpenCode 2.4.4 sent %v", OpenCodeTools, names)
	}
	// the Test button's probe offers them so, with the block
	probe := zenFreeProbe(Chat, `{"model":"m","messages":[{"role":"user","content":"hi"}],"max_tokens":16}`, OpenCodeEnvironment(""))
	var m struct {
		Messages []struct{ Role, Content string }
		Tools    []struct {
			Function struct {
				Name   string
				Strict *bool
			}
		}
		Stream        bool
		StreamOptions map[string]bool `json:"stream_options"`
	}
	if err := json.Unmarshal([]byte(probe), &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Tools) != len(OpenCodeTools) || m.Tools[0].Function.Strict == nil || *m.Tools[0].Function.Strict || !m.Stream || !m.StreamOptions["include_usage"] {
		t.Fatalf("probe %s", probe)
	}
	if len(m.Messages) != 2 || m.Messages[0].Role != "system" || !OpenCodeHasEnvironment(m.Messages[0].Content) {
		t.Fatalf("probe's prompt %s", probe)
	}
	for proto, key := range map[Protocol]string{Responses: "instructions", Anthropic: "system"} {
		var o map[string]any
		_ = json.Unmarshal([]byte(zenFreeProbe(proto, `{"model":"m"}`, OpenCodeEnvironment(""))), &o)
		if s, _ := o[key].(string); !OpenCodeHasEnvironment(s) {
			t.Errorf("%s probe: %s %v", proto, key, o[key])
		}
	}
}

// The version OpenCode's updater says is latest is sent, read at most
// every six hours, never one older than OpenCodeVersion (2.4.4, which gzips its
// bodies as magpie now does) or not a release's.
func TestOpenCodeVersionFromUpdater(t *testing.T) {
	var asked atomic.Int32
	answer := atomic.Value{}
	answer.Store(`{"version":"2.4.6"}`)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		if r.URL.Query().Get("current") == "" {
			w.WriteHeader(400)
			return
		}
		switch a := answer.Load().(string); a {
		case "500":
			w.WriteHeader(500)
		case "redirect":
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
		default:
			w.Write([]byte(a))
		}
	}))
	defer srv.Close()
	for a, want := range map[string]string{
		`{"version":"2.4.6"}`:      "2.4.6",
		`{"version":"2.4.4"}`:      "2.4.4",
		`{"version":"2.4.3"}`:      "",
		`{"version":"2.3.1"}`:      "",
		`{"version":"2.10.0"}`:     "2.10.0",
		`{"version":"2.2.5"}`:      "",
		`{"version":"1.19.0"}`:     "",
		`{"version":"2.5.0-beta"}`: "",
		`{"version":"latest"}`:     "",
		`{"version":3}`:            "",
		`not json`:                 "",
		"500":                      "",
		"redirect":                 "",
	} {
		answer.Store(a)
		if got := openCodeAskVersion(srv.URL, OpenCodeVersion); got != want {
			t.Errorf("%s: %q, want %q", a, got, want)
		}
	}

	answer.Store(`{"version":"2.4.6"}`)
	asked.Store(0)
	openCodeVersion.Lock()
	savedV, savedAt := openCodeVersion.v, openCodeVersion.at
	openCodeVersion.v, openCodeVersion.at = "", time.Time{}
	openCodeVersion.Unlock()
	oldURL := openCodeVersionURL
	openCodeVersionURL = srv.URL
	t.Cleanup(func() {
		openCodeVersion.Lock()
		openCodeVersion.v, openCodeVersion.at, openCodeVersion.asking = savedV, savedAt, false
		openCodeVersion.Unlock()
		openCodeVersionURL = oldURL
	})
	if ua := OpenCodeUserAgent(); ua != "opencode/latest/2.4.4/cli" {
		t.Fatalf("before the updater answers: %q", ua)
	}
	deadline := time.Now().Add(10 * time.Second)
	for OpenCodeUserAgent() != "opencode/latest/2.4.6/cli" {
		if time.Now().After(deadline) {
			t.Fatalf("the updater's version never taken: %q", OpenCodeUserAgent())
		}
		time.Sleep(10 * time.Millisecond)
	}
	for range 5 {
		OpenCodeUserAgent()
	}
	if n := asked.Load(); n != 1 {
		t.Fatalf("updater asked %d times within six hours", n)
	}
	// six hours on, asked again; a read that fails keeps the last
	answer.Store("500")
	openCodeVersion.Lock()
	openCodeVersion.at = time.Now().Add(-openCodeVersionEvery - time.Minute)
	openCodeVersion.Unlock()
	OpenCodeUserAgent()
	for asked.Load() != 2 {
		if time.Now().After(deadline) {
			t.Fatal("not asked again after six hours")
		}
		time.Sleep(10 * time.Millisecond)
	}
	for {
		openCodeVersion.Lock()
		done := !openCodeVersion.asking
		openCodeVersion.Unlock()
		if done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if ua := OpenCodeUserAgent(); ua != "opencode/latest/2.4.6/cli" {
		t.Fatalf("after a failed read: %q", ua)
	}
}
