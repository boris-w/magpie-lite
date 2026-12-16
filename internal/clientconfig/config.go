package clientconfig

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"unicode/utf8"

	"github.com/tidwall/jsonc"
	"github.com/yetone/magpie/internal/edit"
)

// Only these settings are saved for undo. In particular there is no copy of
// a client's login, MCP servers, project settings or other environment.
type fields struct {
	Values   map[string]string `json:"values"`
	Env      bool              `json:"env,omitempty"`
	Provider map[string]string `json:"provider,omitempty"`
}

const providerID = "magpie_lite"

var (
	claudeFields   = []string{"ANTHROPIC_BASE_URL", "ANTHROPIC_MODEL", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN"}
	codexFields    = []string{"model_provider", "model"}
	providerFields = []string{"name", "base_url", "wire_api", "experimental_bearer_token"}
	errFormat      = errors.New("format")
)

func (f fields) hash() string {
	b, _ := json.Marshal(f)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// object rejects duplicate keys. JSON readers disagree about which value
// wins, so editing just one could leave a different endpoint in effect.
func object(data []byte) (map[string]json.RawMessage, error) {
	if !json.Valid(data) {
		return nil, errFormat
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, errFormat
	}
	out := map[string]json.RawMessage{}
	for d.More() {
		k, err := d.Token()
		if err != nil {
			return nil, errFormat
		}
		name, ok := k.(string)
		if !ok || out[name] != nil {
			return nil, errFormat
		}
		var v json.RawMessage
		if d.Decode(&v) != nil {
			return nil, errFormat
		}
		out[name] = v
	}
	return out, nil
}

func claudeEnv(raw []byte) (map[string]json.RawMessage, error) {
	doc, err := object(jsonc.ToJSON(raw))
	if err != nil || doc["env"] == nil {
		return nil, err
	}
	return object(doc["env"])
}

func inspect(client string, raw []byte) (fields, error) {
	f := fields{Values: map[string]string{}}
	if !utf8.Valid(raw) {
		return f, errFormat
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return f, nil
	}
	if client == claude {
		env, err := claudeEnv(raw)
		if err != nil {
			return f, err
		}
		f.Env = env != nil
		for _, key := range claudeFields {
			if v, ok := env[key]; ok {
				var s string
				if len(v) == 0 || v[0] != '"' || json.Unmarshal(v, &s) != nil {
					return f, errFormat
				}
				f.Values[key] = s
			}
		}
		return f, nil
	}
	var doc map[string]any
	if edit.UnmarshalTOML(raw, &doc) != nil {
		return f, errFormat
	}
	for _, key := range codexFields {
		if v, ok := doc[key]; ok {
			s, ok := v.(string)
			if !ok {
				return f, errFormat
			}
			f.Values[key] = s
		}
	}
	if v, ok := doc["model_providers"]; ok {
		providers, ok := v.(map[string]any)
		if !ok {
			return f, errFormat
		}
		if v, ok := providers[providerID]; ok {
			p, ok := v.(map[string]any)
			if !ok {
				return f, errFormat
			}
			f.Provider = map[string]string{}
			for k, v := range p {
				s, ok := v.(string)
				if !ok {
					return f, errors.New("reserved")
				}
				f.Provider[k] = s
			}
		}
	}
	return f, nil
}

func (d destination) settings(client string) fields {
	if client == claude {
		return fields{Env: true, Values: map[string]string{
			"ANTHROPIC_BASE_URL": d.base, "ANTHROPIC_MODEL": d.model, d.auth: d.key,
		}}
	}
	return fields{
		Values:   map[string]string{"model_provider": providerID, "model": d.model},
		Provider: map[string]string{"name": "Magpie Lite", "base_url": d.base, "wire_api": "responses", "experimental_bearer_token": d.key},
	}
}

func changes(keys []string, values map[string]string) []edit.KV {
	var out []edit.KV
	for _, k := range keys {
		kv := edit.KV{Path: k}
		if v, ok := values[k]; ok {
			kv.Value = v
		}
		out = append(out, kv)
	}
	return out
}

func (f fields) patch(client string, raw []byte) ([]byte, error) {
	var out []byte
	var err error
	if client == claude {
		kv := changes(claudeFields, f.Values)
		for i := range kv {
			kv[i].Path = "env." + kv[i].Path
		}
		out, err = edit.PatchJSON(raw, kv)
		if err != nil {
			return nil, errFormat
		}
		// Only remove an env object that this connection created and
		// which has no other entries after restoring the previous fields.
		if !f.Env {
			env, err := claudeEnv(out)
			if err != nil {
				return nil, errFormat
			}
			if env != nil && len(env) == 0 {
				out, err = edit.PatchJSON(out, []edit.KV{{Path: "env"}})
				if err != nil {
					return nil, errFormat
				}
			}
		}
	} else {
		t := edit.Table{Name: "model_providers." + providerID}
		if f.Provider != nil {
			t.KVs = changes(providerFields, f.Provider)
		}
		out, err = edit.PatchTOML(raw, changes(codexFields, f.Values), t)
	}
	if err != nil {
		return nil, errFormat
	}
	after, err := inspect(client, out)
	if err != nil || !maps.Equal(after.Values, f.Values) || !maps.Equal(after.Provider, f.Provider) ||
		(after.Provider == nil) != (f.Provider == nil) {
		return nil, errFormat
	}
	return out, nil
}

// A managed setting or a client's own selected profile can have higher
// priority than the connection. Leave those choices to the user.
func conflicts(client string, raw []byte) bool {
	if len(bytes.TrimSpace(raw)) == 0 {
		return false
	}
	if client == claude {
		env, _ := claudeEnv(raw)
		for _, k := range []string{"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY"} {
			if v := strings.ToLower(strings.Trim(string(env[k]), `" `)); v != "" && v != "0" && v != "false" {
				return true
			}
		}
		return false
	}
	var doc map[string]any
	if edit.UnmarshalTOML(raw, &doc) != nil {
		return true
	}
	profile, _ := doc["profile"].(string)
	profiles, _ := doc["profiles"].(map[string]any)
	active, _ := profiles[profile].(map[string]any)
	return profile != "" && (active["model"] != nil || active["model_provider"] != nil)
}
