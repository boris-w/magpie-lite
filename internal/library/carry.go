package library

import (
	"cmp"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Bundle is the library as a backup carries it to another computer: the
// instruction sets and the one on, what each agent gets besides, the MCP
// servers, the skills with their files and the subagents. What magpie
// wrote into each agent (Applied, the subagents' files among it) is this
// computer's own and stays out. It is made the
// same way every time — no times, everything in order — so two computers
// with the same library carry the same bundle.
type CarriedSkill struct {
	Name   string            `json:"name"`
	Source *Source           `json:"source,omitempty"`
	Agents []string          `json:"agents"`
	Files  map[string][]byte `json:"files"`          // by path in the folder, with /
	Exec   []string          `json:"exec,omitempty"` // the files that run
	Left   []string          `json:"left,omitempty"` // files too big to carry
	// Called is the name its SKILL.md gives, when that isn't Name
	Called string `json:"called,omitempty"`
	// Note is the user's note on it (Skill.Note)
	Note string `json:"note,omitempty"`
	// Router is Skill.Router: direct, kept out of the skill router
	Router string `json:"router,omitempty"`
	// From is the repository the skill was traced to on the computer that
	// made the bundle (Skill.From, skill_from.go), when it isn't a source
	// the skill carries itself: the lock, a checkout, CC Switch's record or
	// an install-again there. What traced it is that computer's own files,
	// so without this the other computer groups the skill under "this
	// computer". Bundles from before this have none.
	From string `json:"from,omitempty"`
	// Fetch is a skill carried as its source (skill_carry.go): the other
	// computer fetches it from there, at the version Hash names (Commit
	// too, for a git repository's), and Files are only what fit, standing
	// in until then. A magpie from before this leaves it out and writes
	// the files, as it did.
	Fetch  bool   `json:"fetch,omitempty"`
	Hash   string `json:"hash,omitempty"`
	Commit string `json:"commit,omitempty"`
}

func orNone(xs []string) []string {
	if xs == nil {
		return []string{}
	}
	return xs
}

// readSkillsMax is readSkills with a file's and the whole's budget given.
func readSkillsMax(dirs []string, perFile, all int64) []*CarriedSkill {
	type file struct {
		skill  int
		rel, p string
		size   int64
		runs   bool
	}
	var files []file
	out := make([]*CarriedSkill, len(dirs))
	for i, dir := range dirs {
		out[i] = &CarriedSkill{Files: map[string][]byte{}}
		filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if p != dir && SkipInSkill(d.Name()) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if p != dir && fromInstall(d.Name(), d.IsDir(), false) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				return nil
			}
			if !d.Type().IsRegular() || d.Name() == marker {
				return nil
			}
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return nil
			}
			fi, err := d.Info()
			if err != nil {
				return nil
			}
			files = append(files, file{i, filepath.ToSlash(rel), p, fi.Size(), fi.Mode().Perm()&0o111 != 0})
			return nil
		})
	}
	// smallest first, and the same order for the same files every time
	slices.SortFunc(files, func(a, b file) int {
		return cmp.Or(cmp.Compare(a.size, b.size), cmp.Compare(a.skill, b.skill), strings.Compare(a.rel, b.rel))
	})
	budget := all
	for _, f := range files {
		c := out[f.skill]
		if f.size > perFile || f.size > budget {
			c.Left = append(c.Left, f.rel)
			continue
		}
		data, err := os.ReadFile(f.p)
		if err != nil {
			continue
		}
		if n := int64(len(data)); n > perFile || n > budget { // grew since
			c.Left = append(c.Left, f.rel)
			continue
		}
		budget -= int64(len(data))
		c.Files[f.rel] = data
		if f.runs {
			c.Exec = append(c.Exec, f.rel)
		}
	}
	for _, c := range out {
		slices.Sort(c.Exec)
		slices.Sort(c.Left)
	}
	return out
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}
