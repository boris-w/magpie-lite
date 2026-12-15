package provider

import (
	"os"
	"testing"
	"time"
)

// The siblings written through writePrivate hold still too.
func TestWritePrivateSameBytesLeavesFile(t *testing.T) {
	p := t.TempDir() + "/x.json"
	if err := writePrivate(p, []byte("{}\n")); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	os.Chtimes(p, old, old)
	if err := writePrivate(p, []byte("{}\n")); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(p); !fi.ModTime().Equal(old) {
		t.Fatal("the same bytes moved the file's time")
	}
	if err := writePrivate(p, []byte("{\"a\":1}\n")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != "{\"a\":1}\n" {
		t.Fatalf("changed bytes not written: %q", b)
	}
}
