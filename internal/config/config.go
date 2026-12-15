// Package config owns the immutable routing snapshot shared by the console and gateway.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

type Protocol string

const (
	Chat      Protocol = "chat"
	Responses Protocol = "responses"
	OpenAI    Protocol = "openai" // native Chat and Responses
	Anthropic Protocol = "anthropic"
	Gemini    Protocol = "gemini"
)

type Provider struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Protocol Protocol `json:"protocol"`
	BaseURL  string   `json:"baseURL"`
	Key      string   `json:"key,omitempty"`
	Models   []string `json:"models"`
	Disabled bool     `json:"disabled,omitempty"`
	KeepKey  bool     `json:"keepKey,omitempty"` // only used in redacted console edits
}

func (p Provider) Wire(from Protocol) Protocol {
	if p.Protocol == OpenAI {
		if from == Responses {
			return Responses
		}
		return Chat
	}
	return p.Protocol
}

// Route members are always fully qualified. Explicit ordering is the only
// way one request can move between providers.
type Route struct {
	Name    string   `json:"name"`
	Targets []string `json:"targets"`
}

type Settings struct {
	Revision  uint64     `json:"revision"`
	Providers []Provider `json:"providers"`
	Routes    []Route    `json:"routes"`
}

type Config struct {
	Settings
	GatewayKey string `json:"gatewayKey"`
	AdminKey   string `json:"adminKey"`
}

func (c *Config) Redacted() Settings {
	s := c.Settings
	s.Providers = slices.Clone(s.Providers)
	for i, p := range s.Providers {
		s.Providers[i].KeepKey = p.Key != ""
		s.Providers[i].Key = ""
	}
	return s
}

