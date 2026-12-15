package gateway

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// codexAudio rewrites only Chat's shape, in a message and a tool's output,
// and leaves a body without one as it came.
func TestCodexAudioShape(t *testing.T) {
	plain := []byte(`{"model":"m","input":[{"role":"user","content":[{"type":"input_text","text":"<b>"}]}]}`)
	if got := codexAudio(plain); string(got) != string(plain) {
		t.Errorf("rewrote %s", got)
	}
	codexs := []byte(`{"input":[{"role":"user","content":[{"type":"input_audio","audio_url":"data:audio/mp3;base64,AA"},{"type":"input_audio","file_id":"file_1"}]}]}`)
	if got := codexAudio(codexs); string(got) != string(codexs) {
		t.Errorf("rewrote Codex's own shape: %s", got)
	}
	got := string(codexAudio([]byte(`{"input":[{"role":"user","content":[{"type":"input_audio","input_audio":{"data":"AA","format":"mp3"}}]},{"type":"function_call_output","call_id":"c","output":[{"type":"input_audio","input_audio":{"data":"data:audio/flac;base64,BB"}}]}]}`)))
	for _, want := range []string{`"audio_url":"data:audio/mp3;base64,AA"`, `"audio_url":"data:audio/flac;base64,BB"`} {
		if !strings.Contains(got, want) {
			t.Errorf("%s lacks %s", got, want)
		}
	}
	if strings.Contains(got, `"input_audio":{`) {
		t.Errorf("Chat's shape kept: %s", got)
	}
}

// gpt666666 on X: Codex sends a recording to a model its catalog says
// hears, in its own shape (input_audio with a data: URL in audio_url), in a
// message or a tool's output. Read as the recording it is, it reaches a
// model of another vendor (Gemini, a plugin's) that hears it; before, the
// Responses reader had no case for it and the recording was dropped. A
// file_id alone is OpenAI's, which no other vendor reads, and is left out.
func TestCodexAudioRead(t *testing.T) {
	r, err := parseResponses([]byte(`{"model":"m","input":[
		{"role":"user","content":[{"type":"input_text","text":"What do you hear?"},{"type":"input_audio","audio_url":"data:audio/wav;base64,UklGRiQAAABXQVZF"},{"type":"input_audio","file_id":"file_1"},{"type":"input_audio","input_audio":{"data":"AA","format":"mp3"}}]},
		{"type":"function_call","call_id":"c","name":"record","arguments":"{}"},
		{"type":"function_call_output","call_id":"c","output":[{"type":"input_audio","audio_url":"data:audio/flac;base64,BB"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	var heard []string
	for _, m := range r.Messages {
		for _, p := range m.Parts {
			if p.Kind == File {
				heard = append(heard, p.MediaType+" "+p.Data)
			}
			for _, a := range p.Audio {
				heard = append(heard, "tool "+a.MediaType+" "+a.Data)
			}
		}
	}
	want := []string{"audio/wav UklGRiQAAABXQVZF", "audio/mp3 AA", "tool audio/flac BB"}
	if !slices.Equal(heard, want) {
		t.Errorf("read %q, want %q", heard, want)
	}
	// the reader of a request's facts reads it as the whole reader does
	if fs := responsesFactParts(json.RawMessage(`[{"type":"input_text","text":"hi"},{"type":"input_audio","audio_url":"data:audio/wav;base64,UklG"}]`)); len(fs) != 2 || fs[1].Kind != File || fs[1].MediaType != "audio/wav" {
		t.Errorf("facts: %+v", fs)
	}
}
