package library

import (
	"os"
	"path/filepath"
	"testing"
)

func offView(t *testing.T, name string) SkillView {
	t.Helper()
	v, err := Read(nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range v.Skills {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no skill %s in %+v", name, v.Skills)
	return SkillView{}
}

func given(h, agentDir, name string) bool {
	_, err := os.Lstat(filepath.Join(h, agentDir, "skills", name))
	return err == nil
}
