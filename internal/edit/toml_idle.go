package edit

import (
	"sync/atomic"
	"testing"
)

var tomlKept struct {
	last  atomic.Int64 // UnixNano of the last whole parse used
	armed atomic.Bool
	off   bool
}

func init() { tomlKept.off = testing.Testing() }
