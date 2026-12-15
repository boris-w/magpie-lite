package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/term"

	"github.com/yetone/magpie/internal/library"
)

const libraryUsage = `magpie library                     what the library gives each agent: MCP servers and skills
  magpie library sync                write it into the agents again (after one is installed, or edited by hand)
  magpie library mcp add <name> <url | command args…> [agents=a,b…] [header=K=V…] [env=K=V…] [timeout=SECS] [call-timeout=SECS] [idle=SECS|never]
                                     header= is for a URL, env= for a command; the program's own words go after --
  magpie library mcp set <name> header=K=V | header-=K | env=K=V | env-=K | timeout=SECS | call-timeout=SECS | idle=SECS|never   change one setting of a server
                                     timeout= is how long an agent waits for the server to start, call-timeout= for one of its tools
                                     idle= is how long a server magpie runs (the router's, Codex's) is kept unused, never to keep it
  magpie library mcp show <name>     print the server as the library keeps it, as JSON
  magpie library mcp agents <name> <a,b…|none>
  magpie library mcp off|on <name>   take it from every agent, project and app, keeping its settings; on gives it back as it was
  magpie library mcp rm <name>
  magpie library mcp router on|off   give each agent one MCP server, magpie, in place of the library's (magpie runs them, once for every agent)
  magpie library mcp router <name> shared|direct   with the router on, share the server through it (the default) or keep it each
                                     agent's own entry, as with the router off: for one that reads its project from the folder it starts in
  magpie library skill agents <name> <a,b…|none>
  magpie library skill router on|off   give each agent one skill, magpie-skills, that lists the library's: it reads the one a task needs
  magpie library skill router-name <name>|--default   call that skill <name> in place of magpie-skills (lowercase letters,
                                     digits and hyphens), in every agent at once; --default for magpie-skills again
  magpie library skill router <name> routed|direct   with the router on, list the skill there (the default) or keep it each agent's own
  magpie library skill off-here <name>   disable a skill without removing its client assignments
  magpie library skill on-here <name>    …and on again here
  magpie library skill hand-over <name…>|--all   move skills kept in ~/.agents/skills into the library's folder: the agents that read them
                                     there keep them, ticked, and you can turn each off
  magpie library skill hand-back <name>  …and back into ~/.agents/skills, where those agents read it whatever is ticked
  magpie library skill take-over <name…>|--new   bring skills found in the agents into the library, out of ~/.agents/skills too:
                                     each goes to the agents that had it and the agents most skills are ticked for
  magpie library skill rm <name> [--no-backup]   (skills are installed from the app's Library page)
                                     its folder goes to magpie's backups; --no-backup deletes it (a folder of yours it links to stays)
  magpie library skill rm --all [--yes] [--no-backup]   every skill out of the library and the agents (asks first; --yes doesn't)
  magpie library skill rm --gone [--yes] [--no-backup]  every skill an update found removed from its source (asks first; --yes doesn't)
  magpie library skill update [name] fetch a skill from GitHub again; with no name, every one from there
                                     (one changed here is left as it is; update it by name with --replace-edits)
  magpie library skill how link|copy [agent]   give skills as links to the library's or as copies: every agent's way, or one agent's
  magpie library skill how default <agent>     the agent goes the library's way again
  magpie library skill where agents|shared     skills go to the agents ticked, or also into ~/.agents/skills for every agent and tool that reads it
  magpie library skill auto-update on|off      fetch each skill from GitHub or git again by itself when it changes there (one changed here stays)
  magpie library skill skip-found <agent,…>|none   the agents whose own skills aren't listed or offered to take over (none: every agent's are)
  magpie library skill use-library <name> <agent>   an agent's own skill by that name is in the way: set it aside, link the library's
  magpie library skill keep-own <name> <agent>      …or keep the agent's, and take the agent off the library's
  magpie library skill own-way keep|library|ask     from now on, an agent's own skill by a library skill's name is kept (the library's
                                     not put over it, and unsaid), set aside for the library's, or asked about each time
  magpie library skill diff <name> <path>           what differs between the library's skill and an agent's own copy at <path>
  magpie library skill pick <name> library|<path>   the library's wins, or the agent's copy at <path> becomes the library's
                                     (the library's kept with the backups); every agent's own copy goes to the backups
`

