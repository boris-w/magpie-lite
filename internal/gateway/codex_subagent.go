package gateway

// SubagentPick is a subagent's request put on the model the user set for
// its agent's subagents, in place of the one its lead asked for: Codex's
// (provider.CodexSubagentModel, willz on Discord), Claude Desktop's
// (provider.DesktopSubagentModel) or Antigravity CLI's
// (provider.AgySubagentModel). Kept says why it went on the model
// asked for instead, "" when it was put on To. Lead says To is the model
// the lead's own turns go on (provider.CodexSubagentLead).
type SubagentPick struct {
	Asked string `json:"asked"`
	To    string `json:"to"`
	Kept  string `json:"kept,omitempty"`
	Lead  bool   `json:"lead,omitempty"`
}

// Moved says the request went on To.
func (p *SubagentPick) Moved() bool { return p != nil && p.Kept == "" }
