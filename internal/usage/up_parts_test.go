package usage

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unsafe"
)

// A row keeps what its bytes up were made of (Record.UpParts) in 255ths
// of them, packed and read back, so each part is within a 255th of the
// request; a row that kept none reads back none, and keeping it made no
// row larger. usage.jsonl has the parts as they were.
func TestRowUpPartsKept(t *testing.T) {
	at := time.Date(2026, 11, 14, 12, 0, 0, 0, time.UTC)
	parts := UpParts{System: 120_000, Tools: 40_000, Images: 1_000}
	c := &rowChunk{}
	c.add(Row{Record: Record{Time: at, UpBytes: 1_000_000, UpParts: &parts, Tries: 3, Status: 529}}, "", 0, false)
	c.add(Row{Record: Record{Time: at, UpBytes: 1_000_000}}, "", 1, false)
	c.add(Row{Record: Record{Time: at, UpParts: &parts}}, "", 2, false) // nothing went up: no parts to be shares of
	for i, c := range []*rowChunk{c, c.pack().unpack()} {
		a, old, none := c.row(0), c.row(1), c.row(2)
		u := a.UpParts
		if u == nil {
			t.Fatalf("%d: the parts weren't kept", i)
		}
		for _, p := range [][2]int{{u.System, parts.System}, {u.Tools, parts.Tools}, {u.Images, parts.Images}} {
			if d := p[0] - p[1]; d < -1_000_000/255 || d > 1_000_000/255 {
				t.Fatalf("%d: read back %+v, was %+v", i, *u, parts)
			}
		}
		if a.Tries != 3 || a.Status != 529 {
			t.Fatalf("%d: beside them, %d tries and status %d", i, a.Tries, a.Status)
		}
		if old.UpParts != nil || none.UpParts != nil {
			t.Fatalf("%d: a row without parts reads back %+v, %+v", i, old.UpParts, none.UpParts)
		}
	}
	if n := unsafe.Sizeof(packedRow{}); n != 152 {
		t.Fatalf("a packed row is %d bytes, was 152", n)
	}
	line, _ := json.Marshal(Record{Time: at, UpBytes: 9, UpParts: &UpParts{System: 4}})
	var back Record
	if err := json.Unmarshal(line, &back); err != nil || back.UpParts == nil || back.UpParts.System != 4 || !strings.Contains(string(line), `"up_parts":{"system":4}`) {
		t.Fatalf("usage.jsonl's line %s read back %+v (%v)", line, back.UpParts, err)
	}
	if line, _ := json.Marshal(Record{Time: at, UpBytes: 9}); strings.Contains(string(line), "up_parts") {
		t.Fatalf("a row with no parts says some: %s", line)
	}
}
