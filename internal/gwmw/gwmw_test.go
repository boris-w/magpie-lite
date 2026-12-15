package gwmw

import (
	"net/http"
	"strings"
	"testing"
)

type masker string

func (m masker) JSON(b []byte) ([]byte, int)                              { return b, 0 }
func (m masker) Text(s string) (string, int)                              { return string(m) + s, 1 }
func (masker) Restore(s string, _ bool) string                            { return s }
func (masker) Writer(w http.ResponseWriter) (http.ResponseWriter, func()) { return w, func() {} }

// The last masker registered serves until it is removed; with none, a
// request masking is wanted for is refused (fail closed), and one it isn't
// wanted for goes as it is.
func TestMaskingFailsClosed(t *testing.T) {
	if m, err := Masking(false); m != nil || err != nil {
		t.Fatalf("not wanted: %v %v", m, err)
	}
	if _, err := Masking(true); err != ErrUnmasked {
		t.Fatalf("wanted, none served: %v", err)
	}
	r1 := Mask(masker("1"))
	defer r1()
	r2 := Mask(masker("2"))
	if m, err := Masking(true); err != nil || m != masker("2") {
		t.Fatalf("stacked: %v %v", m, err)
	}
	r2()
	if m, err := Masking(true); err != nil || m != masker("1") {
		t.Fatalf("after the last's removal: %v %v", m, err)
	}
}

// A masker that panics is an error, never the value unmasked.
func TestSafelyTurnsAPanicIntoAnError(t *testing.T) {
	out, err := Safely(func() string { panic("boom") })
	if err == nil || out != "" || !strings.Contains(err.Error(), "nothing was sent") {
		t.Fatalf("%q %v", out, err)
	}
	if out, err := Safely(func() string { return "ok" }); err != nil || out != "ok" {
		t.Fatalf("%q %v", out, err)
	}
}