// libraryCmd is magpie library …: MCP servers and skills
// magpie keeps once and writes into every agent.
func libraryCmd(args []string) error {
	if len(args) < 2 {
		return libraryStatus()
	}
	var (
		res      *library.Result
		err      error
		unused   string // a server just added that no agent is given
		assigned bool
	)
	switch sub, rest := args[1], args[2:]; sub {
	case "sync":
		res, err = library.Sync()
	case "mcp":
		switch {
		case len(rest) >= 3 && rest[0] == "add" && !strings.HasPrefix(rest[1], "-"):
			var cmd, agents []string
			var o library.ServerOpts
			if cmd, o, err = library.SplitServerWords(rest[2:]); err != nil {
				return err
			}
			for _, v := range o.Agents {
				var as []string
				if as, err = libraryAgents(v, "mcp"); err != nil {
					return err
				}
				agents = append(agents, as...)
			}
			var s library.Server
			if s, err = library.ServerOf(rest[1], cmd); err != nil {
				return err
			}
			if o.HasAgent {
				s.Agents = agents
			}
			if err = o.Apply(&s); err != nil {
				return err
			}
			res, err = library.SaveServer("", s)
			if len(s.Agents) == 0 {
				unused = s.Name
			}
		case len(rest) >= 3 && rest[0] == "set" && !strings.HasPrefix(rest[1], "-"):
			// header, env, timeouts and idle of a server in the library, one at a time (#6111)
			var cmd []string
			var o library.ServerOpts
			if cmd, o, err = library.SplitServerWords(rest[2:]); err != nil {
				return err
			}
			if len(cmd) > 0 || o.HasAgent {
				return fmt.Errorf("set takes header=K=V, env=K=V, header-=K, env-=K, timeout=SECS, call-timeout=SECS and idle=SECS|never, not %q", strings.Join(cmd, " "))
			}
			res, err = library.SetServer(rest[1], o)
		case len(rest) == 2 && rest[0] == "show" && !strings.HasPrefix(rest[1], "-"):
			v, rerr := library.Read(nil)
			if rerr != nil {
				return rerr
			}
			for _, s := range v.Servers {
				if s.Name == rest[1] {
					b, _ := json.MarshalIndent(s.Server, "", "  ")
					fmt.Println(string(b))
					return nil
				}
			}
			return fmt.Errorf("no server called %s", rest[1])
		case len(rest) == 3 && rest[0] == "agents":
			var as []string
			if as, err = libraryAgents(rest[2], "mcp"); err == nil {
				res, err = library.ServerAgents(rest[1], as)
				assigned = err == nil
			}
		case len(rest) == 2 && (rest[0] == "on" || rest[0] == "off") && !strings.HasPrefix(rest[1], "-"):
			// off for everyone, kept with its settings; on again as it was
			res, err = library.ServerOn(rest[1], rest[0] == "on")
		case len(rest) == 2 && rest[0] == "rm":
			res, err = library.RemoveServer(rest[1])
		case len(rest) == 2 && (rest[0] == "router" || rest[0] == "hub") && (rest[1] == "on" || rest[1] == "off"):
			res, err = library.SetMCPHub(rest[1] == "on")
		case len(rest) == 3 && (rest[0] == "router" || rest[0] == "hub") && (rest[2] == "shared" || rest[2] == "direct") && !strings.HasPrefix(rest[1], "-"):
			// a server out of the hub, each agent's own entry (#4382)
			res, err = library.ServerHub(rest[1], rest[2] == "direct")
		default:
			return fmt.Errorf("usage:\n  %s", libraryUsage)
		}
	case "skill", "skills":
		switch {
		case len(rest) == 3 && rest[0] == "agents":
			var as []string
			if as, err = libraryAgents(rest[2], "skills"); err == nil {
				res, err = library.SkillAgents(rest[1], as)
				assigned = err == nil
			}
		case len(rest) >= 2 && rest[0] == "rm" && slices.Contains(rest[1:], "--gone"):
			if res, err = removeGoneSkills(rest[1:]); res == nil && err == nil {
				return nil
			}
		case len(rest) >= 2 && rest[0] == "rm" && slices.Contains(rest[1:], "--all"):
			if res, err = removeEverySkill(rest[1:]); res == nil && err == nil {
				return nil
			}
		case len(rest) == 2 && rest[0] == "router" && (rest[1] == "on" || rest[1] == "off"):
			res, err = library.SetSkillRouter(rest[1] == "on")
		case len(rest) == 2 && rest[0] == "router-name" && (rest[1] == "--default" || !strings.HasPrefix(rest[1], "-")):
			name := rest[1]
			if name == "--default" {
				name = ""
			}
			res, err = library.SetSkillRouterName(name)
		case len(rest) == 3 && rest[0] == "router" && (rest[2] == "routed" || rest[2] == "direct") && !strings.HasPrefix(rest[1], "-"):
			res, err = library.SkillRouterHow(rest[1], rest[2] == "direct")
		case len(rest) == 2 && (rest[0] == "off-here" || rest[0] == "on-here") && !strings.HasPrefix(rest[1], "-"):
			res, err = library.SkillHere(rest[1], rest[0] == "on-here")
		case len(rest) >= 2 && rest[0] == "hand-over":
			if res, err = handOverSkills(rest[1:]); res == nil && err == nil {
				return nil
			}
		case len(rest) >= 2 && rest[0] == "take-over":
			if res, err = takeOverSkills(rest[1:]); res == nil && err == nil {
				return nil
			}
		case len(rest) == 2 && rest[0] == "hand-back" && !strings.HasPrefix(rest[1], "-"):
			if res, err = library.HandBackSkill(rest[1]); err == nil {
				fmt.Println(green.Render("✓"), rest[1], "is back in", filepath.Join("~", ".agents", "skills", rest[1]))
			}
		case (len(rest) == 2 || len(rest) == 3 && rest[2] == "--no-backup") && rest[0] == "rm" && !strings.HasPrefix(rest[1], "-"):
			res, err = library.RemoveSkillsHow([]string{rest[1]}, len(rest) == 2)
		case len(rest) == 3 && rest[0] == "use-library":
			res, err = library.UseLibrarySkill(rest[1], rest[2])
		case len(rest) == 3 && rest[0] == "keep-own":
			res, err = library.KeepAgentSkill(rest[1], rest[2])
		case len(rest) == 2 && rest[0] == "own-way":
			res, err = library.SetSkillOwnWay(rest[1])
		case len(rest) == 3 && rest[0] == "pick":
			from := ""
			if rest[2] != "library" {
				from = copyPath(rest[2])
			}
			res, err = library.PickSkillCopy(rest[1], from)
		case len(rest) == 3 && rest[0] == "diff":
			return printSkillDiff(rest[1], copyPath(rest[2]))
		case (len(rest) == 2 || len(rest) == 3 && rest[2] == "--replace-edits") && rest[0] == "update" && !strings.HasPrefix(rest[1], "-"):
			// a skill changed here is updated only when asked to be, its
			// changed version kept with the backups (#1449)
			var edited *library.EditedError
			var gone *library.GoneError
			if res, err = library.UpdateSkill(rest[1], len(rest) == 3); err == nil {
				fmt.Println(green.Render("✓"), rest[1], "is up to date")
			} else if errors.As(err, &edited) {
				err = fmt.Errorf("%w\n  magpie library skill update %s --replace-edits  takes the fetched one in its place, keeping yours with the backups", err, rest[1])
			} else if errors.As(err, &gone) {
				// removed there: said, with how to take it out; it's kept till then
				fmt.Println(amber.Render("!"), err)
				fmt.Println(muted.Render("  magpie library skill rm " + rest[1] + "  takes it out (its folder goes to the backups)"))
				return nil
			}
		case len(rest) == 1 && rest[0] == "update":
			// and the skills a folder taken whole added since (vizmoe42 on X)
			if res, err = library.UpdateSkills(); err == nil && len(res.Installed) > 0 {
				fmt.Println(green.Render("✓"), "added from their repositories:", strings.Join(res.Installed, ", "))
			}
		case (len(rest) == 2 || len(rest) == 3) && rest[0] == "how":
			how, agent := rest[1], ""
			if len(rest) == 3 {
				agent = rest[2]
			}
			if how == "default" {
				if agent == "" {
					return fmt.Errorf("usage:\n  %s", libraryUsage)
				}
				how = ""
			}
			res, err = library.SetSkillHow(agent, how)
		case len(rest) == 2 && rest[0] == "where" && (rest[1] == library.SkillsInAgents || rest[1] == library.SkillsInShared):
			res, err = library.SetSkillsWhere(rest[1])
		case len(rest) == 2 && rest[0] == "auto-update" && (rest[1] == "on" || rest[1] == "off"):
			res, err = library.SetAutoUpdateSkills(rest[1] == "on")
		case len(rest) == 2 && rest[0] == "skip-found" && !strings.HasPrefix(rest[1], "-"):
			// agents whose skills aren't looked for (windy on Discord)
			var ids []string
			if rest[1] != "none" {
				for _, q := range strings.Split(rest[1], ",") {
					id, err := library.Takes(strings.TrimSpace(q), "skills")
					if err != nil {
						return err
					}
					ids = append(ids, id)
				}
			}
			if err := library.SetFoundSkip(ids); err != nil {
				return err
			}
			if len(ids) == 0 {
				fmt.Println(green.Render("✓"), "skills are looked for in every agent")
			} else {
				fmt.Println(green.Render("✓"), "skills aren't looked for in:", strings.Join(ids, ", "))
			}
			return nil
		default:
			return fmt.Errorf("usage:\n  %s", libraryUsage)
		}
	case "help", "-h", "--help":
		fmt.Print("  " + libraryUsage)
		return nil
	default:
		return fmt.Errorf("no library command %q\n  %s", sub, libraryUsage)
	}
	if err != nil {
		return err
	}
	if unused != "" && len(res.Changed) == 0 && len(res.Problems) == 0 {
		// a server added with no agents= is given to none, which isn't
		// every agent having it already
		fmt.Println(green.Render("✓"), unused, "is in the library, given to no agent yet")
		fmt.Println(muted.Render("  magpie library mcp agents " + unused + " <a,b…> gives it to them"))
		return nil
	}
	printLibraryResult(res, assigned)
	return nil
}

