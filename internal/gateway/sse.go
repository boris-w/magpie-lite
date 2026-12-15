package gateway

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
)

// readSSE walks a server-sent event stream, calling fn with each event's
// name and data. Data lines of one event are joined with newlines.
func readSSE(r io.Reader, fn func(event, data string) error) error {
	if _, ok := r.(*bareErrorReader); !ok {
		r = bareErrors(r)
	}
	// The scanner's buffer comes from a pool and goes back to it: no line
	// is kept past the scan that read it (what fn is given is copied).
	held := readSSELines.Get().(*[]byte)
	defer readSSELines.Put(held)
	sc := bufio.NewScanner(r)
	sc.Buffer((*held)[:0], 32<<20)
	var event string
	var named []string // the stream's event names, each made a string once
	var data []byte    // the event's data lines, joined with newlines
	lines := 0
	flush := func() error {
		if lines == 0 {
			event = ""
			return nil
		}
		err := fn(event, string(data))
		event, data, lines = "", data[:0], 0
		return err
	}
	for sc.Scan() {
		line := sc.Bytes()
		switch {
		case len(line) == 0:
			if err := flush(); err != nil {
				return err
			}
		case line[0] == ':':
			// A heartbeat carries no event.
		case bytes.HasPrefix(line, readEventField):
			event = eventName(&named, bytes.TrimSpace(line[6:]))
		case bytes.HasPrefix(line, readDataField):
			if len(data)+len(line) > 32<<20 {
				return errors.New("SSE event too large")
			}
			if lines > 0 {
				data = append(data, '\n')
			}
			data = append(data, bytes.TrimPrefix(line[5:], readFieldSpace)...)
			lines++
		}
	}
	if err := flush(); err != nil {
		return err
	}
	return sc.Err()
}

// eventName is v as a string, the one named has if it has it: a stream
// names its events from a few names, again and again.
func eventName(named *[]string, v []byte) string {
	for _, n := range *named {
		if n == string(v) {
			return n
		}
	}
	n := string(v)
	if len(*named) < 16 {
		*named = append(*named, n)
	}
	return n
}

var (
	readEventField, readDataField, readFieldSpace = []byte("event:"), []byte("data:"), []byte(" ")
	// Reuse one small scanner buffer per stream.
	readSSELines = sync.Pool{New: func() any { b := make([]byte, 64<<10); return &b }}
)

// sseWriter writes events to a client and flushes each one.
type sseWriter struct {
	w     http.ResponseWriter
	f     http.Flusher
	begun bool
	err   error
}

func newSSEWriter(w http.ResponseWriter) *sseWriter {
	f, _ := w.(http.Flusher)
	return &sseWriter{w: w, f: f}
}

func (s *sseWriter) begin() {
	if s.begun {
		return
	}
	s.begun = true
	h := s.w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("X-Accel-Buffering", "no")
	s.w.WriteHeader(http.StatusOK)
	s.flush()
}

func (s *sseWriter) flush() {
	if s.f != nil {
		s.f.Flush()
	}
}

// event writes one event; a JSON-marshallable value or a raw string.
func (s *sseWriter) event(name string, v any) {
	s.raw(sseBytes(name, v))
}

// raw writes one event as sseBytes makes it: its lines and the blank
// line after.
func (s *sseWriter) raw(b []byte) {
	s.begin()
	if s.err != nil {
		return
	}
	_, s.err = s.w.Write(b)
	s.flush()
}

// sseBytes is one event's bytes as the stream carries them: v is a
// JSON-marshallable value or a raw string.
func sseBytes(name string, v any) []byte {
	var b bytes.Buffer
	if name != "" {
		b.WriteString("event: ")
		b.WriteString(name)
		b.WriteByte('\n')
	}
	b.WriteString("data: ")
	switch x := v.(type) {
	case string:
		b.WriteString(x)
	case []byte:
		b.Write(x)
	case json.RawMessage:
		b.Write(x)
	default:
		j, _ := json.Marshal(x)
		b.Write(j)
	}
	b.WriteString("\n\n")
	return b.Bytes()
}
