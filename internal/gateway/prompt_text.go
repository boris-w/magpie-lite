package gateway

// The text behind the context window card (masaka on Discord): click a
// part of the prompt, and see what the request sent there — the agent's
// system prompt, each tool's definition, an instruction file, a turn.
//
// The routing history keeps a prompt's sizes and names only. The text is
// read again from the request's body, which the trace holds for the last
// few requests: in memory only, never written to disk or sent anywhere,
// and masked (redacted), the same body the Recent calls keep: the
// request as the agent sent it, before a try's own changes for its
// provider (a model's system prompt, a translation, a plugin's fetch).
// When magpie quits, or a request is older than the last promptBodies,
// its text is gone.

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/yetone/magpie/internal/provider"
)

const (
	// promptBodies is how many requests' bodies the trace keeps for
	// their text
	promptBodies = 10
	// promptBodyMax is the largest body kept; a larger one's text isn't
	promptBodyMax = 32 << 20
	// promptBodiesMax is what the kept bodies take at most together, the
	// oldest going first
	promptBodiesMax = 64 << 20
)

// keptBody is a request's body, kept for its prompt's text.
type keptBody struct {
	id   int64
	from provider.Protocol
	// body is the whole body, as keptBodyOf gives it. The trace keeps it
	// as segs, its pieces in order, of n bytes together: the first ones
	// shared with a body kept before it (sharedSegs)
	body []byte
	segs [][]byte
	n    int
	// plain: body went unmasked, and is masked when its text is read
	plain bool
	// images are the kept pictures body names, held while it is kept
	// (leanImages)
	images []int64
}

// keepBody keeps a request's masked body for its prompt's text, dropping
// the oldest past promptBodies or promptBodiesMax.
func (t *trace) keepBody(id int64, from provider.Protocol, body []byte, plain bool) {
	// Show request content off: none is kept (request_text.go)
	if HidesRequestText() {
		t.dropBodies()
		return
	}
	// its pictures kept apart, so a conversation of pictures keeps its
	// text (leanImages)
	body, images := leanImages(body, true)
	if len(body) == 0 || len(body) > promptBodyMax {
		letGoImages(images)
		return
	}
	// what is kept is looked at outside the lock: its pieces are never
	// written, only let go of
	t.mu.Lock()
	kept := make([][][]byte, len(t.bodies))
	for i, b := range t.bodies {
		kept[i] = b.segs
	}
	t.mu.Unlock()
	segs := sharedSegs(body, kept)
	t.mu.Lock()
	defer t.mu.Unlock()
	t.bodies = append(t.bodies, keptBody{id: id, from: from, segs: segs, n: len(body), plain: plain, images: images})
	// counted whole, as each was kept before its pieces were shared: the
	// same bodies go, and what they take is at most this
	total := 0
	for _, b := range t.bodies {
		total += b.n
	}
	for len(t.bodies) > promptBodies || total > promptBodiesMax {
		total -= t.bodies[0].n
		// its pictures go with it, unless a body kept still names them
		letGoImages(t.bodies[0].images)
		t.bodies[0] = keptBody{}
		t.bodies = t.bodies[1:]
	}
}

// whole is b's body in one piece: its own, kept whole, or its pieces
// joined in a copy of its own.
func (b keptBody) whole() []byte {
	if len(b.segs) == 1 {
		return b.segs[0]
	}
	out := make([]byte, 0, b.n)
	for _, s := range b.segs {
		out = append(out, s...)
	}
	return out
}

const (
	// shareMin is the least a body shares with one kept before it for
	// the two to share it; a smaller body is kept whole
	shareMin = 32 << 10
	// shareSegs is the most pieces a body is kept in: one that would take
	// more is kept whole, and the bodies after it share its pieces
	shareSegs = 32
)

