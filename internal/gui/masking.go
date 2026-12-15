package gui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/yetone/magpie/internal/masking"
	"github.com/yetone/magpie/internal/settings"
)

// previewMax is how much text the preview masks.
const previewMax = 64 << 10

func maskingRoutes(mux *http.ServeMux) {
	// Settings › Privacy's Import of every masking setting (masking.Set),
	// as another magpie's Copy wrote it: in place of this one's, the rest
	// of the settings kept, all of it or none (eachg0 on X)
	mux.HandleFunc("POST /api/masking/import", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if err := masking.Import([]byte(in.Text)); err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, settingsState())
	})
	// Settings › Privacy's Export › Save as a file (JenrySun on X): Masked
	// words or Never mask as saved, a word a line, as Import… takes them
	// back, written to Downloads beside any earlier one
	mux.HandleFunc("POST /api/masking/words/export", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			List string `json:"list"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		path, n, err := saveMaskWords(in.List, downloads())
		if err != nil {
			fail(rw, err)
			return
		}
		writeJSON(rw, map[string]any{"path": tilde(path), "n": n})
	})
	mux.HandleFunc("POST /api/masking/preview", func(rw http.ResponseWriter, r *http.Request) {
		var in struct {
			Text string `json:"text"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4*previewMax)).Decode(&in); err != nil {
			fail(rw, err)
			return
		}
		if len(in.Text) > previewMax {
			in.Text = strings.ToValidUTF8(in.Text[:previewMax], "")
		}
		text, hits, off := masking.Preview(in.Text)
		type hit struct {
			Kind        string `json:"kind"`
			By          string `json:"by"`
			Action      string `json:"action,omitempty"`
			Placeholder string `json:"placeholder"`
			Head        string `json:"head,omitempty"`
			Len         int    `json:"len"`
		}
		out := []hit{}
		for _, h := range hits {
			out = append(out, hit{h.Kind, h.By, h.Action, h.Placeholder, h.Head, h.Len})
		}
		writeJSON(rw, map[string]any{"text": text, "hits": out, "off": off})
	})
}

// maskWordFiles names the word lists Export saves, by the page's key.
var maskWordFiles = map[string]string{"words": "magpie-masked-words", "allow": "magpie-never-mask"}

// saveMaskWords writes the saved list (Masked words or Never mask) into
// dir, a word a line, and says where and how many. A settings file that
// can't be read is an error, never an empty file.
func saveMaskWords(list, dir string) (string, int, error) {
	stem, ok := maskWordFiles[list]
	if !ok {
		return "", 0, fmt.Errorf("no word list %q", list)
	}
	s, err := settings.LoadChecked()
	if err != nil {
		return "", 0, err
	}
	words := s.RedactWords
	if list == "allow" {
		words = s.RedactAllow
	}
	if len(words) == 0 {
		return "", 0, errors.New("the list has no words")
	}
	var b strings.Builder
	for _, w := range words {
		b.WriteString(w)
		b.WriteByte('\n')
	}
	path, err := saveDownload(dir, stem, ".txt", strings.NewReader(b.String()))
	return path, len(words), err
}
