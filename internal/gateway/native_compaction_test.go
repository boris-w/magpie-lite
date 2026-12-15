package gateway

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// beforeSealedCompactions is sealedCompactions as it was before #8033:
// gjson's Array of the input, each item's type and encrypted_content got.
func beforeSealedCompactions(body []byte) []string {
	if !bodyHas(body, `"compaction`) {
		return nil
	}
	var out []string
	for _, it := range getIn(body, "input").Array() {
		if !slices.Contains(compactionKinds, it.Get("type").Str) {
			continue
		}
		if enc := it.Get("encrypted_content").Str; enc != "" && !strings.HasPrefix(enc, magpieCompaction) {
			out = append(out, enc)
		}
	}
	return out
}

// sealedCompactionBodies are bodies sealedCompactions must read as gjson
// did; %u is a \u escape.
var sealedCompactionBodies = []string{
	`{"input":[{"type":"compaction","encrypted_content":"gAAA1"}]}`,
	`{"model":"m","input":[{"type":"message","content":"compaction"},{"type":"compaction_summary","encrypted_content":"gAAA2"},{"type":"compaction","encrypted_content":"magpie1:text"},{"type":"compaction","encrypted_content":""}]}`,
	`{"input":[{"encrypted_content":"before type","type":"compaction"},{"type":"compaction","encrypted_content":1},{"type":"compaction"}]}`,
	`{"input":[{"type":"c%u006fmpaction","encrypted_content":"esc"},{"type":"compaction_trigger"}]}`,
	`{"input":[{"t%u0079pe":"compaction","encrypted%u005fcontent":"esc key"}],"x":"compaction"}`,
	`{"input":[{"type":"compaction","encrypted_content":"a\"b\\c%u00e9%ud83d%ude00"}]}`,
	`{"input":[{"type":"compaction","encrypted_content":"lone %ud800 surrogate"}]}`,
	"{\"input\":[{\"type\":\"compaction\",\"encrypted_content\":\"raw \xff\xfe bytes\"}]}",
	"{\"input\":[{\"type\":\"compaction\",\"encrypted_content\":\"raw \xff and %u0041\"}]}",
	`{"input":[{"type":"message","type":"compaction","encrypted_content":"second type"}]}`,
	`{"input":[{"type":"compaction","type":"message","encrypted_content":"first type"}]}`,
	`{"input":[{"type":"compaction","encrypted_content":"one","encrypted_content":"two"}]}`,
	`{"input":[{"type":"compaction","encrypted_content":"first input"}],"input":[{"type":"compaction","encrypted_content":"second input"}]}`,
	`{"inp%u0075t":[{"type":"compaction","encrypted_content":"escaped input"}]}`,
	`{"input":{"type":"compaction","encrypted_content":"input an object"}}`,
	`{"input":"compaction"}`,
	`{"input":null,"x":"compaction"}`,
	`{"input":[],"x":"compaction"}`,
	`{"input":["compaction",1,null,true,[{"type":"compaction","encrypted_content":"nested list"}],{"content":[{"type":"compaction","encrypted_content":"in content"}]}]}`,
	`{"input":[{"type":["compaction"],"encrypted_content":"type a list"},{"type":"compaction","encrypted_content":{"a":"b"}}]}`,
	`{"tools":[{"type":"compaction","encrypted_content":"not input"}]}`,
	`[{"input":[{"type":"compaction","encrypted_content":"top list"}]}]`,
	`null`,
	`"compaction"`,
	``,
	`{"input":[{"type":"compaction","encrypted_content":"gAAA1"}]`,
	`{"input":[{"type":"compaction","encrypted_content":"gAAA1"}]} trailing`,
	`{"input":[{"type":"compaction","encrypted_content":"gAAA1",}]}`,
	" \n{ \"input\" : [ { \"type\" : \"compaction\" , \"encrypted_content\" : \"spaced\" } ] }\n",
}

// sealedCompactions reads a body as gjson did, a truncated one at every
// length too (#8033).
func TestSealedCompactionsSameAsBefore(t *testing.T) {
	long := `{"model":"gpt-6","input":[` + strings.Repeat(`{"type":"message","role":"user","content":[{"type":"input_image","image_url":"data:image/png;base64,`+strings.Repeat("A", 4096)+`"}]},`, 12) +
		`{"type":"compaction","encrypted_content":"gAAA-long"},{"type":"compaction_summary","encrypted_content":"magpie1:x"}],"stream":true}`
	bodies := []string{long, long[:len(long)-1], strings.Replace(long, `"stream"`, `"input":[],"stream"`, 1)}
	for _, b := range sealedCompactionBodies {
		bodies = append(bodies, strings.ReplaceAll(b, "%u", `\u`))
	}
	for _, b := range bodies {
		for n := 0; n <= len(b); n++ {
			if n < len(b) && len(b) > 1024 && n%97 != 0 {
				continue
			}
			body := []byte(b[:n])
			if got, want := sealedCompactions(body), beforeSealedCompactions(body); !slices.Equal(got, want) {
				t.Fatalf("%.300q (%d bytes): %q, before %q", body, len(body), got, want)
			}
		}
	}
	for _, c := range []struct {
		body string
		want []string
	}{
		{long, []string{"gAAA-long"}},
		{sealedCompactionBodies[1], []string{"gAAA2"}},
		{sealedCompactionBodies[3], []string{"esc"}},
		{sealedCompactionBodies[4], []string{"esc key"}},
		{sealedCompactionBodies[10], []string{"first type"}},
		{sealedCompactionBodies[12], []string{"first input"}},
		{sealedCompactionBodies[14], []string{"input an object"}},
	} {
		if got := sealedCompactions([]byte(strings.ReplaceAll(c.body, "%u", `\u`))); !slices.Equal(got, c.want) {
			t.Errorf("%q: %q, want %q", c.body, got, c.want)
		}
	}
}

// BenchmarkSealedCompactionsLarge is a ~21MB Codex turn of 35 screenshots
// and a sealed compaction, its validity known (held) or not (cold). (From
// Alchemilla1's #8033 branch.)
func BenchmarkSealedCompactionsLarge(b *testing.B) {
	var sb strings.Builder
	sb.WriteString(`{"model":"gpt-6.2-sol","stream":true,"input":[`)
	chunk := strings.Repeat("A", 600*1024)
	for i := range 35 {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(`{"type":"message","role":"user","content":[{"type":"input_image","image_url":"data:image/png;base64,`)
		sb.WriteString(chunk)
		sb.WriteString(`"}]}`)
	}
	sb.WriteString(`,{"type":"compaction","encrypted_content":"gAAAAB-sealed"}]}`)
	body := []byte(sb.String())
	for _, f := range []struct {
		name string
		f    func([]byte) []string
	}{{"now", sealedCompactions}, {"before", beforeSealedCompactions}} {
		b.Run("cold/"+f.name, func(b *testing.B) {
			b.SetBytes(int64(len(body)))
			b.ReportAllocs()
			for range b.N {
				validMemo.Lock()
				validMemo.sums = [len(validMemo.sums)]validEntry{}
				validMemo.Unlock()
				if got := f.f(body); len(got) != 1 {
					b.Fatalf("got %d seals", len(got))
				}
			}
		})
		b.Run("held/"+f.name, func(b *testing.B) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			holdBody(ctx, body)
			_, _ = longBody(body)
			b.SetBytes(int64(len(body)))
			b.ReportAllocs()
			for range b.N {
				if got := f.f(body); len(got) != 1 {
					b.Fatalf("got %d seals", len(got))
				}
			}
		})
	}
}
