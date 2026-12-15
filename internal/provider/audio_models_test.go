package provider

import (
	"slices"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/settings"
)

func TestAudioModelsKeepManualAliasesAndPresetKinds(t *testing.T) {
	azureHome(t)
	if err := settings.Save(settings.Settings{ModelIDs: map[string]string{
		"manual/voice": "tts-1", "manual/dictation": "whisper-1", "manual/chat-tts": "gpt-5.5",
	}}); err != nil {
		t.Fatal(err)
	}
	p := Provider{ID: "manual", ListOff: true, Models: []string{"voice", "dictation", "chat-tts"}}
	if err := catalog.SaveLive(p.ID, "http://127.0.0.1:1/v1", []catalog.Model{{ID: "old-tts", Serves: catalog.ServesSpeech}}); err != nil {
		t.Fatal(err)
	}
	ms := p.AudioModels()
	if len(ms) != 2 || ms[0].ID != "voice" || ms[0].Serves != catalog.ServesSpeech || ms[1].ID != "dictation" || ms[1].Serves != catalog.ServesTranscription {
		t.Fatalf("manual audio ids reclassified by their aliases or old list: %+v", ms)
	}
	ms = (Provider{ID: "plan", Preset: "qwen-token-plan", Key: "fixture"}).AudioModels()
	for _, want := range []struct{ id, kind string }{{"qwen-audio-3.0-tts-plus", catalog.ServesSpeech}, {"qwen-audio-3.0-asr-flash", catalog.ServesTranscription}} {
		if !slices.ContainsFunc(ms, func(m catalog.Model) bool { return m.ID == want.id && m.Serves == want.kind }) {
			t.Errorf("preset audio model not kept by its declared kind: %+v in %+v", want, ms)
		}
	}
}
