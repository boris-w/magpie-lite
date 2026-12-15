package edit

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// parseYAMLTop requires a mapping root, treating an empty null document as empty.
// nextLine is the first trailing document's line, or zero when none follows.
func parseYAMLTop(raw []byte) (root *yaml.Node, nextLine int, err error) {
	root, nextLine, err = parseYAMLDocuments(raw)
	if err != nil || root == nil {
		return nil, nextLine, err
	}
	if root.Kind == yaml.ScalarNode && root.Tag == "!!null" && root.Value == "" {
		return nil, nextLine, nil
	}
	if root.Kind != yaml.MappingNode {
		return nil, 0, fmt.Errorf("line %d: top level is not a YAML mapping", root.Line)
	}
	return root, nextLine, nil
}

// Positions, comments and spelling do not affect a value. Alias names can be
// compared directly: their definitions are in the unchanged prefix.
func sameYAMLValue(a, b *yaml.Node) bool {
	if a.Kind != b.Kind || a.Tag != b.Tag || a.Value != b.Value || a.Anchor != b.Anchor || len(a.Content) != len(b.Content) {
		return false
	}
	for i := range a.Content {
		if !sameYAMLValue(a.Content[i], b.Content[i]) {
			return false
		}
	}
	return true
}
