package library

import (
	"os"
	"path/filepath"
	"slices"
	"sort"
)

// OwnResource is something the project's own files already give an agent,
// that magpie didn't place (#7245, #7247): shown read-only, never changed
// or taken away. Credentials never go in it: a server's URL, arguments and
// environment stay in the project's file, only its transport is read.
type OwnResource struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Agent       string `json:"agent,omitempty"`
	Event       string `json:"event,omitempty"`
	Description string `json:"description,omitempty"`
	Transport   string `json:"transport,omitempty"`
}

// ownResources reads, by kind (skills, servers, hooks, subagents), what the
// project's folder has that magpie didn't write. A file it can't read or a
// link out of the folder is left out: unknown, never a wrong list.
func (p *Project) ownResources() map[string][]OwnResource {
	out := map[string][]OwnResource{}
	var dirs []string
	for _, rel := range projectSkillsDirs {
		if !slices.Contains(dirs, rel) {
			dirs = append(dirs, rel)
		}
	}
	sort.Strings(dirs)
	for _, rel := range dirs {
		out["skills"] = append(out["skills"], p.ownSkills(rel)...)
	}
	ids := make([]string, 0, len(projectMCPFiles))
	for id := range projectMCPFiles {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	seen := map[string]bool{}
	for _, id := range ids {
		rel, format := p.mcpRel(id)
		if seen[rel] {
			continue
		}
		seen[rel] = true
		out["servers"] = append(out["servers"], p.ownServers(id, rel, format)...)
	}
	for k, rows := range out {
		if len(rows) == 0 {
			delete(out, k)
		}
	}
	return out
}

func (p *Project) ownSkills(rel string) []OwnResource {
	dir := filepath.Join(p.Dir, filepath.FromSlash(rel))
	if p.inside(dir) != nil {
		return nil
	}
	var out []OwnResource
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		path := rel + "/" + e.Name()
		abs := filepath.Join(dir, e.Name())
		if slices.Contains(p.Placed, path) || ours(abs, e.Name()) || p.inside(abs) != nil {
			continue
		}
		if m, ok := readMeta(abs); ok {
			name := e.Name()
			if m.Name != "" {
				name = m.Name
			}
			out = append(out, OwnResource{Name: name, Path: path, Description: m.Description})
		}
	}
	return out
}

func (p *Project) ownServers(id, rel string, format mcpFormat) []OwnResource {
	abs := filepath.Join(p.Dir, filepath.FromSlash(rel))
	if p.inside(abs) != nil || !exists(abs) {
		return nil
	}
	f := &mcpFile{Path: abs, Format: format}
	entries, err := f.entries()
	if err != nil {
		return nil
	}
	var out []OwnResource
	for name, entry := range entries {
		if slices.Contains(p.Wrote[rel], name) || id == "codex" && slices.Contains(p.CodexOff, name) {
			continue
		}
		row := OwnResource{Name: name, Path: rel, Agent: id}
		if s, ok := f.decode(name, entry); ok {
			row.Transport = s.Transport
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
