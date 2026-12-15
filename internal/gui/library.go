package gui

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/yetone/magpie/internal/library"
	"github.com/yetone/magpie/internal/mcpauth"
	"github.com/yetone/magpie/internal/settings"
)

// The problems of the last change to the library stay on the page until the
// next one, so a reload still says what an agent couldn't be given.
var lastProblems struct {
	sync.Mutex
	p []library.Problem
}

type libraryJSON struct {
	*library.View
	Result *library.Result `json:"result,omitempty"`
	Home   string          `json:"home"` // for the page to show paths under it as ~
	// Problems are every one still standing, the page's list of what an
	// agent couldn't be given: not only those a chip can carry
	Problems []library.Problem `json:"problems,omitempty"`
}

func libraryView(res *library.Result) (libraryJSON, error) { return libraryRead(res, false) }

// libraryRead is libraryView, or with glance the page but for what takes
// reading the agents' skill folders through (library.Glance), for the
// page to show at once while the rest is read (#541).
func libraryRead(res *library.Result, glance bool) (libraryJSON, error) {
	lastProblems.Lock()
	if res != nil {
		lastProblems.p = res.Standing(lastProblems.p)
	}
	p := lastProblems.p
	lastProblems.Unlock()
	read := library.Read
	if glance {
		read = library.Glance
	}
	v, err := read(p)
	home, _ := os.UserHomeDir()
	return libraryJSON{View: v, Result: res, Home: home, Problems: p}, err
}

// mcpJSON answers a change to the MCP servers alone
// (library.Result.MCPOnly): the part of the page it can change
// (library.ReadMCP), the page keeping the rest it has. Reading the whole
// page again went through every agent's skill folders as well, seconds of
// each Save on Windows (zysicyj on X).
type mcpJSON struct {
	Part     string            `json:"part"` // "mcp"
	MCP      *library.View     `json:"mcp"`
	Result   *library.Result   `json:"result,omitempty"`
	Problems []library.Problem `json:"problems"`
}

func mcpView(res *library.Result) (mcpJSON, error) {
	lastProblems.Lock()
	lastProblems.p = res.Standing(lastProblems.p)
	p := lastProblems.p
	lastProblems.Unlock()
	v, err := library.ReadMCP(p)
	if v != nil {
	}
	return mcpJSON{Part: "mcp", MCP: v, Result: res, Problems: p}, err
}

// marketJSON is a market's list, and why it may be short: a search that
// couldn't reach the registry still shows what magpie has of its own.
type marketJSON struct {
	Items any    `json:"items"`
	Error string `json:"error,omitempty"`
	// Custom is a server to add by hand, for a search that is an address
	// nothing listed is at
	Custom *library.Custom `json:"custom,omitempty"`
	// Direct is the Pi package a search names outright (an npm name, npm:,
	// a git address), to install as named when nothing listed is it
	Direct *library.PiMarketPackage `json:"direct,omitempty"`
	// Failed is the source the search couldn't reach, and Cause why; the
	// items are then what the others found (#1589)
	Failed string `json:"failed,omitempty"`
	Cause  string `json:"cause,omitempty"`
}