// removeEverySkill is magpie library skill rm --all [--yes] (#449): every
// skill out of the library, each as rm takes one. It asks first on a
// terminal; with no terminal to ask on, only --yes takes them. A library
// with no skills is said, and answers a nil result.
func removeEverySkill(args []string) (*library.Result, error) {
	yes, keep := false, true
	for _, a := range args {
		switch a {
		case "--all":
		case "--no-backup":
			keep = false
		case "--yes", "-y":
			yes = true
		default:
			return nil, fmt.Errorf("usage:\n  %s", libraryUsage)
		}
	}
	v, err := library.Read(nil)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, s := range v.Skills {
		names = append(names, s.Name)
	}
	if len(names) == 0 {
		fmt.Println(green.Render("✓"), "the library has no skills")
		return nil, nil
	}
	if !yes {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return nil, fmt.Errorf("this removes all %s; run it with --yes to do so without being asked", plural(len(names), "skill"))
		}
		where := "Folders magpie keeps go to its backups"
		if !keep {
			where = "Folders magpie keeps are deleted, with no backup"
		}
		fmt.Printf("Remove all %s (%s) from the library and every agent? %s; folders of your own are only unlinked. [y/N] ",
			plural(len(names), "skill"), strings.Join(names, ", "), where)
		line, _ := stdin().ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
			return nil, fmt.Errorf("nothing removed")
		}
	}
	res, err := library.RemoveSkillsHow(names, keep)
	if err != nil {
		return nil, err
	}
	gone := 0
	for _, n := range names {
		if !slices.ContainsFunc(res.Unremoved, func(p library.Problem) bool { return p.What == "skill:"+n }) {
			gone++
		}
	}
	fmt.Println(green.Render("✓"), plural(gone, "skill"), "removed")
	return res, nil
}

