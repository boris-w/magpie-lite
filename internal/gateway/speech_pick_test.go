package gateway

import (
	"testing"

	"github.com/yetone/magpie/internal/settings"
)

// Settings › Models › Speech (Hank on Discord): the speech-to-text and
// text-to-speech models picked there serve every route that names none,
// as Images' pick does for images.

func pickSpeech(t *testing.T, stt, tts string) {
	t.Helper()
	st := settings.Load()
	st.SpeechToText, st.TextToSpeech = stt, tts
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
}
