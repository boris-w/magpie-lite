// Package gwmw is the gateway's middleware point (P3 of
// docs/subsystems/plugin-runtime.md): what changes a request on its way
// through the gateway and its reply on the way back. It has two places,
// each with its own failure policy:
//
//   - Agent: a request an agent sent, in the agent's own API, before the
//     gateway routes it, and its reply as the agent gets it. The JS gateway
//     middleware (internal/middleware) is the one there, registered by
//     plugins/middleware. It fails open: a middleware that fails leaves the
//     request as it was. A Run that is also Tried changes the body again
//     for each provider the gateway tries the request on, and one that is
//     also Accounts can have an account passed over for the request.
//   - Masker: what magpie sends to a vendor, masked as the settings say,
//     and what the vendor answers with the values back. The redact plugin
//     registers it. It fails closed: when the settings ask for masking and
//     no masker is served, or the masker fails, nothing is sent.
package gwmw

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sync"
)

// Info is what an agent middleware is told of a request.
type Info struct {
	Protocol string `json:"protocol"` // the agent's API: anthropic, chat, responses, gemini
	Model    string `json:"model"`
	Stream   bool   `json:"stream"`
	Path     string `json:"path"`
	Agent    string `json:"agent,omitempty"`
	// Caller is the agent the request came from, here or on the first of
	// the magpies that passed it on: what a plugin's chat.headers is told
	// as input.caller. nil when no agent is known.
	Caller *Caller `json:"caller,omitempty"`
}

// Caller is the agent a request came from, as the gateway records it:
// its id, the name people know it by, and the computers it came through
// when other magpies passed it on (the agent's first; empty for an agent
// on this computer). The same shape and value as a plugin's
// chat.headers input.caller, so a plugin reads one caller wherever it is
// told one.
type Caller struct {
	Agent string   `json:"agent"`
	Name  string   `json:"name"`
	Via   []string `json:"via"`
}

// Reject is a request a middleware turned away: the agent gets Status with
// Message in its API's error shape.
type Reject struct {
	Status  int
	Message string
}

// Agent is a middleware on agents' requests.
type Agent interface {
	// Begin is asked as a request starts; nil leaves it alone
	Begin(Info) Run
}

// Run is an agent middleware on one request.
type Run interface {
	// Request is the body the gateway, or the next middleware, gets; a
	// Reject ends the request there
	Request(body []byte) ([]byte, *Reject)
	// Wrap is the writer the reply goes through; done writes what it holds
	Wrap(w http.ResponseWriter) (http.ResponseWriter, func())
	// End is the request's end, after done
	End()
}

// Masker masks what magpie sends to a vendor and puts the values back in
// what comes back. It reads its settings itself; Wanted is the core's
// reading of whether any are asked for.
type Masker interface {
	// JSON is body masked, and how many values it swapped
	JSON(body []byte) ([]byte, int)
	// Text is s masked, and how many values it swapped
	Text(s string) (string, int)
	// Restore is s with the values masked before back
	Restore(s string, escaped bool) string
	// Writer wraps w so what is written has the values back; done writes
	// what it still holds
	Writer(w http.ResponseWriter) (http.ResponseWriter, func())
}

// Hit is one value a masker found, told without the value: its kind,
// the finder that found it (rule, yours, word, model or known), its
// placeholder, what was done with it (Action: "" masked, "warn" sent as
// written, "block" masked and the request to be held back), and as much
// of it as may be kept where it may not (Head, its first character or a
// key's prefix, and Len, how many it has). Image says it was found in the
// text of an image the request carries, where masked means covered with
// its placeholder drawn in the box (put back in the answer as in text); an
// image whose text couldn't be read is a hit of its own, Action Unread
// and Kind "IMAGE", sent as written with nothing found in it.
type Hit struct {
	Kind, By, Placeholder, Action, Head string
	Len                                 int
	Image                               bool
}

// Unread is a Hit's Action for an image sent as written because its text
// couldn't be read: nothing in it was looked for.
const Unread = "unread"

// Teller is a Masker that says what it masked too, for the record of
// what was masked; one that doesn't is counted only.
type Teller interface {
	// JSONHits is JSON, with each value it swapped, once for each place
	JSONHits(body []byte) ([]byte, []Hit)
	// TextHits is Text, with each value it swapped
	TextHits(s string) (string, []Hit)
	// Value is the value behind a placeholder, while the masker remembers
	// it
	Value(placeholder string) (string, bool)
}

// ContextTeller is a Teller whose masking can wait (for a local model's
// turn) and stops waiting when ctx ends: the client went away, or the
// gateway gave up on the request. It then fails, as a masker that can't
// mask does, and nothing is sent.
type ContextTeller interface {
	JSONHitsContext(ctx context.Context, body []byte) ([]byte, []Hit)
	TextHitsContext(ctx context.Context, s string) (string, []Hit)
}

var (
	mu      sync.Mutex
	maskers []*Masker
)

func add[T any](l *[]*T, v T) (remove func()) {
	e := &v
	mu.Lock()
	*l = append(*l, e)
	mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			mu.Lock()
			defer mu.Unlock()
			*l = slices.DeleteFunc(slices.Clone(*l), func(x *T) bool { return x == e })
		})
	}
}

// Mask serves m until remove. Registering one while another is served
// stacks: the last serves until it is removed.
func Mask(m Masker) (remove func()) { return add(&maskers, m) }

var ErrUnmasked = fmt.Errorf("the gateway cannot apply the requested masking, so nothing was sent")

// Served returns the gateway's active masker.
func Served() (Masker, bool) {
	mu.Lock()
	defer mu.Unlock()
	if n := len(maskers); n > 0 {
		return *maskers[n-1], true
	}
	return nil, false
}

// Masking is the masker for a request: nil, nil when masking isn't wanted;
// ErrUnmasked when it is and none serves. Fail closed.
func Masking(wanted bool) (Masker, error) {
	if !wanted {
		return nil, nil
	}
	if m, ok := Served(); ok {
		return m, nil
	}
	return nil, ErrUnmasked
}

// Safely runs a masker's call: one that panics is an error, not a request
// sent as it is.
func Safely[T any](f func() T) (out T, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("masking failed, so nothing was sent: %v", r)
		}
	}()
	return f(), nil
}
