package edit

import (
	"bytes"
	"strings"
)

// PatchJSON prepares one change for preview or an atomic write. A nil value
// deletes that path. Keep the same comment and line-ending rules as SetJSON.
func PatchJSON(raw []byte, changes []KV) ([]byte, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = []byte("{}\n")
	}
	out := raw
	var err error
	for _, kv := range changes {
		if kv.Value == nil {
			out, _, err = delJSONBytes(out, kv.Path)
		} else {
			out, err = setJSONBytes(out, kv.Path, kv.Value)
		}
		if err != nil {
			return nil, err
		}
	}
	return checkJSONC(keepCRLF(out, raw), raw)
}

// PatchTOML prepares top-level keys and one owned table together. A nil
// value deletes a key, an empty table removes it. The parser locates the
// values so a comment or a multiline string that looks like a key is safe.
func PatchTOML(raw []byte, top []KV, table Table) ([]byte, error) {
	orig := string(raw)
	lines := splitLines(orig)
	doc, err := parseTOMLFile(lines)
	if err != nil {
		return nil, err
	}
	at, err := tomlOrdinaryTable(doc.tables, table.Name)
	if err != nil {
		return nil, err
	}
	// Change the table first, below the top-level keys whose spans follow.
	rest := lines
	if at.from >= 0 {
		end := tomlLead(lines, at)
		rest = append([]string{}, lines[:at.from]...)
		if len(table.KVs) != 0 {
			rest = append(rest, tomlTableLines(table)...)
			if end < len(lines) {
				rest = append(rest, "")
			}
		}
		rest = append(rest, lines[end:]...)
	} else if len(table.KVs) != 0 {
		rest = tomlInsert(lines, tomlTail(lines, doc, nil), tomlTableLines(table))
	}
	var out []string
	pos := 0
	written := make(map[string]bool)
	for _, k := range doc.root.keys {
		for _, kv := range top {
			if k.name != kv.Path {
				continue
			}
			out = append(out, rest[pos:k.from]...)
			if kv.Value != nil {
				out = append(out, k.prefix+tomlLiteral(kv.Value)+k.suffix)
			}
			written[k.name] = true
			pos = k.to
			break
		}
	}
	for _, kv := range top {
		if !written[kv.Path] && kv.Value != nil {
			out = append(out, kv.Path+" = "+tomlLiteral(kv.Value))
		}
	}
	out = append(out, rest[pos:]...)
	data := []byte(joinLinesLike(tomlEnding(out, lines), orig))
	if err := validateTOML(data); err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(data)) == "" {
		return nil, nil
	}
	return data, nil
}
