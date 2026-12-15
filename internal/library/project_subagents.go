package library

import (
	"path/filepath"
)

func (p *Project) rel(abs string) string {
	r, _ := filepath.Rel(p.Dir, abs)
	return filepath.ToSlash(r)
}
