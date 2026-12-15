package cli

import (
	"io"
	"os"
	"testing"
)

// discoveryOut runs `magpie accounts discovery` with args and returns what
// it printed.
func discoveryOut(t *testing.T, args ...string) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() { b, _ := io.ReadAll(r); done <- string(b) }()
	err = run(append([]string{"accounts", "discovery"}, args...))
	w.Close()
	os.Stdout = old
	out := <-done
	r.Close()
	if err != nil {
		t.Fatalf("accounts discovery %v: %v", args, err)
	}
	return out
}