// removeGoneSkills is magpie library skill rm --gone: every skill an
// update or a check found its source without, asked about first, naming
// the ones changed here.
func removeGoneSkills(args []string) (*library.Result, error) {
	yes, keep := false, true
	for _, a := range args {
		switch a {
		case "--gone":
		case "--no-backup":
			keep = false
		case "--yes", "-y":
			yes = true
		default:
			return nil, fmt.Errorf("usage:\n  %s", libraryUsage)
		}
	}
	v, err := library.Read(nil)
	if err != nil {
		return nil, err
	}
	var names, shown []string
	for _, s := range v.Skills {
		if s.Gone == "" {
			continue
		}
		names = append(names, s.Name)
		if s.Edited {
			shown = append(shown, s.Name+" (changed here)")
		} else {
			shown = append(shown, s.Name)
		}
	}
	if len(names) == 0 {
		fmt.Println(green.Render("✓"), "no skill is removed from its source", muted.Render("(magpie library skill update finds them)"))
		return nil, nil
	}
	if !yes {
		if !term.IsTerminal(int(os.Stdin.Fd())) {
			return nil, fmt.Errorf("this removes %s removed from their source; run it with --yes to do so without being asked", plural(len(names), "skill"))
		}
		where := "The library's folders go to magpie's backups."
		if !keep {
			where = "The library's folders are deleted, with no backup."
		}
		fmt.Printf("Remove %s removed from their source (%s) from the library and every agent? %s [y/N] ",
			plural(len(names), "skill"), strings.Join(shown, ", "), where)
		line, _ := stdin().ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(line)); a != "y" && a != "yes" {
			return nil, fmt.Errorf("nothing removed")
		}
	}
	res, err := library.RemoveGoneSkillsHow(names, keep)
	if err != nil {
		return nil, err
	}
	n := 0
	for _, name := range names {
		if !slices.ContainsFunc(res.Unremoved, func(p library.Problem) bool { return p.What == "skill:"+name }) {
			n++
		}
	}
	fmt.Println(green.Render("✓"), plural(n, "skill"), "removed")
	return res, nil
}

