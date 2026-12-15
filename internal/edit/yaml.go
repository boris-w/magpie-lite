package edit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"gopkg.in/yaml.v3"
)

// Nested YAML keys are edited through yaml.v3's node tree, which keeps
// comments and key order; indentation comes out as two spaces.

// YAMLText, as a KV's value, is set as the YAML it reads as rather than as
// a string: a list read with GetYAMLText goes back written as it was.
type YAMLText string

// SetYAML sets key paths in a YAML file; a value may be a scalar, a map,
// a slice, a struct with yaml tags or YAMLText. Missing files and parents
// are created. Only the first mapping document can be edited, with empty or
// null trailing documents allowed; invalid input or output leaves the file
// untouched.
func SetYAML(path string, kvs ...KV) error {
	root, err := loadYAMLForEdit(path)
	if err != nil {
		return err
	}
	if root == nil {
		root = &yaml.Node{Kind: yaml.MappingNode}
	}
	for _, kv := range kvs {
		var v yaml.Node
		if t, ok := kv.Value.(YAMLText); ok {
			n, err := parseYAMLDocument([]byte(t))
			if err != nil {
				return fmt.Errorf("%s: %s: %w", path, kv.Path, err)
			}
			if n == nil {
				return fmt.Errorf("%s: %s: not YAML: %q", path, kv.Path, string(t))
			}
			v = *n
		} else if r, ok := kv.Value.(json.RawMessage); ok {
			n, err := yamlOfJSON(r)
			if err != nil {
				return fmt.Errorf("%s: %s: %w", path, kv.Path, err)
			}
			v = *n
		} else if err := v.Encode(kv.Value); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		setYAML(root, strings.Split(kv.Path, "."), &v)
	}
	return writeYAML(path, root)
}

// yamlOfJSON is JSON text as a YAML node in block style, its object keys in
// the order the text has them, where encoding a Go map would sort them.
func yamlOfJSON(r json.RawMessage) (*yaml.Node, error) {
	if !json.Valid(r) {
		return nil, fmt.Errorf("not JSON: %q", string(r))
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(r, &doc); err != nil {
		return nil, err
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 {
		return nil, fmt.Errorf("not one JSON value: %q", string(r))
	}
	var block func(n *yaml.Node)
	block = func(n *yaml.Node) {
		// a string keeps its tag, so the encoder still quotes one that
		// would read as another type ("true", "1")
		n.Style = 0
		for _, c := range n.Content {
			block(c)
		}
	}
	n := doc.Content[0]
	block(n)
	return n, nil
}

// DelYAML removes key paths from a YAML file. A missing file stays missing.
func DelYAML(path string, keyPaths ...string) error {
	root, err := loadYAMLForEdit(path)
	if err != nil || root == nil {
		return err
	}
	changed := false
	for _, kp := range keyPaths {
		parts := strings.Split(kp, ".")
		parent := root
		if len(parts) > 1 {
			parent = lookupYAML(root, parts[:len(parts)-1])
		}
		if parent == nil || parent.Kind != yaml.MappingNode {
			continue
		}
		key := parts[len(parts)-1]
		for i := 0; i+1 < len(parent.Content); i += 2 {
			if parent.Content[i].Value == key {
				parent.Content = append(parent.Content[:i], parent.Content[i+2:]...)
				changed = true
				break
			}
		}
	}
	if !changed {
		return nil
	}
	return writeYAML(path, root)
}

// loadYAMLForEdit validates input even when the requested key is unchanged
// or missing.
func loadYAMLForEdit(path string) (*yaml.Node, error) {
	raw, err := Read(path)
	if err != nil {
		return nil, err
	}
	root, _, err := parseYAMLTop(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return root, nil
}

// parseYAMLDocument validates the first document and any empty/null trailing ones.
func parseYAMLDocument(raw []byte) (*yaml.Node, error) {
	root, _, err := parseYAMLDocuments(raw)
	return root, err
}

// Decode as well as parse: yaml.Node alone accepts duplicate mapping keys.
// Only empty or null trailing documents can be discarded safely. nextLine
// bounds the first document for line edits; it is zero when no other follows.
func parseYAMLDocuments(raw []byte) (root *yaml.Node, nextLine int, err error) {
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	var doc yaml.Node
	if err := dec.Decode(&doc); err == io.EOF {
		return nil, 0, nil
	} else if err != nil {
		return nil, 0, err
	}
	for {
		var extra yaml.Node
		if err := dec.Decode(&extra); err == io.EOF {
			break
		} else if err != nil {
			return nil, 0, err
		}
		if nextLine == 0 {
			nextLine = extra.Line
		}
		if len(extra.Content) == 0 {
			continue
		}
		n := extra.Content[0]
		if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!null" {
			return nil, 0, fmt.Errorf("expected a single YAML document")
		}
		var null any
		if err := n.Decode(&null); err != nil {
			return nil, 0, err
		}
	}
	if len(doc.Content) == 0 {
		return nil, nextLine, nil
	}
	root = doc.Content[0]
	var decoded any
	if err := root.Decode(&decoded); err != nil {
		return nil, 0, err
	}
	// comments above the first key belong to the document
	if doc.HeadComment != "" && root.HeadComment == "" {
		root.HeadComment = doc.HeadComment
	}
	return root, nextLine, nil
}

func writeYAML(path string, root *yaml.Node) error {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := enc.Close(); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	// Reparse the rendered text: replacing or removing a node can leave a
	// dangling alias even though the original node tree was valid.
	if _, err := parseYAMLDocument(buf.Bytes()); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	orig, _ := Read(path)
	out := buf.Bytes()
	if Mark != nil {
		lines := splitLines(string(out))
		out = []byte(strings.Join(MarkYAMLLines(lines, string(orig)), "\n"))
	}
	return WriteAtomic(path, keepCRLF(out, orig))
}

func lookupYAML(n *yaml.Node, parts []string) *yaml.Node {
	for _, p := range parts {
		if n.Kind != yaml.MappingNode {
			return nil
		}
		var next *yaml.Node
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == p {
				next = n.Content[i+1]
				break
			}
		}
		if next == nil {
			return nil
		}
		n = next
	}
	return n
}

// setYAML puts v at parts under the mapping m. An existing value is
// replaced in place, keeping the comments beside it; a scalar in the way
// of a deeper key becomes a mapping.
func setYAML(m *yaml.Node, parts []string, v *yaml.Node) {
	for i, p := range parts {
		last := i == len(parts)-1
		var cur *yaml.Node
		for j := 0; j+1 < len(m.Content); j += 2 {
			if m.Content[j].Value == p {
				cur = m.Content[j+1]
				break
			}
		}
		if cur == nil {
			// the {} a key taken out left (Hermes's providers: {} after
			// a disconnect) is filled in block style, not on one line
			if len(m.Content) == 0 {
				m.Style &^= yaml.FlowStyle
			}
			cur = &yaml.Node{Kind: yaml.MappingNode}
			if last {
				cur = v
			}
			m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: p}, cur)
			m = cur
			continue
		}
		if last {
			v.HeadComment, v.LineComment, v.FootComment = cur.HeadComment, cur.LineComment, cur.FootComment
			*cur = *v
			return
		}
		if cur.Kind != yaml.MappingNode {
			*cur = yaml.Node{Kind: yaml.MappingNode, HeadComment: cur.HeadComment, LineComment: cur.LineComment}
		}
		m = cur
	}
}

