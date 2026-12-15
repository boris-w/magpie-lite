package library

// Pi's package market (nineruiing on X). Pi's gallery, pi.dev/packages, is
// npm's packages with the keyword "pi-package", drawn on its server with no
// API of its own; magpie reads the same list from npm's search, kept as
// the skills market keeps skills.sh's: six hours in memory, on disk for
// when npm can't be reached, else the snapshot magpie shipped with.
//
// A package is installed and removed by Pi's own `pi install npm:<name>`
// and `pi remove`, run with PI_CODING_AGENT_DIR set to that Pi's agent
// folder (@earendil-works/pi-coding-agent 1.5.1, package-manager-cli.js and
// core/package-manager.js: installAndPersist installs it under
// <agent dir>/npm and adds its source to settings.json; removeAndPersist
// uninstalls it and takes out every entry of the same identity). A Pi
// whose command magpie can't run here, one in WSL or one without its CLI
// found, is given the entry alone, which Pi installs when it next starts
// (resolve → installMissing), as a copy from another Pi is.

// PiMarketPackage is one package the market offers.
type PiMarketPackage struct {
	// Source is what Pi installs it by: npm:<name>
	Source      string `json:"source"`
	Name        string `json:"name"`
	Version     string `json:"version,omitempty"`
	Description string `json:"description,omitempty"`
	Publisher   string `json:"publisher,omitempty"`
	// Downloads is npm's count for the last month
	Downloads int    `json:"downloads,omitempty"`
	Icon      string `json:"icon,omitempty"`
	NPM       string `json:"npm"`
	Repo      string `json:"repo,omitempty"`
	Homepage  string `json:"homepage,omitempty"`
	Updated   string `json:"updated,omitempty"`
	// Kind is npm or git, and ID the package however its source pins it
	// (piSourceID): what a Pi's own packages are matched by
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// ---- install and remove -----------------------------------------------------

// ---- a package named outright -----------------------------------------------

// eachg0 on X: the skills and MCP searches take a repository or a package
// named outright, and Pi's only searched, so a package found elsewhere
// couldn't be installed from it. A search that names one the way `pi
// install` takes it is now offered as named, whatever the search finds.
// Pi 1.5.2 (core/package-manager.js parseSource, utils/git.js parseGitUrl)
// installs from:
//   - npm:<name>[@<version>]
//   - git:<host>/<path>[@<ref>], git:git@<host>:<path>[@<ref>], git:<URL>,
//     and hosted-git-info's git:<owner>/<repo> and git:github:<owner>/<repo>
//   - an https://, http://, ssh:// or git:// address of a repository
// and reads anything else as a folder. As the other searches do, magpie
// also takes what Pi would read as a folder but is plainly a package: a
// scoped name, git@<host>:<path>, <host.tld>/<owner>/<repo>, GitHub's
// <owner>/<repo>, a package's page on npmjs.com, a repository's page on
// GitHub (…/tree/<ref>, #readme), and a bare name the registry has with
// Pi's keyword (a bare word is a search first: "web" is a package too).
// What it installs is always one of Pi's own forms. A folder on this
// computer isn't offered: the market installs what can be fetched.
