package gui

import (
	"os"
	"path/filepath"
	"testing"
)

// WebKitGTK names its data folder after the program; a release run as
// downloaded kept the pages' localStorage under its executable's name. It
// moves to programName's folder, never over one that is there already.
func TestKeepWebData(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	old := filepath.Base(exe)
	for _, tc := range []struct {
		name          string
		webkit, there bool
		moved         bool
	}{
		{"webkit data under the executable's name", true, false, true},
		{"magpie's folder there already", true, true, false},
		{"a folder that isn't WebKit's", false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := t.TempDir()
			t.Setenv("XDG_DATA_HOME", data)
			from, to := filepath.Join(data, old), filepath.Join(data, programName)
			sub := "other"
			if tc.webkit {
				sub = "localstorage"
			}
			if err := os.MkdirAll(filepath.Join(from, sub), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(from, sub, "file__0.localstorage"), []byte("favourites"), 0o644); err != nil {
				t.Fatal(err)
			}
			if tc.there { // even empty, it is magpie's, which a rename would replace
				if err := os.MkdirAll(to, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			keepWebData()
			b, err := os.ReadFile(filepath.Join(to, sub, "file__0.localstorage"))
			if moved := err == nil && string(b) == "favourites"; moved != tc.moved {
				t.Fatalf("moved to %s: %v, want %v (%v)", to, moved, tc.moved, err)
			}
			if _, err := os.Stat(from); os.IsNotExist(err) != tc.moved {
				t.Fatalf("%s left behind: %v", from, err)
			}
		})
	}
}
