package library

import (
	"strings"
	"testing"
)

// gitToken is a token typed as an address's user name: letters and
// digits no id, port or hash in a test spells.
const gitToken = "ghp_0123456789abcdefSECRET"

// #8178: a token typed as the user name of an http(s) address has no
// password for gitSource to refuse it by. It is left out of the source,
// however it is typed; a password is still refused, and an SSH address
// keeps its user.
func TestGitSourceLeavesTheTypedTokenOut(t *testing.T) {
	for in, repo := range map[string]string{
		"https://" + gitToken + "@gitlab.example.com/team/skills.git":                    "https://gitlab.example.com/team/skills.git",
		"http://" + gitToken + "@10.0.0.5/team/skills":                                   "http://10.0.0.5/team/skills",
		"HTTPS://" + gitToken + "@gitlab.example.com/team/skills":                        "HTTPS://gitlab.example.com/team/skills",
		"https://" + gitToken + "@gitlab.example.com/team/skills/-/tree/main/skills/pdf": "https://gitlab.example.com/team/skills",
		gitToken + "@gitlab.example.com/team/skills":                                     "https://gitlab.example.com/team/skills",
		"https://me@bitbucket.org/team/skills.git":                                       "https://bitbucket.org/team/skills.git",
		"ssh://git@gitlab.example.com:2222/team/skills.git":                              "ssh://git@gitlab.example.com:2222/team/skills.git",
		"git@gitlab.example.com:team/skills.git":                                         "git@gitlab.example.com:team/skills.git",
	} {
		src, ok, err := gitSource(in)
		if !ok || err != nil {
			t.Errorf("%s: ok %v, %v", in, ok, err)
			continue
		}
		if src.Repo != repo {
			t.Errorf("%s: repository %q, want %q", in, src.Repo, repo)
		}
		if strings.Contains(src.String(), gitToken) {
			t.Errorf("%s: shown as %s", in, src.String())
		}
	}
	if _, ok, err := gitSource("https://me:" + gitToken + "@gitlab.example.com/team/skills.git"); !ok || err == nil || strings.Contains(err.Error(), gitToken) {
		t.Errorf("a password isn't refused, or the refusal names it: %v", err)
	}
}
