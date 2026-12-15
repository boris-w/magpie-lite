package provider

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/yetone/magpie/internal/lazyre"
)

// A ChatGPT account's requests are made the way Codex CLI makes them, as
// Alma's Codex plugin does: the backend serves Codex's clients, and gates
// its newest models on a User-Agent that names one — without it
// /codex/responses answers 404 "Model not found" for a model its own
// /codex/models lists.

// InstructionsAfterInput says model is one OpenAI reads a request's
// top-level instructions for after its input, not before it: GPT-6.2 and
// later ("Starting with GPT-6.2, models append top-level instructions
// after input and bill those tokens at the uncached input rate",
// developers.openai.com/api/docs/guides/prompt-caching). Sent so, they
// end the prompt the cache keeps, and from the second turn on what is
// cached ends where the last turn's input did: on a ChatGPT account
// gpt-6.2-sol had 1,920 of 8,271 input tokens cached on a third turn with
// Codex's instructions on top, 6,016 with them first in the input
// (gpt-6-sol cached 5,632 of 6,843 with them on top). Such a model is
// sent its instructions as a developer message first in the input, which
// is where Codex puts its own on every model.
func InstructionsAfterInput(model string) bool {
	if i := strings.LastIndexByte(model, '/'); i >= 0 {
		model = model[i+1:]
	}
	g := gptVersionRE.FindStringSubmatch(strings.ToLower(model))
	if g == nil {
		return false
	}
	major, _ := strconv.Atoi(g[1])
	minor, _ := strconv.Atoi(g[2]) // "" (gpt-7) is 0
	return major > 6 || major == 6 && minor >= 2
}

var gptVersionRE = lazyre.New(`^gpt-(\d+)(?:\.(\d+))?(?:$|-)`)

// DeveloperMessage is text as a Responses developer message, as Codex
// sends its base instructions in the input.
func DeveloperMessage(text string) map[string]any {
	return map[string]any{"type": "message", "role": "developer",
		"content": []any{map[string]any{"type": "input_text", "text": text}}}
}

// BoundCallID is a call's id as the ChatGPT backend takes one: as it is
// when it fits its 64 characters, else the sha256 of it (trimmed, as calls
// and their outputs are paired), 64 hex characters. Foreign providers can
// join two ids into one longer than that (#732, congee949: 86 and 87); the
// same id gives the same hash on every request, so a call and its output
// stay paired, and two ids that differ are never cut down alike.
func BoundCallID(id string) string {
	if len(id) <= 64 {
		return id
	}
	sum := sha256.Sum256([]byte(strings.TrimSpace(id)))
	return hex.EncodeToString(sum[:])
}
