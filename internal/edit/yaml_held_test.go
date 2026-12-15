package edit

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// blockSequence, BlockList's shortcut, says a block list for exactly the
// texts whose first document a decode finds a block sequence in.
func TestBlockSequenceAgreesWithADecode(t *testing.T) {
	for _, raw := range []string{
		"- a\n- b\n",
		"-\n",
		"-\ta\n",
		"# head\n\n- id: a\n  x: 1\n",
		"---\n- a\n",
		"--- - a\n",
		"--- # c\n- a\n",
		"%YAML 1.2\n---\n- a\n",
		"  - a\n  - b\n",
		"- a\r\n- b\r\n",
		"[]\n",
		"[a, b]\n",
		"# c\n[\n  {id: a},\n]\n",
		"--- [a]\n",
		"---\n[a]\n",
		"a: 1\n",
		"-1\n",
		"--x\n",
		"---\n",
		"",
		"# only a comment\n",
		"key: [- a]\n",
		"!!seq [a]\n",
		"&x [a]\n",
	} {
		var doc yaml.Node
		dec := yaml.NewDecoder(strings.NewReader(raw))
		ok := dec.Decode(&doc) == nil && len(doc.Content) == 1 && doc.Content[0].Kind == yaml.SequenceNode
		block, flow := ok && doc.Content[0].Style&yaml.FlowStyle == 0, ok && doc.Content[0].Style&yaml.FlowStyle != 0
		// a block list is told without a decode; a flow list never is
		// (text that isn't YAML may go either way: BlockList leaves it)
		if got := blockSequence(raw); block && !got || flow && got {
			t.Errorf("%q: blockSequence %v, a decode: block %v, flow %v", raw, got, block, flow)
		}
		if blockSequence(raw) {
			if _, ok := BlockList(raw); ok {
				t.Errorf("%q: a block list rewritten", raw)
			}
		}
	}
	if got, ok := BlockList("[{id: a}, {id: b}]\n"); !ok || !strings.Contains(got, "- id: a") {
		t.Errorf("a flow list: %q %v", got, ok)
	}
}
