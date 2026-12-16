// Package clientconfig prepares explicit, reversible model connections for
// Claude Code and Codex. It never starts either client or reads a login.
package clientconfig

import (
	"errors"
	"net"
	"net/url"
	"slices"
	"strings"

	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

const (
	claude     = "claude"
	codex      = "codex"
	direct     = "direct"
	viaGateway = "gateway"
	restore    = "restore"
)

// Selection contains only identifiers. The page never supplies file paths,
// endpoints, configuration fragments or credentials.
type Selection struct {
	Client string `json:"client"`
	Mode   string `json:"mode"`
	Model  string `json:"model,omitempty"`
	KeyID  string `json:"keyID,omitempty"`
}

type Model struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Provider string `json:"provider,omitempty"`
	Label    string `json:"label,omitempty"`
	Group    bool   `json:"group,omitempty"`
}

type Key struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Masked string `json:"masked"`
}

type Choices struct {
	File        string           `json:"file"`
	Current     *Selection       `json:"current,omitempty"`
	Models      []Model          `json:"models"`
	Keys        map[string][]Key `json:"keys"`
	Changed     bool             `json:"changed,omitempty"`
	Unavailable bool             `json:"unavailable,omitempty"`
}

// List is requested only when the user opens the connection dialog. An
// empty catalog must not prevent restoring the previous connection.
func List(client string) (Choices, error) {
	f, err := readFiles(client)
	if err != nil {
		return Choices{}, err
	}
	c := Choices{File: f.path, Models: []Model{}, Keys: map[string][]Key{}}
	if f.saved != nil {
		c.Current = &f.saved.Selection
		c.Changed = !f.matches()
	}
	if provider.FileError() != nil {
		c.Unavailable = true
		return c, nil
	}
	entries, _ := provider.CatalogFor(client)
	for _, e := range entries {
		m := Model{ID: e.ID, Name: e.Name, Group: e.Group != ""}
		if !m.Group {
			p := e.Provider
			if p == nil || !p.On() {
				continue
			}
			m.Provider, m.Label = p.ID, p.Name
			if _, seen := c.Keys[p.ID]; !seen {
				keys := []Key{}
				for _, k := range p.KeysOn() {
					keys = append(keys, Key{ID: provider.KeyID(k.Key), Name: k.Name, Masked: provider.Mask(k.Key)})
				}
				c.Keys[p.ID] = keys
			}
		}
		c.Models = append(c.Models, m)
	}
	return c, nil
}

// destination stays in the process. Only its address and model go into
// Preview. Local gateway credentials are acquired after confirmation.
type destination struct {
	base, model, key, auth string
	localKey               bool
}

func loopback(host string) bool {
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}

func (s Selection) resolve() (destination, error) {
	if s.Mode == restore && s.Model == "" && s.KeyID == "" {
		return destination{}, nil
	}
	if (s.Mode != direct && s.Mode != viaGateway) || s.Model == "" {
		return destination{}, errors.New("invalid")
	}
	if provider.FileError() != nil {
		return destination{}, errors.New("providers")
	}
	entries, _ := provider.CatalogFor(s.Client)
	for _, e := range entries {
		if e.ID != s.Model {
			continue
		}
		if s.Mode == direct {
			return directTarget(s, e)
		}
		if s.KeyID != "" {
			return destination{}, errors.New("invalid")
		}
		u, err := url.Parse(gateway.URL())
		if err != nil || !loopback(u.Hostname()) {
			return destination{}, errors.New("gateway-address")
		}
		cfg, err := settings.SharedChecked()
		if err != nil {
			return destination{}, errors.New("gateway-key")
		}
		base := u.String()
		if s.Client == codex {
			base += "/v1"
		}
		return destination{base: base, model: e.ID, auth: "ANTHROPIC_AUTH_TOKEN", key: gateway.Token, localKey: cfg.LocalKey}, nil
	}
	return destination{}, errors.New("model")
}

func directTarget(s Selection, e provider.Entry) (destination, error) {
	p := e.Provider
	if e.Group != "" || p == nil || !p.On() {
		return destination{}, errors.New("model")
	}
	proto := provider.Anthropic
	if s.Client == codex {
		proto = provider.Responses
	}
	if p.IsVertex() || p.IsBedrock() || p.IsAzure() || p.IsRemoteMagpie() || p.SignsWithAccessKey() ||
		p.ClientCert != "" || p.ClientKey != "" || p.ServerCA != "" || p.ServerPin != "" ||
		len(p.Headers) != 0 || len(p.ExtraBody) != 0 {
		return destination{}, errors.New("gateway-required")
	}
	if apis := p.APIs(e.Model); p.Base(proto) == "" || len(apis) > 0 && !slices.Contains(apis, proto) {
		return destination{}, errors.New("protocol")
	}
	// A key may name a different endpoint plan, or serve only a subset
	// of this provider's models and protocols.
	for _, k := range p.KeysOn() {
		if provider.KeyID(k.Key) != s.KeyID {
			continue
		}
		vendor := p.WithKey(k)
		if !p.Serves(k, e.Model) || vendor.Base(proto) == "" {
			return destination{}, errors.New("key-model")
		}
		base := vendor.Base(proto)
		u, err := url.Parse(base)
		if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery ||
			(u.Scheme != "https" && !(u.Scheme == "http" && loopback(u.Hostname()))) {
			return destination{}, errors.New("endpoint")
		}
		// A provider saved as localhost can point back to this gateway
		// even when the displayed gateway address uses 127.0.0.1.
		if strings.EqualFold(u.Host, strings.TrimPrefix(gateway.URL(), "http://")) ||
			loopback(u.Hostname()) && u.Port() == gateway.Port() {
			return destination{}, errors.New("gateway-required")
		}
		if strings.TrimSpace(vendor.Key) == "" || strings.ContainsAny(vendor.Key, "\r\n\x00") {
			return destination{}, errors.New("key")
		}
		auth := "ANTHROPIC_AUTH_TOKEN"
		if proto == provider.Anthropic && provider.AuthHeaders(vendor, proto)["Authorization"] == "" {
			auth = "ANTHROPIC_API_KEY"
		}
		// Keep the gateway's model-ID rules, including an explicit upstream
		// name, without silently using defaults from a damaged settings file.
		cfg, err := settings.SharedChecked()
		if err != nil {
			return destination{}, errors.New("providers")
		}
		id := provider.UpstreamNameAsIn(cfg.Wires(), vendor.ID, e.Model, vendor.SentIDAt(e.Model, ""))
		return destination{base: base, model: id, auth: auth, key: vendor.Key}, nil
	}
	return destination{}, errors.New("key")
}
