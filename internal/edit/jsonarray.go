package edit

import (
	"bytes"
)

// A JSON/JSONC file whose top level is an array of objects (VS Code's
// chatLanguageModels.json, a list of model provider groups): one element is
// found by the string members it has (where), and read, put in place or
// taken out with the rest of the file — comments, trailing commas and the
// other elements — as it was.

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// nextToken is the offset of the first byte at or after i in raw that is
// neither white space nor in a comment: between two tokens, where a
// trailing comma jsonc blanks would be.
func nextToken(raw []byte, i int) int {
	for i < len(raw) {
		switch {
		case isSpace(raw[i]):
			i++
		case bytes.HasPrefix(raw[i:], []byte("//")):
			if n := bytes.IndexByte(raw[i:], '\n'); n >= 0 {
				i += n + 1
			} else {
				return len(raw)
			}
		case bytes.HasPrefix(raw[i:], []byte("/*")):
			if n := bytes.Index(raw[i+2:], []byte("*/")); n >= 0 {
				i += n + 4
			} else {
				return len(raw)
			}
		default:
			return i
		}
	}
	return i
}