// agentList is a comma list of agents; none (or nothing) is no agent.
func agentList(s string) []string {
	out := []string{}
	for _, a := range strings.Split(s, ",") {
		if a = strings.TrimSpace(a); a != "" && a != "none" {
			out = append(out, a)
		}
	}
	return out
}

// libraryAgents is agentList with each agent's id, refused when the library
// has no place in it for kind.
func libraryAgents(s, kind string) ([]string, error) {
	out := []string{}
	for _, a := range agentList(s) {
		id, err := library.Takes(a, kind)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

func printLibraryResult(res *library.Result, assigned bool) {
	if assigned && len(res.Changed) == 0 && len(res.Problems) == 0 {
		fmt.Println(green.Render("✓"), "agent selection saved in the library")
	} else if len(res.Changed) == 0 {
		fmt.Println(green.Render("✓"), "every agent already has it")
	} else {
		fmt.Println(green.Render("✓"), "written into", strings.Join(res.Changed, ", "))
	}
	for _, p := range res.Problems {
		fmt.Println(amber.Render("!"), p.Agent, muted.Render(p.What+":"), p.Error)
		if n, ok := strings.CutPrefix(p.What, "skill:"); ok && p.Own {
			fmt.Println(muted.Render("  use the library's (the agent's kept aside): magpie library skill use-library " + n + " " + p.Agent))
			fmt.Println(muted.Render("  or keep the agent's:                       magpie library skill keep-own " + n + " " + p.Agent))
		}
	}
	if len(res.Updated) > 0 {
		fmt.Println(green.Render("✓"), "up to date:", strings.Join(res.Updated, ", "))
	}
	for _, p := range res.Unupdated {
		fmt.Println(amber.Render("!"), strings.TrimPrefix(p.What, "skill:"), muted.Render("not updated:"), p.Error)
	}
	if len(res.Gone) > 0 {
		fmt.Println(amber.Render("!"), "removed from their source:", strings.Join(res.Gone, ", "))
		fmt.Println(muted.Render("  kept here till you take them out: magpie library skill rm --gone"))
	}
	for _, p := range res.Unremoved {
		fmt.Println(amber.Render("!"), strings.TrimPrefix(p.What, "skill:"), muted.Render("not removed:"), p.Error)
	}
	for _, m := range res.Missing {
		fmt.Println(amber.Render("!"), "the library no longer has", m)
	}
	if res.Backup != "" {
		fmt.Println(muted.Render("  what was there before is kept in " + res.Backup))
	}
}

func libraryStatus() error {
	v, err := library.Read(nil)
	if err != nil {
		return err
	}
	on := func(ids []string) string {
		if len(ids) == 0 {
			return muted.Render("no agent")
		}
		return strings.Join(ids, ", ")
	}
	// a skill's or server's agents as the page lists them (windy on
	// Discord): those here, and one not installed here only while it still
	// holds that kind, to be taken out. A tick for an agent that isn't
	// here is kept in the library for the day it is, and not listed.
	listed := map[string]library.AgentView{}
	for _, a := range v.Agents {
		listed[a.ID] = a
	}
	here := func(ids []string, holds func(library.AgentView) string) []string {
		out := []string{}
		for _, id := range ids {
			a, ok := listed[id]
			switch {
			case !ok:
			case !a.Gone:
				out = append(out, id)
			case holds(a) != "":
				out = append(out, id+muted.Render(" (not installed here)"))
			}
		}
		return out
	}
	skillsOf := func(a library.AgentView) string { return a.Skills }
	mcpOf := func(a library.AgentView) string { return a.MCP }
	fmt.Println(bold.Render("MCP servers"))
	if len(v.Servers) == 0 {
		fmt.Println(" ", muted.Render("none yet"))
	}
	for _, s := range v.Servers {
		what := s.URL
		if s.Command != "" {
			what = strings.TrimSpace(s.Command + " " + strings.Join(s.Args, " "))
		}
		fmt.Printf("  %s %s → %s\n", bold.Render(s.Name), muted.Render(what), on(here(s.Agents, mcpOf)))
		if s.Hub == library.HubDirect {
			fmt.Println("   ", muted.Render("direct: each agent's own entry, never through the hub · magpie library mcp hub "+s.Name+" shared"))
		}
		for a, e := range s.Problems {
			fmt.Println("   ", amber.Render("!"), a, muted.Render(e))
		}
	}
	if v.MCPHub {
		var given []string
		keep := map[string][]string{}
		for _, a := range v.Agents {
			switch a.Hub {
			case "":
			case "on":
				given = append(given, a.ID)
			default:
				keep[a.Hub] = append(keep[a.Hub], a.ID)
			}
		}
		fmt.Printf("  %s → %s\n", bold.Render("magpie")+muted.Render(" (one server in place of these, at "+v.HubPath+"<agent>)"), on(given))
		for _, why := range []string{"no-remote", "commands", "taken", "own"} {
			if len(keep[why]) == 0 {
				continue
			}
			say := map[string]string{
				"no-remote": "keeps each server's own entry, so its servers stay when it leaves magpie's gateway",
				"commands":  "runs only servers it starts as a command, so it keeps each server's own entry",
				"taken":     "a library server is called magpie, so each agent keeps each server's own entry",
				"own":       "has an MCP server called magpie of its own, so it keeps each server's own entry",
			}[why]
			fmt.Println("   ", amber.Render("!"), strings.Join(keep[why], ", "), muted.Render(say))
		}
	}
	var found, own []string
	for _, f := range v.FoundServers {
		if f.Own {
			own = append(own, f.Server.Name+muted.Render(" ("+strings.Join(f.Server.Agents, ", ")+"'s own)"))
		} else {
			found = append(found, f.Server.Name+muted.Render(" ("+strings.Join(f.Server.Agents, ", ")+")"))
		}
	}
	if len(found) > 0 {
		fmt.Println(" ", muted.Render("in your agents, not in the library:"), strings.Join(found, ", "))
	}
	if len(own) > 0 {
		fmt.Println(" ", muted.Render("added by the agent itself, left as they are:"), strings.Join(own, ", "))
	}
	fmt.Println(bold.Render("Skills"))
	if len(v.Skills) == 0 {
		fmt.Println(" ", muted.Render("none yet"))
	}
	for _, s := range v.Skills {
		fmt.Printf("  %s → %s\n", bold.Render(s.Name), on(here(s.Agents, skillsOf)))
		if s.Missing {
			fmt.Println("   ", amber.Render("!"), muted.Render("its folder is gone"))
		}
		if s.Gone != "" {
			fmt.Println("   ", amber.Render("!"), muted.Render("removed from "+s.Source+" · magpie library skill rm --gone"))
		}
		if s.OffHere {
			fmt.Println("   ", muted.Render("off on this computer · magpie library skill on-here "+s.Name))
		}
	}
	fmt.Println(muted.Render("  kept in " + v.Dir + " · magpie library help"))
	return nil
}

// takeOverSkills is magpie library skill take-over: the skills named, or
// with --new every one found in the agents that the Library page offers
// to take over, brought into the library's folder. Each taken over is
// said, and where it went.
func takeOverSkills(args []string) (*library.Result, error) {
	names := args
	if slices.Contains(args, "--new") {
		if len(args) != 1 {
			return nil, fmt.Errorf("usage:\n  %s", libraryUsage)
		}
		var err error
		if names, err = library.NewFoundSkills(); err != nil {
			return nil, err
		}
		if len(names) == 0 {
			fmt.Println(muted.Render("No new skill in the agents to take over."))
			return nil, nil
		}
	} else if slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "-") }) {
		return nil, fmt.Errorf("usage:\n  %s", libraryUsage)
	}
	res, err := library.TakeOverSkills(names)
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		if slices.ContainsFunc(res.Unimported, func(p library.Problem) bool { return p.What == "skill:"+n }) {
			continue
		}
		fmt.Println(green.Render("✓"), n, "is in the library:", library.SkillPath(n))
	}
	for _, p := range res.Unimported {
		fmt.Println(amber.Render("!"), strings.TrimPrefix(p.What, "skill:"), "stays where it was:", p.Error)
	}
	return res, nil
}

