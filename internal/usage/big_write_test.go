package usage

import (
	"testing"
)

func TestInferredKindsShareThePurposeOfTheirKind(t *testing.T) {
	for _, kind := range []string{KindAgentSummary, KindAutoMode} {
		if PurposeOf(kind+InferredSuffix) != PurposeOf(kind) || PurposeOf(kind) != "kind:"+kind {
			t.Errorf("%s: purposes %q, %q", kind, PurposeOf(kind), PurposeOf(kind+InferredSuffix))
		}
		if purposeKinds[kind+InferredSuffix].Name != purposeKinds[kind].Name+" (inferred)" {
			t.Errorf("%s: inferred name %q", kind, purposeKinds[kind+InferredSuffix].Name)
		}
	}
}
