package gateway

import (
	"bytes"
	"log"
	"strings"
	"sync"
	"testing"
	"time"
)

// lockedLog is the standard logger's output for a test, safe to read
// while the gateway's goroutines write it.
type lockedLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *lockedLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *lockedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

func catchLog(t *testing.T) *lockedLog {
	t.Helper()
	l := &lockedLog{}
	old := log.Writer()
	log.SetOutput(l)
	t.Cleanup(func() { log.SetOutput(old) })
	return l
}

// The same failure over and over is logged once a minute, with how many
// times it came in between.
func TestFailedCallLineOncePerMinute(t *testing.T) {
	failedLog.Lock()
	failedLog.last = nil
	failedLog.Unlock()
	c := Call{Agent: "codex", Model: "gpt-6.1-sol", Provider: "openai", Status: 502, Millis: 1200, Error: "OpenAI closed the stream"}
	now := time.Date(2026, 11, 2, 15, 27, 0, 0, time.UTC)
	line, ok := failedCallLine(c, now)
	if !ok || !strings.Contains(line, "codex's call to gpt-6.1-sol on openai failed: 502 after 1.2s: OpenAI closed the stream") {
		t.Fatalf("first failure: %v %q", ok, line)
	}
	for i := range 3 {
		if _, ok := failedCallLine(c, now.Add(time.Duration(i+1)*time.Second)); ok {
			t.Fatal("the same failure was logged again within the minute")
		}
	}
	other := c
	other.Status = 499
	if _, ok := failedCallLine(other, now.Add(time.Second)); !ok {
		t.Fatal("another failure was held with the first")
	}
	line, ok = failedCallLine(c, now.Add(time.Minute+time.Second))
	if !ok || !strings.Contains(line, "and 3 times more like it") {
		t.Fatalf("after the minute: %v %q", ok, line)
	}
	if _, ok := failedCallLine(Call{Status: 200, Model: "x"}, now); ok {
		t.Fatal("a call that didn't fail was logged")
	}
}