// sharedSegs is how body is kept beside the bodies kept before it, each
// given by its pieces: the part at its start that one of them has too
// (the most of any), as that one's pieces, and the rest in a copy of its
// own. A conversation's next request is the last one with a turn or two
// more, so ten of a long conversation kept ten copies of its history
// (a request of 2 MB took 20 MB): each now keeps only what it added. Kept
// whole when none shares at least shareMin and half of it, and half of
// the one shared with (a summarized conversation starts as the last one
// did, and would hold all of it for its first lines), or when it would
// take more than shareSegs pieces.
func sharedSegs(body []byte, kept [][][]byte) [][]byte {
	whole := [][]byte{body}
	if len(body) < shareMin {
		return whole
	}
	var best [][]byte
	bestN := 0
	// newest first: a conversation's last request is found before the
	// shorter ones it grew from, which then can't share more and aren't
	// compared, so a body is compared about once in all
	for i := len(kept) - 1; i >= 0; i-- {
		if segsLen(kept[i]) <= bestN {
			continue
		}
		if n := segsPrefix(kept[i], body); n > bestN {
			best, bestN = kept[i], n
		}
	}
	if bestN < shareMin || bestN < len(body)/2 || bestN < segsLen(best)/2 {
		return whole
	}
	var segs [][]byte
	for n, s := bestN, 0; n > 0; s++ {
		k := min(len(best[s]), n)
		segs = append(segs, best[s][:k:k])
		n -= k
	}
	if bestN < len(body) {
		segs = append(segs, bytes.Clone(body[bestN:]))
	}
	if len(segs) > shareSegs {
		return whole
	}
	return segs
}

func segsLen(segs [][]byte) (n int) {
	for _, s := range segs {
		n += len(s)
	}
	return n
}

// segsPrefix is how many bytes at b's start segs, joined, starts with.
func segsPrefix(segs [][]byte, b []byte) int {
	n := 0
	for _, s := range segs {
		m := commonPrefix(s, b[n:])
		n += m
		if m < len(s) {
			break
		}
	}
	return n
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// read is the piece with its JSON laid out to be read: indented, or a
// string's text when the JSON is a string.
func (pc PromptPiece) read() PromptPiece {
	if pc.img != nil {
		pc.Src = promptImageSrc(pc.img)
		pc.img = nil
	}
	if pc.raw == nil {
		return pc
	}
	raw := bytes.TrimSpace(pc.raw)
	pc.raw = nil
	var s string
	if json.Unmarshal(raw, &s) == nil {
		// a call's arguments sent as a JSON string, as chat completions
		// does: what the string holds, laid out when it is JSON too
		var out bytes.Buffer
		if json.Indent(&out, []byte(s), "", "  ") == nil {
			pc.Text = out.String()
		} else {
			pc.Text = s
		}
		return pc
	}
	var out bytes.Buffer
	if json.Indent(&out, raw, "", "  ") == nil {
		pc.Text = out.String()
	} else {
		pc.Text = string(raw)
	}
	return pc
}

// promptImageSrc is an image's source as a data: URL the GUI can draw: an
// Anthropic source ({type: base64, media_type, data}), an image_url (a
// string, or {url}) or Gemini's inlineData ({mimeType, data}). "" for an
// image that is a link, a file id, or anything but base64 PNG, JPEG, GIF
// or WebP: the GUI never fetches a picture from elsewhere, and an SVG
// could carry script.
func promptImageSrc(raw []byte) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return dataImage(s)
	}
	var src struct {
		URL       string `json:"url"`
		MediaType string `json:"media_type"`
		MimeType  string `json:"mimeType"`
		Data      string `json:"data"`
	}
	if json.Unmarshal(raw, &src) != nil {
		return ""
	}
	if src.URL != "" {
		return dataImage(src.URL)
	}
	mt := src.MediaType
	if mt == "" {
		mt = src.MimeType
	}
	return dataImage("data:" + mt + ";base64," + src.Data)
}

// dataImage is u when it is a base64 data: URL of a picture the GUI
// draws, else "".
func dataImage(u string) string {
	head, data, ok := strings.Cut(u, ",")
	if !ok || data == "" {
		return ""
	}
	switch strings.ToLower(head) {
	case "data:image/png;base64", "data:image/jpeg;base64", "data:image/jpg;base64",
		"data:image/gif;base64", "data:image/webp;base64":
	default:
		return ""
	}
	if ref, isRef := strings.CutPrefix(data, imageRef); isRef {
		// a picture a lean body kept apart (leanImages), written
		// straight into the URL
		var written bool
		if u, written, ok = keptImageURL(head+",", ref); !ok {
			return ""
		}
		if written {
			return u
		}
		data = u[len(head)+1:]
	}
	for i := 0; i < len(data); i++ {
		c := data[i]
		if !('A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '+' || c == '/' || c == '=') {
			return ""
		}
	}
	return u
}
