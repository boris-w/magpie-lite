package gateway

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/tidwall/gjson"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

// geminiPCM is speech as Gemini's TTS gives it: 16-bit PCM, bytes no text
// has.
var geminiPCM = bytes.Repeat([]byte{0x01, 0xff, 0x7f, 0x80, '{', '}'}, 400)

// geminiSpoken is a generateContent answer of a TTS model, in Google's
// shape: the PCM as base64 inlineData, audio tokens counted.
var geminiSpoken = `{"candidates":[{"content":{"parts":[{"inlineData":{"mimeType":"audio/L16;codec=pcm;rate=24000","data":"` +
	base64.StdEncoding.EncodeToString(geminiPCM) + `"}}],"role":"model"},"finishReason":"STOP","index":0}],` +
	`"usageMetadata":{"promptTokenCount":9,"candidatesTokenCount":87,"totalTokenCount":96,"promptTokensDetails":[{"modality":"TEXT","tokenCount":9}],"candidatesTokensDetails":[{"modality":"AUDIO","tokenCount":87}]},"modelVersion":"gemini-2.5-flash-preview-tts","responseId":"Q2t0aZ7bA4nV"}`

// wavOf is the PCM a WAV holds and its rate, or fails the test when b
// isn't a 16-bit mono PCM WAV.
func wavOf(t *testing.T, b []byte) ([]byte, int) {
	t.Helper()
	if len(b) < 44 || string(b[:4]) != "RIFF" || string(b[8:16]) != "WAVEfmt " || string(b[36:40]) != "data" {
		t.Fatalf("not a WAV: %q", b[:min(len(b), 48)])
	}
	le := binary.LittleEndian
	if le.Uint16(b[20:]) != 1 || le.Uint16(b[22:]) != 1 || le.Uint16(b[34:]) != 16 || int(le.Uint32(b[4:])) != len(b)-8 || int(le.Uint32(b[40:])) != len(b)-44 {
		t.Fatalf("WAV header %v", b[:44])
	}
	return b[44:], int(le.Uint32(b[24:]))
}

// The Gemini API provider (AI Studio) is asked on its own generateContent
// beside its OpenAI-compatible base, with its key in x-goog-api-key, and
// the input and instructions go out masked when secrets are kept. A
// relay's Gemini TTS model, behind an OpenAI-style API of its own, still
// goes to its /audio/speech as sent.
func TestGeminiSpeechOnAIStudio(t *testing.T) {
	fresh(t)
	if err := settings.Save(settings.Settings{Redact: true}); err != nil {
		t.Fatal(err)
	}
	if err := provider.Save(provider.Provider{ID: "gg", Name: "Google", Chat: provider.AIStudioChat, Key: "AIzaSy-test", Models: []string{"gemini-2.5-pro-preview-tts"}}); err != nil {
		t.Fatal(err)
	}
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Chat: "https://relay.example/v1", Gemini: "https://relay.example/v1beta", Key: "rk", Models: []string{"gemini-2.5-flash-preview-tts"}}); err != nil {
		t.Fatal(err)
	}
	type asked struct {
		url, key, auth string
		body           []byte
	}
	var mu sync.Mutex
	var seen []asked
	s := New()
	s.client = &http.Client{Transport: countTransport(func(r *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen = append(seen, asked{r.URL.String(), r.Header.Get("x-goog-api-key"), r.Header.Get("Authorization"), b})
		mu.Unlock()
		switch {
		case r.URL.Host == "generativelanguage.googleapis.com" && strings.HasSuffix(r.URL.Path, ":generateContent"):
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"application/json; charset=UTF-8"}}, Body: io.NopCloser(strings.NewReader(geminiSpoken))}, nil
		case r.URL.Host == "relay.example" && r.URL.Path == "/v1/audio/speech":
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"audio/mpeg"}}, Body: io.NopCloser(bytes.NewReader(mp3))}, nil
		}
		return nil, fmt.Errorf("unexpected request to %s", r.URL)
	})}
	secret := "sk-ant-api03-" + strings.Repeat("Ab3x", 20)
	body, _ := json.Marshal(map[string]any{"model": "gg/gemini-2.5-pro-preview-tts", "input": "Read this: " + secret, "instructions": "Say slowly", "voice": "Charon", "response_format": "wav"})
	code, h, got := postSpeech(t, s, "/v1/audio/speech", string(body))
	if code != 200 || h.Get("Content-Type") != "audio/wav" {
		t.Fatalf("%d %q %s", code, h.Get("Content-Type"), got)
	}
	if pcm, _ := wavOf(t, got); !bytes.Equal(pcm, geminiPCM) {
		t.Fatalf("WAV holds %d bytes", len(pcm))
	}
	mu.Lock()
	a := seen[len(seen)-1]
	mu.Unlock()
	if a.url != "https://generativelanguage.googleapis.com/v1beta/models/gemini-2.5-pro-preview-tts:generateContent" || a.key != "AIzaSy-test" || a.auth != "" {
		t.Fatalf("asked %s, key %q, auth %q", a.url, a.key, a.auth)
	}
	text := gjson.GetBytes(a.body, "contents.0.parts.0.text").String()
	if bytes.Contains(a.body, []byte(secret)) || !strings.HasPrefix(text, "Say slowly: Read this: ") || gjson.GetBytes(a.body, "generationConfig.speechConfig.voiceConfig.prebuiltVoiceConfig.voiceName").String() != "Charon" {
		t.Fatalf("Google was sent %s", a.body)
	}
	code, h, got = postSpeech(t, s, "/v1/audio/speech", `{"model":"relay/gemini-2.5-flash-preview-tts","input":"hi","voice":"coral"}`)
	if code != 200 || h.Get("Content-Type") != "audio/mpeg" || !bytes.Equal(got, mp3) {
		t.Fatalf("relay: %d %q", code, h.Get("Content-Type"))
	}
	mu.Lock()
	a = seen[len(seen)-1]
	mu.Unlock()
	if a.url != "https://relay.example/v1/audio/speech" || gjson.GetBytes(a.body, "voice").String() != "coral" {
		t.Fatalf("relay asked %s with %s", a.url, a.body)
	}
}
