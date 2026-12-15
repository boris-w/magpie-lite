package gateway

import (
	"bytes"
	"runtime"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// Reading a long Chat conversation for its sizes copies none of its tool
// results or answers: each was decoded into a string of its own only to
// be counted, about the conversation's size again on every request.
func TestChatPromptSizesCopyNoTexts(t *testing.T) {
	if raceOn {
		t.Skip("-race allocates for itself what this counts (2 MB, not 0.3, on CI)")
	}
	body := largeConversation(provider.Chat, "m", 75_000)
	promptOf(provider.Chat, body) // warm: the lazy regexps, the pools
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if promptOf(provider.Chat, body) == nil {
		t.Fatal("the conversation was not read")
	}
	runtime.ReadMemStats(&after)
	if got := after.TotalAlloc - before.TotalAlloc; got > uint64(len(body))*3/4 {
		t.Fatalf("%d KB allocated to read the sizes of a %d KB conversation", got>>10, len(body)>>10)
	}
}

func BenchmarkChatPromptSizes(b *testing.B) {
	body := largeConversation(provider.Chat, "m", 75_000)
	b.SetBytes(int64(len(body)))
	b.ReportAllocs()
	for b.Loop() {
		promptOf(provider.Chat, body)
	}
}

// Reading a long Responses conversation for its sizes copies none of its
// tools' outputs, answers or sealed reasoning.
func TestResponsesPromptSizesCopyNoTexts(t *testing.T) {
	if raceOn {
		t.Skip("-race allocates for itself what this counts (2 MB, not 0.3, on CI)")
	}
	body := sealedConversation()
	promptOf(provider.Responses, body)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if promptOf(provider.Responses, body) == nil {
		t.Fatal("the conversation was not read")
	}
	runtime.ReadMemStats(&after)
	if got := after.TotalAlloc - before.TotalAlloc; got > uint64(len(body))*3/4 {
		t.Fatalf("%d KB allocated to read the sizes of a %d KB conversation", got>>10, len(body)>>10)
	}
}

// sealedConversation is a long Codex conversation: before each call, a
// reasoning item sealed in ~6 KB of encrypted_content, as Codex sends one
// a step.
func sealedConversation() []byte {
	body := largeConversation(provider.Responses, "m", 75_000)
	sealed := []byte(`{"type":"reasoning","summary":[],"encrypted_content":"gAAAAAB` + strings.Repeat("aGVsbG8gd29ybGQ", 400) + `"},{"arguments":`)
	return bytes.ReplaceAll(body, []byte(`{"arguments":`), sealed)
}

func BenchmarkResponsesPromptSizes(b *testing.B) {
	body := sealedConversation()
	b.SetBytes(int64(len(body)))
	b.ReportAllocs()
	for b.Loop() {
		promptOf(provider.Responses, body)
	}
}