// handOverSkills is magpie library skill hand-over: the skills named, or
// with --all every one the library keeps in ~/.agents/skills, moved into
// the library's folder. Each moved is said, and where it went.
func handOverSkills(args []string) (*library.Result, error) {
	names := args
	if slices.Contains(args, "--all") {
		if len(args) != 1 {
			return nil, fmt.Errorf("usage:\n  %s", libraryUsage)
		}
		var err error
		if names, err = library.SharedSkills(); err != nil {
			return nil, err
		}
		if len(names) == 0 {
			fmt.Println(muted.Render("No skill of the library's is kept in ~/.agents/skills."))
			return nil, nil
		}
	} else if slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "-") }) {
		return nil, fmt.Errorf("usage:\n  %s", libraryUsage)
	}
	res, err := library.HandOverSkills(names)
	if err != nil {
		return nil, err
	}
	for _, n := range names {
		if slices.ContainsFunc(res.Unmoved, func(p library.Problem) bool { return p.What == "skill:"+n }) {
			continue
		}
		fmt.Println(green.Render("✓"), n, "is in the library's folder:", library.SkillPath(n))
	}
	for _, p := range res.Unmoved {
		fmt.Println(amber.Render("!"), strings.TrimPrefix(p.What, "skill:"), "stays where it was:", p.Error)
	}
	return res, nil
}

// copyPath is an agent's copy's path as the library lists it: absolute,
// "~/" the home folder.
func copyPath(p string) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		if h, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(h, rest)
		}
	}
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

// printSkillDiff prints what differs between the library's skill and an
// agent's own copy of it, file by file (#9872): "-" the library's, "+"
// the copy's.
func printSkillDiff(name, path string) error {
	ds, err := library.SkillCopyDiff(name, path)
	if err != nil {
		return err
	}
	if len(ds) == 0 {
		fmt.Println(green.Render("✓"), "the same files")
		return nil
	}
	for _, d := range ds {
		fmt.Println(muted.Render("── " + d.Path))
		if d.Binary {
			fmt.Println("  (not text: the two differ)")
			continue
		}
		for _, l := range d.Lines {
			switch l.Op {
			case "-":
				fmt.Println(amber.Render("- " + l.Text))
			case "+":
				fmt.Println(green.Render("+ " + l.Text))
			case "…":
				fmt.Println(muted.Render("  …"))
			default:
				fmt.Println("  " + l.Text)
			}
		}
		if d.Cut {
			fmt.Println(muted.Render("  … (too long to show whole)"))
		}
	}
	return nil
}
