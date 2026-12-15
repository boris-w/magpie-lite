package provider

import (
	"testing"
)

// BenchmarkUnretire is what an answered request's Unretire costs it.
func BenchmarkUnretire(b *testing.B) {
	home := b.TempDir()
	b.Setenv("HOME", home)
	b.Setenv("USERPROFILE", home)
	b.Setenv("XDG_CONFIG_HOME", b.TempDir())
	Retire("p", "x")
	for b.Loop() {
		Unretire("p", "m")
	}
}
