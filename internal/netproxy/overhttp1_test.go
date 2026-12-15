package netproxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"syscall"
	"testing"
)

// A request under OverHTTP1 goes over HTTP/1.1 to every host, through a
// provider's proxy (With) too; one without it over HTTP/2 as before.
func TestOverHTTP1EveryHost(t *testing.T) {
	clearProxyEnv(t)
	srv, d := h2Server(t, nil)
	other, _ := h2Server(t, nil)
	h1 := OverHTTP1(context.Background())
	for _, u := range []string{srv.URL, other.URL} {
		if got := protoOf(t, d, h1, u); got != "HTTP/1.1" {
			t.Errorf("%s under OverHTTP1 spoken %s", u, got)
		}
	}
	if got := protoOf(t, d, With(h1, ""), srv.URL); got != "HTTP/1.1" {
		t.Errorf("With dropped OverHTTP1: spoken %s", got)
	}
	if got := protoOf(t, d, context.Background(), srv.URL); got != "HTTP/2.0" {
		t.Errorf("not asked, spoken %s", got)
	}
}

func TestBrokeOff(t *testing.T) {
	for _, err := range []error{
		io.ErrUnexpectedEOF,
		fmt.Errorf("read: %w", syscall.ECONNRESET),
		errors.New("stream error: stream ID 1; INTERNAL_ERROR; received from peer"),
		errors.New("http2: server sent GOAWAY and closed the connection"),
		errors.New("http2: client connection lost"),
	} {
		if !BrokeOff(err) {
			t.Errorf("BrokeOff(%v) = false", err)
		}
	}
	for _, err := range []error{nil, context.Canceled, fmt.Errorf("x: %w", context.DeadlineExceeded), errors.New("download magpie: 404 Not Found")} {
		if BrokeOff(err) {
			t.Errorf("BrokeOff(%v) = true", err)
		}
	}
}
