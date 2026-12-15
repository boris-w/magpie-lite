package provider

import (
	"sync"
)

// answers is a vendor that streams one word on chat completions, and
// keeps the X-Magpie-Fallback and X-Saw-Fallback each request came with.
type answers struct {
	mu   sync.Mutex
	seen []string
}
