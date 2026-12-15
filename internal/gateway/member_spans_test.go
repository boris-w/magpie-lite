package gateway

import (
	"bytes"
	"testing"
)

// TestMemberLinesAllocateOnce: a run of a stream's lines with a model to
// name is made in one allocation, the name written in place, and a run
// with none in no allocation.
func TestMemberLinesAllocateOnce(t *testing.T) {
	run := []byte("data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"model\":\"glm-5\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"Hi\"}}]}\n\n" +
		"data: {\"id\":\"c1\",\"object\":\"chat.completion.chunk\",\"model\":\"glm-5\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\" there\"}}]}\n\n")
	plain := []byte("data: {\"choices\":[{\"delta\":{\"content\":\"Hi\"}}]}\n\n")
	if bytes.Equal(memberLines(run, "z/glm-5", memberPaths), run) {
		t.Fatal("nothing named")
	}
	for name, c := range map[string]struct {
		f    func()
		most float64
	}{
		"named":     {func() { memberLines(run, "z/glm-5", memberPaths) }, 1},
		"none":      {func() { memberLines(plain, "z/glm-5", memberPaths) }, 0},
		"body":      {func() { memberNamedAt(run[6:115], "z/glm-5", []string{"model"}) }, 1},
		"same name": {func() { memberLines(run, "glm-5", memberPaths) }, 0},
	} {
		if n := testing.AllocsPerRun(50, c.f); n > c.most && !raceOn {
			t.Errorf("%s: %.0f allocations, want at most %.0f", name, n, c.most)
		}
	}
}
