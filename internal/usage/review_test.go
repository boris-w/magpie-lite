package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUsageLogIncrementalAndReplacement(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	Append(Record{Model: "first"})
	if len(Load(time.Time{})) != 1 {
		t.Fatal("initial read")
	}
	f, err := os.OpenFile(Path(), os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(`{"model":"second"`)
	f.Close()
	if len(Load(time.Time{})) != 1 {
		t.Fatal("partial line was consumed")
	}
	f, _ = os.OpenFile(Path(), os.O_APPEND|os.O_WRONLY, 0600)
	f.WriteString("}\n")
	f.Close()
	if rs := Load(time.Time{}); len(rs) != 2 || rs[1].Model != "second" {
		t.Fatalf("completed line %+v", rs)
	}
	replacement := filepath.Join(dir, "replacement")
	os.WriteFile(replacement, []byte("{\"model\":\"replacement\"}\n"), 0600)
	os.Rename(replacement, Path())
	if rs := Load(time.Time{}); len(rs) != 1 || rs[0].Model != "replacement" {
		t.Fatalf("replacement %+v", rs)
	}
}
