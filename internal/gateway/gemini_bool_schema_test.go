package gateway

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
)

// geminiSchemaFields is what Google's Schema object holds
// (ai.google.dev/api/caching#Schema); a key outside it is "Cannot find
// field".
var geminiSchemaFields = map[string]bool{
	"type": true, "format": true, "title": true, "description": true, "nullable": true, "enum": true,
	"maxItems": true, "minItems": true, "properties": true, "required": true, "minProperties": true,
	"maxProperties": true, "minLength": true, "maxLength": true, "pattern": true, "example": true,
	"anyOf": true, "propertyOrdering": true, "default": true, "items": true, "minimum": true, "maximum": true,
}

// geminiSchemaFaults lists where s, a Gemini Schema, has a node that is no
// object or a key the Schema has no field for.
func geminiSchemaFaults(s gjson.Result, at string) []string {
	if !s.IsObject() {
		return []string{at + " = " + s.Raw}
	}
	var bad []string
	s.ForEach(func(k, v gjson.Result) bool {
		key := k.String()
		switch {
		case !geminiSchemaFields[key]:
			bad = append(bad, at+"."+key)
		case key == "items":
			bad = append(bad, geminiSchemaFaults(v, at+".items")...)
		case key == "properties":
			v.ForEach(func(n, p gjson.Result) bool {
				bad = append(bad, geminiSchemaFaults(p, at+".properties["+n.String()+"]")...)
				return true
			})
		case key == "anyOf":
			v.ForEach(func(i, p gjson.Result) bool {
				bad = append(bad, geminiSchemaFaults(p, at+".anyOf["+i.String()+"]")...)
				return true
			})
		}
		return true
	})
	return bad
}

// Every place JSON Schema takes a schema takes a boolean too, and every
// level may carry an x- keyword; none of them reaches Google, and a
// property named x-… is a name, not a keyword, so it stays.
func TestPlainSchemaBooleansAndXKeysEverywhere(t *testing.T) {
	in := `{"type":"object","x-root":1,"$defs":{"Any":true,"None":false,"Cell":{"type":"array","items":true,"x-def":"d"}},
	"properties":{
		"any":true,
		"gone":false,
		"x-region":{"type":"string","x-mcp-header":"Region"},
		"grid":{"type":"array","items":{"type":"array","items":{"type":"array","items":true}}},
		"empty":{"type":"array","items":false},
		"ref":{"$ref":"#/$defs/Any"},
		"cell":{"$ref":"#/$defs/Cell"},
		"never":{"$ref":"#/$defs/None"},
		"either":{"anyOf":[true,{"type":"null"}]},
		"first":{"anyOf":[false,{"type":"integer","x-k":1}]},
		"merged":{"allOf":[true,{"type":"object","properties":{"a":true,"b":{"type":"string","x-b":2}}}]},
		"obj":{"type":"object","properties":{"deep":{"type":"array","items":{"type":"object","properties":{"v":true},"x-n":{"a":1}}}}}
	},"required":["any","gone","never","x-region"]}`
	out := plainSchema(json.RawMessage(in))
	g := gjson.ParseBytes(out)
	if bad := geminiSchemaFaults(g, "parameters"); len(bad) > 0 {
		t.Fatalf("Google would refuse %v in %s", bad, out)
	}
	for _, p := range []string{"properties.gone", "properties.never"} {
		if g.Get(p).Exists() {
			t.Errorf("%s (false) kept: %s", p, g.Get(p).Raw)
		}
	}
	if req := g.Get("required").Raw; strings.Contains(req, "gone") || strings.Contains(req, "never") || !strings.Contains(req, "x-region") {
		t.Errorf("required %s", req)
	}
	if g.Get(`properties.x-region.type`).String() != "string" {
		t.Errorf("x-region property lost: %s", out)
	}
	if e := g.Get("properties.empty"); e.Get("items").Raw != "{}" || e.Get("maxItems").Int() != 0 || !e.Get("maxItems").Exists() {
		t.Errorf("items false: %s", e.Raw)
	}
	if g.Get("properties.grid.items.items.items").Raw != "{}" {
		t.Errorf("grid: %s", g.Get("properties.grid").Raw)
	}
	if g.Get("properties.first.type").String() != "integer" {
		t.Errorf("first: %s", g.Get("properties.first").Raw)
	}
}