func marketOf(items any, err error) marketJSON {
	m := marketJSON{Items: items, Error: errText(err)}
	if se := (*library.SearchError)(nil); errors.As(err, &se) {
		m.Failed, m.Cause = se.Source, se.Err.Error()
	}
	return m
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// revealable is every path the Library page shows: the only ones it may
// ask to be shown in the file manager.
func revealable(v *library.View) []string {
	out := []string{v.Dir, v.Backups}
	for _, a := range v.Agents {
		out = append(out, a.MCP, a.Skills)
	}
	for _, s := range v.Skills {
		out = append(out, library.SkillPath(s.Name))
		if s.Kind == "folder" {
			out = append(out, s.Source)
		}
	}
	for _, s := range v.FoundSkills {
		out = append(out, s.Link, s.Shared)
	}
	// an agent's own by a library skill's name, and where it links to
	for _, s := range v.SameNameSkills {
		out = append(out, s.Path, s.Link, s.LibPath)
	}
	for _, p := range v.Projects {
		out = append(out, p.Dir)
		for _, e := range p.Placed {
			out = append(out, filepath.Join(p.Dir, filepath.FromSlash(e)))
		}
		for f := range p.Wrote {
			out = append(out, filepath.Join(p.Dir, filepath.FromSlash(f)))
		}
	}
	return out
}

func libraryRoutes(mux *http.ServeMux, w Windows) {
	mux.HandleFunc("GET /api/library", func(rw http.ResponseWriter, r *http.Request) {
		v, err := libraryRead(nil, r.URL.Query().Get("glance") == "1")
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, v)
	})
	mux.HandleFunc("GET /api/library/skill", func(rw http.ResponseWriter, r *http.Request) {
		f, err := library.ReadSkillFile(r.URL.Query().Get("name"), r.URL.Query().Get("file"))
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, f)
	})
	// the skill check (library.ScanSkill): every library skill's summary,
	// or one skill's findings by its name. Read on this computer only.
	mux.HandleFunc("GET /api/library/check/skills", func(rw http.ResponseWriter, r *http.Request) {
		if name := r.URL.Query().Get("name"); name != "" {
			rep, err := library.ScanSkill(name)
			if err != nil {
				fail(rw, err)
				return
			}
			writeJSON(rw, rep)
			return
		}
		m, err := library.ScanSkills()
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, m)
	})
	// a market skill's check before it is added: its files are fetched
	// as adding it would, and kept for the add
	mux.HandleFunc("POST /api/library/check/market", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Source, ID, Job string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		ctx, done := library.WithDownload(r.Context(), in.Job)
		defer done()
		rep, err := library.ScanMarketSkillCtx(ctx, in.Source, in.ID)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, rep)
	})
	// the MCP server check (library.ScanServer): every library server's
	// summary, or one server's findings by its name. Its settings, and the
	// code it runs where it is on this computer; nothing is fetched.
	mux.HandleFunc("GET /api/library/check/servers", func(rw http.ResponseWriter, r *http.Request) {
		if name := r.URL.Query().Get("name"); name != "" {
			rep, err := library.ScanServer(name)
			if err != nil {
				fail(rw, err)
				return
			}
			writeJSON(rw, rep)
			return
		}
		m, err := library.ScanServers()
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, m)
	})
	// a market server's check before it is added, filled in as adding it
	// would: its package is read only where a runner keeps it already
	mux.HandleFunc("POST /api/library/check/market-server", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			ID     string
			Values map[string]string
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		rep, err := library.ScanMarketServer(in.ID, in.Values)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, rep)
	})
	// the market: what it offers for a search, and each skill's description
	// once asked for, which skills.sh gives one at a time
	mux.HandleFunc("GET /api/library/market/servers", func(rw http.ResponseWriter, r *http.Request) {
		list, err := library.MarketServers(r.URL.Query().Get("q"))
		m := marketOf(list, err)
		m.Custom = library.CustomAt(r.URL.Query().Get("q"), list)
		writeJSON(rw, m)
	})
	mux.HandleFunc("GET /api/library/market/skills", func(rw http.ResponseWriter, r *http.Request) {
		list, err := library.MarketSkills(r.URL.Query().Get("q"))
		writeJSON(rw, marketOf(list, err))
	})
	mux.HandleFunc("POST /api/library/market/about", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ IDs []string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if len(in.IDs) > 60 {
			in.IDs = in.IDs[:60]
		}
		writeJSON(rw, library.SkillsAbout(in.IDs))
	})
	// the descriptions a page shows, in its language: "" for each that
	// isn't translated yet (library.TranslateAbouts)
	mux.HandleFunc("POST /api/library/market/translate", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Lang  string
			Items []library.TranslateItem
		}
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 1<<20)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if translateOff() {
			// turned off in Settings: shown as written
			writeJSON(rw, map[string]any{"texts": make([]string, len(in.Items))})
			return
		}
		if translateAsks() {
			// not asked yet: shown as written, and the page asks whether
			// to translate them with the model it would be (none: nothing
			// to ask)
			out := map[string]any{"texts": make([]string, len(in.Items))}
			if m, _ := translateAuto(); m != "" {
				out["ask"] = map[string]string{"model": m}
			}
			writeJSON(rw, out)
			return
		}
		writeJSON(rw, map[string]any{"texts": library.TranslateAbouts(r.Context(), in.Lang, in.Items)})
	})
	mux.HandleFunc("GET /api/library/icon", func(rw http.ResponseWriter, r *http.Request) {
		b, ct, err := library.Icon(r.URL.Query().Get("u"))
		if err != nil {
			http.Error(rw, err.Error(), http.StatusNotFound)
			return
		}
		rw.Header().Set("Content-Type", ct)
		rw.Header().Set("Cache-Control", "max-age=604800")
		rw.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'") // an SVG opened on its own runs nothing
		rw.Write(b)
	})
	// a server's own icon, picked in the window's file picker
	// (library/server_icon.go); with no data the server goes back to the
	// icon found for it
	mux.HandleFunc("POST /api/library/mcp-icon", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Name, Data string }
		if err := json.NewDecoder(http.MaxBytesReader(rw, r.Body, 2*library.MaxServerIcon)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		b, err := base64.StdEncoding.DecodeString(in.Data)
		if err != nil {
			fail(rw, err)
			return
		}
		res, err := library.SetServerIcon(in.Name, b)
		if err != nil {
			fail(rw, err)
			return
		}
		if res.MCPOnly() {
			v, err := mcpView(res)
			if err != nil {
				fail(rw, err)
				return
			}
			writeJSON(rw, v)
			return
		}
		v, err := libraryView(res)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, v)
	})
	mux.HandleFunc("GET /api/library/mcp-icon/{name}", func(rw http.ResponseWriter, r *http.Request) {
		f, ctype := library.ServerIconFile(r.PathValue("name"))
		if f == "" {
			http.NotFound(rw, r)
			return
		}
		rw.Header().Set("Content-Type", ctype)
		rw.Header().Set("X-Content-Type-Options", "nosniff")
		// an SVG is only ever drawn as an image, never run
		rw.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
		// named after its content: a new picture is a new name
		rw.Header().Set("Cache-Control", "max-age=31536000, immutable")
		http.ServeFile(rw, r, f)
	})
	// what differs between the library's skill and an agent's own copy of
	// it, at the path the page lists it by (#9872, skill_ownway.go)
	mux.HandleFunc("POST /api/library/skills/diff", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Name, Path string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		d, err := library.SkillCopyDiff(in.Name, in.Path)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, d)
	})
	mux.HandleFunc("POST /api/library/skills/probe", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Source, Job string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		ctx, done := library.WithDownload(r.Context(), in.Job)
		defer done()
		p, err := library.ProbeSkillsCtx(ctx, in.Source)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, p)
	})
	// how far a skill's download has come, by the job the page named
	// when it asked for the install (download.go); 204 once it is over
	mux.HandleFunc("GET /api/library/download", func(rw http.ResponseWriter, r *http.Request) {
		st, ok := library.Download(r.URL.Query().Get("job"))
		if !ok {
			rw.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(rw, st)
	})
	// a skill's download stopped by the reader: nothing of it is kept
	mux.HandleFunc("POST /api/library/download/cancel", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Job string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		library.CancelDownload(in.Job)
		rw.WriteHeader(http.StatusNoContent)
	})
	// the Claude Code plugins at an address: a folder, a repository, a
	// marketplace.json (plugin.go); nothing is written
	mux.HandleFunc("POST /api/library/skills/check", func(rw http.ResponseWriter, r *http.Request) {
		_, up, err := library.CheckSkillsUpdating()
		if err != nil {
			fail(rw, err)
			return
		}
		v, err := libraryView(up)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, v)
	})
	// which Claude plugins changed at their sources: the page as it is,
	// each plugin with a source carrying what the check found of it
	// (plugin_check.go)
	mux.HandleFunc("POST /api/library/skills/regroup", func(rw http.ResponseWriter, r *http.Request) {
		n, err := library.RegroupSkills()
		if err != nil {
			fail(rw, err)
			return
		}
		v, err := libraryView(nil)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, struct {
			libraryJSON
			Regrouped int `json:"regrouped"`
		}{v, n})
	})
	// Pi's extensions and packages, for each Pi here (this computer's and
	// each WSL distro's): switched on or off as Pi itself does it, and
	// copied from one Pi to another
	mux.HandleFunc("POST /api/library/projects/choose", func(rw http.ResponseWriter, r *http.Request) {
		dir, err := w.ChooseFolder("Choose a project")
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]string{"dir": dir})
	})
	mux.HandleFunc("POST /api/library/reveal", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Path string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Path == "" {
			http.Error(rw, "no path", http.StatusBadRequest)
			return
		}
		v, err := library.Read(nil)
		if err != nil {
			fail(rw, err)
			return
		}
		if !slices.Contains(revealable(v), in.Path) {
			http.Error(rw, "not a path the library shows", http.StatusForbidden)
			return
		}
		// a file is shown in its folder; one not written yet, the folder it will be in
		p := in.Path
		for {
			fi, err := os.Stat(p)
			if err == nil && fi.IsDir() {
				break
			}
			up := filepath.Dir(p)
			if up == p {
				break
			}
			p = up
		}
		if err := w.OpenFolder(p); err != nil {
			fail(rw, err)
			return
		}
		rw.WriteHeader(http.StatusNoContent)
	})
	// magpie signs in to a remote server once, for every agent given it (#615)
	mux.HandleFunc("POST /api/library/mcp-signin", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Name  string
			Add   bool // as another account of the server, called Label
			Label string
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
			http.Error(rw, "no server", http.StatusBadRequest)
			return
		}
		var st mcpauth.State
		var err error
		if in.Add {
			st, err = library.SignInServerAccount(r.Context(), in.Name, in.Label)
		} else {
			st, err = library.SignInServer(r.Context(), in.Name)
		}
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, openMCPSignIn(w, st))
	})
	mux.HandleFunc("GET /api/library/mcp-signin/{id}", func(rw http.ResponseWriter, r *http.Request) {
		st, ok := mcpauth.Progress(r.PathValue("id"))
		if !ok {
			http.NotFound(rw, r)
			return
		}
		writeJSON(rw, st)
	})
	mux.HandleFunc("POST /api/library/mcp-signin/{id}/cancel", func(rw http.ResponseWriter, r *http.Request) {
		mcpauth.Cancel(r.PathValue("id"))
		rw.WriteHeader(http.StatusNoContent)
	})
	// a browser that couldn't reach magpie's callback (magpie on a server or
	// in Docker) finishes the sign-in by pasting the address it ended on (@OoopsHh on X)
	mux.HandleFunc("POST /api/library/mcp-signin/{id}/callback", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ URL string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.URL == "" {
			http.Error(rw, "no address", http.StatusBadRequest)
			return
		}
		if err := mcpauth.Submit(r.PathValue("id"), in.URL); err != nil {
			fail(rw, err)
			return
		}
		rw.WriteHeader(http.StatusNoContent)
	})
	// a server's accounts (Elorynth on X): Kind "signin" is magpie's OAuth
	// sign-ins to it, "header" the sets of headers it is asked with; ID "" in
	// a use is the server's own headers
	mux.HandleFunc("POST /api/library/mcp-account", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Name, Kind, Op, ID, Label string
			Headers                   map[string]string
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
			http.Error(rw, "no server", http.StatusBadRequest)
			return
		}
		var err error
		switch in.Kind + "/" + in.Op {
		case "signin/use":
			err = library.UseSignIn(in.Name, in.ID)
		case "signin/remove":
			err = library.RemoveSignIn(in.Name, in.ID)
		case "header/add":
			_, err = library.AddServerAccount(in.Name, in.Label, in.Headers)
		case "header/use":
			_, err = library.UseServerAccount(in.Name, in.ID)
		case "header/remove":
			_, err = library.RemoveServerAccount(in.Name, in.ID)
		default:
			http.Error(rw, "not an account call", http.StatusBadRequest)
			return
		}
		if err != nil {
			fail(rw, err)
			return
		}
		v, err := libraryView(nil)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, v)
	})
	mux.HandleFunc("POST /api/library/mcp-signout", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Name string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
			http.Error(rw, "no server", http.StatusBadRequest)
			return
		}
		if err := library.SignOutServer(in.Name); err != nil {
			fail(rw, err)
			return
		}
		v, err := libraryView(nil)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, v)
	})
	// whether the servers work, by connecting to them: those named, or every
	// one; a server checked this session as it is now is answered from then
	mux.HandleFunc("POST /api/library/mcp/check", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Names []string
			Fresh bool
			// Look reads the agents' sign-ins in the keychain too: a
			// click's, which macOS may ask the user about first
			Look bool
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		m, err := library.CheckServers(r.Context(), in.Names, in.Fresh)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"servers": m})
	})
	// Reconnect: the server connected to anew where magpie holds it (the
	// router, Codex's sessions), so a change in its tools reaches the
	// agents without a restart (zhao_jiaxi_3261 on X), then checked afresh
	// for the page. The connections are the gateway's: in the magpie
	// serving it when that isn't this one.
	mux.HandleFunc("POST /api/library/mcp/reconnect", func(rw http.ResponseWriter, r *http.Request) {
		var in struct{ Name string }
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name == "" {
			http.Error(rw, "name the server to reconnect", http.StatusBadRequest)
			return
		}
		var err error
		if served.Load() != nil {
			err = library.ReconnectServer(r.Context(), in.Name)
		} else {
			err = ownerReconnect(r.Context(), in.Name)
		}
		m, cerr := library.CheckServers(r.Context(), []string{in.Name}, true)
		if cerr != nil {
			fail(rw, cerr)
			return
		}
		out := map[string]any{"servers": m}
		if err != nil {
			out["error"] = err.Error()
		}
		writeJSON(rw, out)
	})
	// the servers as an agent's project file has them, for the user to
	// paste into a project magpie doesn't keep (#1478); nothing is written
	mux.HandleFunc("POST /api/library/mcp/config", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Agent string
			Names []string
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		c, err := library.ConfigOfServers(in.Agent, in.Names)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, c)
	})
	// every change answers with the page as it is after it, and what it did
	mux.HandleFunc("POST /api/library/{what}/{action}", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Name   string
			Old    string
			Agents []string `json:"agents"`
			// Description is a new skill's (skills/create)
			Description string `json:"description"`
			Source      string
			Paths       []string
			Names       []string // the skills to update, of those a check found changed; to bring in, of those found in the agents
			New         []string // by ID, the new skills of a folder taken whole that an update of the skills named takes in with them
			Server      library.Server
			Agent       string            // the agent whose own skill is in the library's way
			App         string            // the app the MCP hub is added to (servers/hub-open)
			Note        string            // what the MCP router says of itself (servers/hub-note), or a skill's note (skills/note)
			ID          string            // a market server's, or a market skill's in its repository
			Job         string            // the page's name for an install's download, to watch and stop it (download.go)
			Values      map[string]string // what a market server needs
			Dir         string            // a project's folder
			Copy        bool              // a project gets copies, not links
			Keep        bool              // a project removed keeps what magpie put in it
			On          bool              // every skill or server given to the agents, or taken from them
			How         string            // link or copy: how skills are given to Agent, or to every agent with none (#896)
			Path        string            // the agent's copy of a skill that wins (skills/pick-copy, #9872); "" the library's
			// Replace updates a skill changed here all the same, its
			// changed version kept with the backups (#1449)
			Replace bool
			// NoBackup deletes a skill's folder on skills/remove… rather
			// than moving it to the backups, as the reader picked
			NoBackup bool `json:"noBackup"`
			// Delete takes one brought in from the agents out for good on
			// skills/remove, rather than giving it back to them
			Delete bool `json:"delete"`
			// a skill's file saved: its place in the skill, its new text,
			// and what it held when the page opened it
			File, Text, Was string
			// every agent's own skills in the library's way, by agent
			// (skills/use-library-all, skills/keep-own-all)
			Own map[string][]string `json:"own"`
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		var res *library.Result
		var err error
		switch r.PathValue("what") + "/" + r.PathValue("action") {
		case "servers/save":
			res, err = library.SaveServer(in.Old, in.Server)
		case "servers/agents":
			res, err = library.ServerAgents(in.Name, in.Agents)
		case "servers/hub":
			// magpie as the agents' one MCP server (#2679)
			res, err = library.SetMCPHub(in.On)
		case "servers/router":
			// one server through the router or each agent's own entry,
			// from its row (MetalHqa on X), as its editor's switch saves
			res, err = library.ServerHub(in.Name, !in.On)
		case "servers/hub-note":
			// what the router says of itself to the agents, this
			// computer's own (settings.RouterNote)
			err = settings.SetRouterNote(in.Note)
		case "servers/hub-tools":
			// every tool given whole, not on demand (settings.RouterAllTools)
			err = settings.SetRouterAllTools(in.On)
		case "servers/hub-code":
			// the router's run_code (settings.RouterNoCode)
			err = settings.SetRouterNoCode(!in.On)
		case "servers/no-track":
			// the servers' telemetry turned off (settings.MCPTelemetry)
			res, err = library.SetMCPNoTrack(in.On)
		case "servers/hub-open":
			// the hub added to another app through its install link,
			// built here: the page names the app, never the link
			var link string
			if link, err = library.HubLink(in.App); err == nil {
				err = w.OpenURL(link)
			}
		case "servers/tools":
			// the tools its agents leave out (nf1qaz2w on Discord)
			res, err = library.ServerTools(in.Name, in.Names)
		case "servers/on":
			// off for every agent, project and app at the router's
			// address, kept with its settings, or on again as it was
			// (swang20201 on X)
			res, err = library.ServerOn(in.Name, in.On)
		case "servers/forget-remote":
			// an agent on another computer off the lists now, its servers
			// with it, until it connects again (五斤二十一 on Discord)
			res, err = library.ForgetRemote(in.Agent)
		case "servers/agents-all":
			res, err = library.EveryServerAgents(in.Agents, in.On)
		case "servers/agents-some":
			res, err = library.SomeServersAgents(in.Names, in.Agents, in.On)
		case "servers/remove":
			res, err = library.RemoveServer(in.Name)
		case "servers/remove-all":
			res, err = library.RemoveServers(in.Names)
		case "servers/import":
			res, err = library.ImportServer(in.Name)
		case "servers/import-some":
			res, err = library.ImportServers(in.Names)
		case "servers/remove-found":
			res, err = library.RemoveFoundServer(in.Name)
		case "skills/install":
			ctx, done := library.WithDownload(r.Context(), in.Job)
			if in.Dir != "" {
				// into that project, for the agents named there
				res, err = library.InstallSkillsInProjectCtx(ctx, in.Source, in.Paths, in.Dir, in.Agents)
			} else {
				res, err = library.InstallSkillsCtx(ctx, in.Source, in.Paths, in.Agents)
			}
			done()
		case "skills/create":
			res, err = library.CreateSkill(in.Name, in.Description, in.Agents)
		case "skills/update":
			res, err = library.UpdateSkill(in.Name, in.Replace)
			var gone *library.GoneError
			if errors.As(err, &gone) {
				// removed from its source: the page shows it so, not a failure
				res, err = &library.Result{Changed: []string{}, Problems: []library.Problem{}, Gone: []string{gone.Name}}, nil
			}
		case "skills/remove-gone":
			res, err = library.RemoveGoneSkillsHow(in.Names, !in.NoBackup)
		case "skills/update-all":
			res, err = library.UpdateSkills()
		case "skills/update-some":
			res, err = library.UpdateSomeSkillsAdding(in.Names, in.New)
		case "skills/agents":
			res, err = library.SkillAgents(in.Name, in.Agents)
		case "skills/save":
			// a skill's file edited in the page, given to its agents again
			res, err = library.SaveSkillFile(in.Name, in.File, in.Text, in.Was)
		case "skills/here":
			res, err = library.SkillHere(in.Name, in.On)
		case "skills/note":
			// the user's own note on it, which no agent is given
			res, err = library.SkillNote(in.Name, in.Note)
		case "skills/agents-all":
			res, err = library.EverySkillAgents(in.Agents, in.On)
		case "skills/agents-some":
			res, err = library.SomeSkillsAgents(in.Names, in.Agents, in.On)
		case "skills/remove":
			if in.Delete {
				res, err = library.DeleteSkill(in.Name, !in.NoBackup)
			} else {
				res, err = library.RemoveSkillsHow([]string{in.Name}, !in.NoBackup)
			}
		case "skills/remove-all":
			res, err = library.RemoveSkillsHow(in.Names, !in.NoBackup)
		case "skills/group":
			res, err = library.GroupSkills(in.Old, in.Name, in.Names)
		case "skills/ungroup":
			res, err = library.UngroupSkills(in.Name, in.Names)
		case "skills/add-new":
			res, err = library.AddNewSkills(in.Names)
		case "skills/ignore-new":
			err = library.IgnoreNewSkills(in.Names)
		case "skills/import":
			res, err = library.ImportSkill(in.Name)
		case "skills/import-all":
			res, err = library.ImportSkills(in.Names)
		case "skills/remove-found":
			res, err = library.RemoveFoundSkillsHow([]string{in.Name}, !in.NoBackup)
		case "skills/remove-found-some":
			res, err = library.RemoveFoundSkillsHow(in.Names, !in.NoBackup)
		case "skills/take-over":
			// found in the agents since: brought in and handed over at once
			res, err = library.TakeOverSkills(in.Names)
		case "skills/leave-found":
			err = library.LeaveFoundSkills(in.Names)
		case "skills/found-skip":
			// agents whose skills aren't looked for (windy on Discord);
			// a result, so the page says what changed
			if err = library.SetFoundSkip(in.Agents); err == nil {
				res = &library.Result{Changed: []string{}, Problems: []library.Problem{}}
			}
		case "skills/hand-over":
			// out of ~/.agents/skills, into the library's own folder (tnt1223)
			res, err = library.HandOverSkills(oneOrMore(in.Name, in.Names))
		case "skills/use-library":
			res, err = library.UseLibrarySkills(oneOrMore(in.Name, in.Names), in.Agent)
		case "skills/how":
			res, err = library.SetSkillHow(in.Agent, in.How)
		case "skills/where":
			// each agent's own folder, or ~/.agents/skills too (skills_shared.go)
			res, err = library.SetSkillsWhere(in.How)
		case "skills/auto-update":
			// fetched again by themselves when changed there (skill_autoupdate.go)
			res, err = library.SetAutoUpdateSkills(in.On)
		case "skills/own-way":
			// how an agent's own skill by a library skill's name is
			// settled: keep, library or ask (#9872, skill_ownway.go)
			res, err = library.SetSkillOwnWay(in.How)
		case "skills/pick-copy":
			// one of the copies that differ wins: Path is an agent's
			// copy's path, "" the library's (#9872)
			res, err = library.PickSkillCopy(in.Name, in.Path)
		case "skills/router":
			// magpie's one skill listing the rest (skill_router.go)
			res, err = library.SetSkillRouter(in.On)
		case "skills/router-name":
			// that one skill's name in place of magpie-skills; "" for it
			// again (qingnianxiaozhe on X)
			res, err = library.SetSkillRouterName(in.Name)
		case "skills/router-direct":
			// a skill kept out of the router, each agent's own link
			res, err = library.SkillRouterHow(in.Name, in.On)
		case "skills/keep-own":
			res, err = library.KeepAgentSkills(oneOrMore(in.Name, in.Names), in.Agent)
		case "skills/use-library-all", "skills/keep-own-all":
			// the warning's every agent at once, one sync for them all
			res, err = library.SettleOwnSkills(in.Own, r.PathValue("action") == "use-library-all")
		case "market/server":
			res, err = library.InstallServer(in.ID, in.Values, in.Agents)
		case "market/skill":
			ctx, done := library.WithDownload(r.Context(), in.Job)
			if in.Dir != "" {
				res, err = library.InstallMarketSkillInProjectCtx(ctx, in.Source, in.ID, in.Dir, in.Agents)
			} else {
				res, err = library.InstallMarketSkillCtx(ctx, in.Source, in.ID, in.Agents)
			}
			done()
		case "projects/add":
			res, err = library.AddProject(in.Dir)
		case "projects/remove":
			res, err = library.RemoveProject(in.Dir, in.Keep)
		case "projects/skill":
			res, err = library.ProjectSkill(in.Dir, in.Name, in.Agents)
		case "projects/skills":
			res, err = library.ProjectSkills(in.Dir, in.Names, in.Agents)
		case "projects/server":
			res, err = library.ProjectServer(in.Dir, in.Name, in.Agents)
		case "projects/server-off":
			// a Library server turned off in this project only
			res, err = library.ProjectServerOff(in.Dir, in.Name, in.Agents)
		case "projects/skill-off":
			res, err = library.ProjectSkillsOff(in.Dir, oneOrMore(in.Name, in.Names), in.Agents)
		case "projects/copy":
			res, err = library.ProjectCopy(in.Dir, in.Copy)
		case "projects/main-only":
			res, err = library.ProjectMainOnly(in.Dir, in.On)
		case "all/sync":
			res, err = library.Sync()
		default:
			http.NotFound(rw, r)
			return
		}
		if err != nil {
			fail(rw, err)
			return
		}
		if res.MCPOnly() {
			v, err := mcpView(res)
			if err != nil {
				fail(rw, err)
				return
			}
			writeJSON(rw, v)
			return
		}
		v, err := libraryView(res)
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, v)
	})
}

// oneOrMore is the skills an agent's own are settled for: the several the
// Library's warning sends for one agent together (#1896), or the one.
func oneOrMore(name string, names []string) []string {
	if len(names) > 0 {
		return names
	}
	return []string{name}
}
