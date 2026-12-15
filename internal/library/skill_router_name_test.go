package library

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A name that some agent can't take for a skill or its folder, or that a
// skill has already (the library's or one in an agent's own folder), is
// refused and the name stays as it was. magpie's own entry by that name,
// the router's before, is no skill of anyone's.
func TestSkillRouterNameRefused(t *testing.T) {
	h := sandbox(t)
	skill(t, filepath.Join(h, "src/pdf"), "pdf", "Read PDFs")
	ok(t)(InstallSkills(filepath.Join(h, "src"), []string{"pdf"}, []string{"claude", "codex"}))
	write(t, filepath.Join(h, ".codex", "skills", "hub", "SKILL.md"), "---\nname: hub\ndescription: mine\n---\n")
	ok(t)(SetSkillRouter(true))
	for _, n := range []string{
		"Skills-Hub", "skills_hub", "skills hub", "-hub", "hub-", "skills--hub", "skills/hub", "..", "技能",
		strings.Repeat("a", 65), "my-claude", "anthropic-hub", "con", "nul", "com1", "lpt9",
		"pdf", // the library's
		"hub", // codex's own
	} {
		if _, err := SetSkillRouterName(n); err == nil {
			t.Errorf("%q was taken", n)
		}
		if got := loaded(t).SkillRouterName; got != "" {
			t.Fatalf("after %q the name is %q", n, got)
		}
	}
	if !routerEntry(filepath.Join(h, ".claude", "skills", RouterSkill)) {
		t.Fatal("a refused name took the router's entry")
	}
	ok(t)(SetSkillRouterName(strings.Repeat("a", 64)))
	ok(t)(SetSkillRouterName("a1-b2"))
	ok(t)(SetSkillRouterName(" skills-hub "))
	if got := loaded(t).SkillRouterName; got != "skills-hub" {
		t.Fatalf("name %q", got)
	}
	// renamed while magpie's entry by a name is still on disk: that entry
	// is magpie's, not a skill in the way
	ok(t)(SetSkillRouterName(RouterSkill))
	if !routerEntry(filepath.Join(h, ".claude", "skills", RouterSkill)) {
		t.Fatal("named magpie-skills by hand, no entry")
	}
}

// Under the user's name, the page's reasons follow it: a library skill
// installed later by that name, or one of the user's own in an agent's
// folder, keeps the agent's links, and either is left as it is.
func TestSkillRouterRenamedTakenOrOwn(t *testing.T) {
	h := sandbox(t)
	src := filepath.Join(h, "src")
	skill(t, filepath.Join(src, "pdf"), "pdf", "Read PDFs")
	ok(t)(InstallSkills(src, []string{"pdf"}, []string{"claude", "codex"}))
	ok(t)(SetSkillRouter(true))
	ok(t)(SetSkillRouterName("hub"))

	// one of the user's own by that name, made in codex's folder after
	own := filepath.Join(h, ".codex", "skills", "hub")
	if err := os.Remove(own); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(own, "SKILL.md"), "---\nname: hub\ndescription: mine\n---\n")
	ok(t)(Sync())
	if got := read(t, filepath.Join(own, "SKILL.md")); !strings.Contains(got, "description: mine") {
		t.Fatalf("the user's own hub was written over: %q", got)
	}
	if why := agentView(t, routerView(t), "codex").SkillRouter; why != routerOwn {
		t.Fatalf("codex: why %q", why)
	}
	if !ours(filepath.Join(h, ".codex", "skills", "pdf"), "pdf") {
		t.Fatal("codex, with a hub of its own, lost pdf's link")
	}

	// a library skill by that name
	skill(t, filepath.Join(src, "hub"), "hub", "A skill of the user's")
	ok(t)(InstallSkills(src, []string{"hub"}, []string{}))
	if why := agentView(t, routerView(t), "claude").SkillRouter; why != routerTaken {
		t.Fatalf("claude: why %q", why)
	}
	if _, err := os.Lstat(filepath.Join(h, ".claude", "skills", "hub")); err == nil {
		t.Fatal("the router's hub stays beside a library skill by that name")
	}
	if !ours(filepath.Join(h, ".claude", "skills", "pdf"), "pdf") {
		t.Fatal("claude, with the name taken, lost pdf's link")
	}
	if slices.ContainsFunc(routerView(t).FoundSkills, func(f FoundSkill) bool { return f.Name == "hub" && slices.Contains(f.Agents, "claude") }) {
		t.Fatal("magpie's entry is offered as a skill found in claude")
	}
}
