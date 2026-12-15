package pii

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/redact"
)

// alices are where each "Alice" in t is, as the stand-in finds them.
func alices(t string) []redact.Found {
	var out []redact.Found
	for i := 0; ; {
		j := strings.Index(t[i:], "Alice")
		if j < 0 {
			return out
		}
		out = append(out, person(i+j, i+j+5))
		i += j + 5
	}
}

// Spans from overlapping pieces: one found twice is one, one cut by a
// piece's end and whole in the next is the whole, labels kept apart where
// spans only touch, and of one label joined, as sure as the surer.
func TestMergeAcrossPieces(t *testing.T) {
	email := func(s, e int) redact.Found { return redact.Found{Start: s, End: e, Label: "private_email"} }
	sure := email(209, 222)
	sure.Score = .99
	got := merge([]redact.Found{
		person(100, 105), person(10, 15), person(100, 105), // twice, from two pieces
		person(200, 205), person(200, 211), // cut by a piece's end, whole in the next
		sure,                              // runs into the name: one, the longer's label
		person(300, 305), email(305, 310), // touching, two labels
		person(400, 405), person(405, 410), // touching, one label
	})
	joined := email(200, 222)
	joined.Score = sure.Score
	want := []redact.Found{person(10, 15), person(100, 105), joined, person(300, 305), email(305, 310), person(400, 410)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("merge =\n%v\nwant\n%v", got, want)
	}
}

// prose is about n bytes of lines of varied length, as a system prompt's
// are, each its own.
func prose(n int) string {
	words := []string{"the", "agent", "reads", "files", "before", "it", "edits", "them,", "and", "runs", "tests", "on", "mote", "when", "Alice", "asks."}
	var b strings.Builder
	x := uint32(7)
	for line := 0; b.Len() < n; line++ {
		fmt.Fprintf(&b, "%d.", line)
		x = x*1664525 + 1013904223
		for w := range 4 + x>>27 {
			x = x*1664525 + 1013904223
			b.WriteString(" " + words[(x>>20+uint32(w))%uint32(len(words))])
		}
		b.WriteString("\n")
	}
	return b.String()
}

// wangwu25685333 on X (10-29): every fresh session of an agent sends its
// system prompt again, a line of it changed (a date, a memory, a file in
// its workspace), and the model reads again only the pieces around that
// line, not every piece after it.
func TestEditedTextReadsItsPiecesAgainOnly(t *testing.T) {
	text := prose(40 << 10)
	for at := 500; at < 20000; at += 1499 {
		for _, ins := range []string{"x", "Conversation started: Thursday, October 29", "memory: the user likes tea\n", strings.Repeat("y ", 300)} {
			at := strings.IndexByte(text[at:], '\n') + at + 1
			edited := text[:at] + ins + text[at:]
			r := newReader(t, guardChunk)
			if _, err := r.find(context.Background(), []string{text}); err != nil {
				t.Fatal(err)
			}
			r.asked = nil
			got, err := r.find(context.Background(), []string{edited})
			if err != nil {
				t.Fatal(err)
			}
			want := alices(edited)
			for i := range got[0] {
				if i < len(want) && (got[0][i].Start != want[i].Start || got[0][i].End != want[i].End) {
					t.Fatalf("edit at %d: span %d %v, want %v", at, i, got[0][i], want[i])
				}
			}
			if len(got[0]) != len(want) {
				t.Fatalf("edit at %d: found %d, want %d", at, len(got[0]), len(want))
			}
			read, _ := r.bytes()
			if read > 3*guardChunk {
				t.Fatalf("%q at %d of %d bytes: %d bytes read again, want at most 3 pieces' (%d)", ins, at, len(text), read, 3*guardChunk)
			}
		}
	}
}

// wangwu25685333 on X (10-29): an address on 400 lines alike was found by
// the model on every line, sure (0.90) on some and unsure (0.50) on most,
// so masking left most as they were. A value found sure once in a text is
// sure wherever it is found again there, in one piece or many; one never
// found sure stays unsure, and a short one (a house number) isn't looked
// for.
func TestValueFoundSureOnceIsSureThroughoutItsText(t *testing.T) {
	addr, other, short := "1600 Amphitheatre Parkway", "Elm Street 42", "1600"
	r := newReader(t, guardChunk)
	r.classify = func(texts []string) ([][]redact.Found, error) {
		out := make([][]redact.Found, len(texts))
		for i, s := range texts {
			for v, score := range map[string]float64{addr: .5, other: .5, short: .5} {
				for at := 0; ; {
					j := strings.Index(s[at:], v)
					if j < 0 {
						break
					}
					f := redact.Found{Start: at + j, End: at + j + len(v), Label: "private_address", Score: score}
					if v == addr && at == 0 && strings.HasPrefix(s, "sure ") || v == short && at == 0 {
						f.Score = .9 // the model's first in each read
					}
					if v != short || f.Score == .9 {
						out[i] = append(out[i], f)
					}
					at += j + len(v)
				}
			}
		}
		return out, nil
	}
	line := "Please ship it to " + addr + ", or to " + other + " by Friday. Room 1600.\n"
	for _, text := range []string{"sure " + strings.Repeat(line, 3), "sure " + strings.Repeat(line, 400)} {
		got, err := r.find(context.Background(), []string{text})
		if err != nil {
			t.Fatal(err)
		}
		n := map[string]int{}
		for _, f := range got[0] {
			v := text[f.Start:f.End]
			if v == addr && f.Score != .9 || v == other && f.Score != .5 {
				t.Fatalf("%d bytes: %q at %d scored %.2f", len(text), v, f.Start, f.Score)
			}
			n[v]++
		}
		lines := strings.Count(text, "\n")
		if n[addr] != lines || n[other] != lines || n[short] > len(cut(text, guardChunk)) {
			t.Fatalf("%d bytes, %d lines: found %v", len(text), lines, n)
		}
	}
}
