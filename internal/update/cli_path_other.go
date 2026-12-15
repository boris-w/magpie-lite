//go:build !windows

package update

import (
	"fmt"
	"os"
	"path/filepath"
)

// cliPlace links exe as magpie in dir, over what is there.
func cliPlace(exe, dir string) error {
	dst := filepath.Join(dir, "magpie")
	if sameFile(dst, exe) {
		return nil
	}
	if st, err := os.Lstat(dst); err == nil && st.IsDir() {
		return fmt.Errorf("%s is a folder", dst)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := dst + ".magpie-new"
	os.Remove(tmp)
	if err := os.Symlink(exe, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
