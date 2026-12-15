package gateway

import (
	"encoding/json"
	"strings"
	"testing"
)

// Only the kinds of annotation OpenAI's schema wants a start and end
// index of are dropped without them: a file_citation or file_path names
// its place by a single index, as OpenAI's own file search writes it, and
// goes back to the ChatGPT backend as it came.
func TestCitationsWithOneIndexKept(t *testing.T) {
	for _, c := range []struct {
		note string
		drop bool
	}{
		{`{"type":"url_citation","url":"https://go.dev","title":"go.dev"}`, true},
		{`{"type":"url_citation","start_index":null,"end_index":3,"url":"https://go.dev","title":"go.dev"}`, true},
		{`{"type":"container_file_citation","container_id":"cntr_1","file_id":"cfile_1","filename":"a.csv"}`, true},
		{`{"type":"url_citation","start_index":0,"end_index":3,"url":"https://go.dev","title":"go.dev"}`, false},
		{`{"type":"file_citation","file_id":"file-1","filename":"notes.md","index":12}`, false},
		{`{"type":"file_path","file_id":"file-2","index":4}`, false},
	} {
		if got := annotationLacksOffsets(json.RawMessage(c.note)); got != c.drop {
			t.Errorf("%s: dropped %v, want %v", c.note, got, c.drop)
		}
	}
	body := `{"model":"gpt-6.1","input":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"See notes.md.","annotations":[` +
		`{"type":"file_citation","file_id":"file-1","filename":"notes.md","index":12},` +
		`{"type":"url_citation","url":"https://go.dev","title":"go.dev"}]}]}]}`
	got := string(withoutOffsetlessCitations([]byte(body)))
	if !strings.Contains(got, `"file_citation"`) || strings.Contains(got, `"url_citation"`) {
		t.Fatalf("the file citation went, or the offsetless url citation stayed:\n%s", got)
	}
	only := `{"model":"gpt-6.1","input":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"See notes.md.","annotations":[` +
		`{"type":"file_citation","file_id":"file-1","filename":"notes.md","index":12}]}]}]}`
	if got := string(withoutOffsetlessCitations([]byte(only))); got != only {
		t.Fatalf("a history whose citations all name their place was rewritten:\n%s", got)
	}
}