var (
	idPattern    = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)
	routePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:-]{0,99}$`)
)

func ValidModel(m string) bool {
	if m == "" || len(m) > 256 || strings.ContainsAny(m, "?#%\\") || strings.IndexFunc(m, unicode.IsSpace) >= 0 || strings.IndexFunc(m, unicode.IsControl) >= 0 {
		return false
	}
	for _, segment := range strings.Split(m, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

// Prepare also runs before model discovery. An existing secret may only go
// back to its saved endpoint, even when a browser submits a partial edit.
func (p *Provider) Prepare(prev *Config) error {
	p.Name = strings.TrimSpace(p.Name)
	if !idPattern.MatchString(p.ID) {
		return errors.New("标识只能用小写字母、数字、下划线和连字符，首位需为字母或数字，最多 40 位")
	}
	if p.Name == "" {
		p.Name = p.ID
	}
	if len(p.Name) > 120 || strings.IndexFunc(p.Name, unicode.IsControl) >= 0 {
		return errors.New("供应商名称过长或包含无效字符")
	}
	switch p.Protocol {
	case Chat, Responses, OpenAI, Anthropic, Gemini:
	default:
		return errors.New("请选择上游协议")
	}
	base := strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(base, "#\\") || u.RawPath != "" || strings.Contains(u.Path, "%") || (u.Path != "" && path.Clean(u.Path) != u.Path) {
		return errors.New("请填写不含账号、查询参数或片段的 API 根地址")
	}
	local := strings.EqualFold(u.Hostname(), "localhost") || net.ParseIP(u.Hostname()).IsLoopback()
	if u.Scheme != "https" && !(local && u.Scheme == "http") {
		return errors.New("远程供应商需要 HTTPS，本机可使用 HTTP")
	}
	if u.Path == "" {
		if p.Protocol == Gemini {
			u.Path = "/v1beta"
		} else {
			u.Path = "/v1"
		}
	}
	for _, suffix := range []string{"/chat/completions", "/responses", "/messages", "/models"} {
		if strings.HasSuffix(u.Path, suffix) {
			return errors.New("请填写 API 根地址，去掉末尾的 " + suffix)
		}
	}
	p.BaseURL = u.String()
	p.Key = strings.TrimSpace(p.Key)
	if p.KeepKey {
		if prev == nil || p.Key != "" {
			return errors.New("请重新填写 API Key")
		}
		for _, before := range prev.Providers {
			if before.ID == p.ID && before.BaseURL == p.BaseURL && before.Protocol == p.Protocol {
				p.Key = before.Key
				break
			}
		}
		if p.Key == "" {
			return errors.New("地址或协议已更改，请重新填写 API Key")
		}
		p.KeepKey = false
	}
	if len(p.Key) > 8192 || strings.IndexFunc(p.Key, func(r rune) bool { return r < 33 || r > 126 }) >= 0 {
		return errors.New("API Key 包含无效字符或过长")
	}
	return nil
}

func (c *Config) validate(prev *Config) error {
	if len(c.AdminKey) < 20 || len(c.GatewayKey) < 20 || c.AdminKey == c.GatewayKey || c.Revision == 0 {
		return errors.New("配置文件缺少有效的独立管理密钥、网关密钥或版本号")
	}
	if c.Providers == nil {
		c.Providers = []Provider{}
	}
	if c.Routes == nil {
		c.Routes = []Route{}
	}
	ids, models, names := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for i := range c.Providers {
		p := &c.Providers[i]
		if err := p.Prepare(prev); err != nil {
			return err
		}
		if ids[p.ID] {
			return errors.New("供应商标识已存在")
		}
		ids[p.ID] = true
		if len(p.Models) == 0 {
			return errors.New("请至少添加一个模型")
		}
		for _, m := range p.Models {
			key := p.ID + "/" + m
			if !ValidModel(m) || models[key] {
				return fmt.Errorf("%s 的模型 ID 无效或重复", p.ID)
			}
			models[key] = true
			names[m] = true
		}
	}
	for _, route := range c.Routes {
		if !routePattern.MatchString(route.Name) || names[route.Name] {
			return errors.New("别名无效，或与模型 ID、其他别名重复")
		}
		names[route.Name] = true
		if len(route.Targets) < 1 || len(route.Targets) > 4 {
			return errors.New("每个别名可选择 1 到 4 个模型")
		}
		seen := map[string]bool{}
		for _, id := range route.Targets {
			if !models[id] {
				return fmt.Errorf("别名 %s 仍在引用已移除的模型，请先修改别名", route.Name)
			}
			if seen[id] {
				return errors.New("同一别名下的模型不能重复")
			}
			seen[id] = true
		}
	}
	return nil
}

type Target struct {
	Provider Provider
	Model    string
}

func (t Target) ID() string { return t.Provider.ID + "/" + t.Model }

func (c *Config) direct(id string) (Target, bool) {
	provider, model, ok := strings.Cut(id, "/")
	if !ok {
		return Target{}, false
	}
	for _, p := range c.Providers {
		if p.ID == provider && !p.Disabled && slices.Contains(p.Models, model) {
			return Target{p, model}, true
		}
	}
	return Target{}, false
}

var (
	ErrUnknown   = errors.New("unknown or disabled model; see /v1/models")
	ErrAmbiguous = errors.New("ambiguous model; use provider/model")
	ErrOffline   = errors.New("all targets of this alias are disabled")
)

func (c *Config) Resolve(id string) ([]Target, error) {
	for _, r := range c.Routes {
		if r.Name == id {
			var targets []Target
			for _, name := range r.Targets {
				if t, ok := c.direct(name); ok {
					targets = append(targets, t)
				}
			}
			if len(targets) == 0 {
				return nil, ErrOffline
			}
			return targets, nil
		}
	}
	if strings.Contains(id, "/") {
		if t, ok := c.direct(id); ok {
			return []Target{t}, nil
		}
		return nil, ErrUnknown
	}
	var match []Target
	for _, p := range c.Providers {
		if !p.Disabled && slices.Contains(p.Models, id) {
			if len(match) != 0 {
				return nil, ErrAmbiguous
			}
			match = append(match, Target{p, id})
		}
	}
	if len(match) == 0 {
		return nil, ErrUnknown
	}
	return match, nil
}
