package gateway

import (
	"crypto/sha256"
)

// A client may send its conversation back with the images and files of
// earlier messages taken out (#1382): Hana's pre-step hook replaces each
// image before the last reply with a line of text, in the tool result or
// user message that held it, so pi-ai's Chat Completions body no longer
// has the user message of the tool results' images ("Attached image(s)
// from tool result:" and the images) and each result's text has the line
// added to its end. The run that had the conversation was given the
// images, and its Claude Code still holds them: told the conversation
// anew, it would write all of it to the prompt cache again, at each step
// after one that read an image. lostMedia tells this rewrite from any
// other by its shape, not the client's words for it.
//
// A client may also send the images back in a later request, and take
// them out again in the next (Yqihotaru on X): its history keeps them,
// and only some of its requests take them out. mediaMoved tells either
// way apart from any other change, in any turn of the conversation.

// heardPart is a wordPart as a run keeps it: the hash and length of its
// words. words is set only on the conversation compared with what a run
// kept, which is a request's own. tail is a tool result's last words, as
// a run keeps them too: a request that sent the images back has a
// result's words without the text its client had added in their place,
// and the kept words are those with it (grown).
type heardPart struct {
	kind  Kind
	n     int
	sum   [sha256.Size]byte
	media int
	words string
	tail  string
}

// same says now's part is w.
func same(w, now heardPart) bool {
	return w.kind == now.kind && w.n == now.n && w.sum == now.sum
}