// blockSequence is whether raw's first document is a block list: its
// first line past blank ones, comments, directives and a "---" starts
// with "- ". BlockList has nothing to do for one, and decoding the whole
// file to learn so was most of what reading a dsh patch list cost (every
// /api/drift poll reads each profile's: 444 MB in 37 minutes of a live
// magpie).
func blockSequence(raw string) bool {
	for len(raw) > 0 {
		line, rest, _ := strings.Cut(raw, "\n")
		raw = rest
		t := strings.TrimLeft(strings.TrimRight(line, "\r"), " \t")
		switch {
		case t == "", strings.HasPrefix(t, "#"), strings.HasPrefix(line, "%"):
			continue
		case line == "---" || strings.HasPrefix(line, "--- ") || strings.HasPrefix(line, "---\t") || strings.HasPrefix(line, "---\r"):
			// a document start: what follows it on the line is the
			// document's first
			t = strings.TrimLeft(strings.TrimRight(line[3:], "\r"), " \t")
			if t == "" || strings.HasPrefix(t, "#") {
				continue
			}
		}
		return t == "-" || strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "-\t")
	}
	return false
}

// BlockList is raw, a file whose one document is a top-level sequence
// written in flow style ([ {id: a}, {id: b} ], what dsh's own writers keep
// a file that starts as []), with that sequence written as a block list
// instead: one "- " item after another, each entry's mappings and lists in
// block style too, its scalars quoted as they were. The lines before the
// sequence and the comment lines after it stay as written. ok is false, and
// raw is left to the caller, for anything else: a block list, a mapping,
// several documents, or text that isn't YAML.
func BlockList(raw string) (string, bool) {
	if blockSequence(raw) {
		return "", false
	}
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	dec := yaml.NewDecoder(strings.NewReader(raw))
	var doc, more yaml.Node
	if dec.Decode(&doc) != nil || dec.Decode(&more) == nil {
		return "", false
	}
	if len(doc.Content) != 1 {
		return "", false
	}
	seq := doc.Content[0]
	if seq.Kind != yaml.SequenceNode || seq.Style&yaml.FlowStyle == 0 {
		return "", false
	}
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	start := min(max(seq.Line-1, 0), len(lines))
	end := len(lines)
	for end > start {
		if t := strings.TrimSpace(lines[end-1]); t != "" && !strings.HasPrefix(t, "#") {
			break
		}
		end--
	}
	out := append([]string{}, lines[:start]...)
	if len(seq.Content) == 0 {
		out = append(out, "[]")
	} else {
		seq.HeadComment, seq.LineComment, seq.FootComment = "", "", ""
		unflow(seq)
		var buf bytes.Buffer
		enc := yaml.NewEncoder(&buf)
		enc.SetIndent(2)
		if enc.Encode(seq) != nil || enc.Close() != nil {
			return "", false
		}
		out = append(out, strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")...)
	}
	out = append(out, lines[end:]...)
	return strings.Join(out, "\n") + "\n", true
}

// unflow writes n's mappings and sequences in block style.
func unflow(n *yaml.Node) {
	n.Style &^= yaml.FlowStyle
	for _, c := range n.Content {
		unflow(c)
	}
}
