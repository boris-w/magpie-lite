package settingsapi

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

// home gives the test a home of its own, with no settings.json yet.
func home(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	testenv.SetHome(t, root)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, ".config"))
	t.Setenv("APPDATA", filepath.Join(root, "AppData", "Roaming"))
}

// "Don't ask again" on the Quit question (zhujiu on Discord) holds across
// a save from a page that doesn't send quitNoAsk (the tray panel, or a
// page from before it), and Settings › General's Ask before quitting
// sending it false turns the question back on.
func TestQuitNoAskKeptUnlessSent(t *testing.T) {
	cur := settings.Defaults()
	cur.QuitNoAsk = true
	in, err := Merge([]byte(`{"theme":"dark"}`), cur, false)
	if err != nil {
		t.Fatal(err)
	}
	if !in.QuitNoAsk {
		t.Error("a save that didn't send quitNoAsk turned the Quit question back on")
	}
	in, err = Merge([]byte(`{"theme":"dark","quitNoAsk":false}`), cur, false)
	if err != nil {
		t.Fatal(err)
	}
	if in.QuitNoAsk {
		t.Error("quitNoAsk sent false left the Quit question off")
	}
}

// Show request content (llxth1 on X): a save from a page that doesn't send
// hideRequestText (the tray panel, or a page from before it) keeps it off,
// and one that sends it false turns it back on.
func TestHideRequestTextKeptUnlessSent(t *testing.T) {
	cur := settings.Defaults()
	cur.HideRequestText = true
	in, err := Merge([]byte(`{"theme":"dark"}`), cur, false)
	if err != nil {
		t.Fatal(err)
	}
	if !in.HideRequestText {
		t.Error("a save that didn't send hideRequestText showed request content again")
	}
	in, err = Merge([]byte(`{"theme":"dark","hideRequestText":false}`), cur, false)
	if err != nil {
		t.Fatal(err)
	}
	if in.HideRequestText {
		t.Error("hideRequestText sent false left it on")
	}
}

// Show request content turned on in gateway mode (TuChuan9527 on X) is
// the user's own choice: a save that doesn't send showRequestText (the
// tray panel, a page from before it) keeps it, and one that sends false
// takes it back.
func TestShowRequestTextKeptUnlessSent(t *testing.T) {
	cur := settings.Defaults()
	cur.ShowRequestText = true
	in, err := Merge([]byte(`{"theme":"dark"}`), cur, false)
	if err != nil {
		t.Fatal(err)
	}
	if !in.ShowRequestText {
		t.Error("a save that didn't send showRequestText hid request content again")
	}
	in, err = Merge([]byte(`{"theme":"dark","showRequestText":false}`), cur, false)
	if err != nil {
		t.Fatal(err)
	}
	if in.ShowRequestText {
		t.Error("showRequestText sent false left it on")
	}
}

// netube99 on X: Settings → Images refused minimax-cn/MiniMax-H3-Image with
// "no model … to generate images" when the key serves no chat model.
func TestImageGenAcceptsMiniMaxImageModel(t *testing.T) {
	home(t)
	for _, preset := range []string{"minimax-cn", "minimax"} {
		p, err := provider.FromPreset(preset)
		if err != nil {
			t.Fatal(err)
		}
		p.ID, p.Key, p.NoModels = preset, "key", true
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
		for _, m := range []string{"MiniMax-H3-Image", "MiniMax-H3-Image-Highspeed", "image-01"} {
			body, _ := json.Marshal(map[string]any{"imageGen": preset + "/" + m})
			if _, err := Merge(body, settings.Settings{}, true); err != nil {
				t.Errorf("%s/%s: %v", preset, m, err)
			}
		}
	}
	body, _ := json.Marshal(map[string]any{"imageGen": "minimax-cn/nothing"})
	if _, err := Merge(body, settings.Settings{}, true); err == nil {
		t.Error("a model it doesn't draw was taken")
	}
}

// The models folder is set by Move… on the redaction page, never by a
// settings save, whatever the body says.
func TestRedactModelDirIsNotASettingsSave(t *testing.T) {
	cur := settings.Defaults()
	cur.RedactModelDir = "/models"
	in, err := Merge([]byte(`{"theme":"dark","redactModelDir":"/elsewhere"}`), cur, false)
	if err != nil {
		t.Fatal(err)
	}
	if in.RedactModelDir != "/models" {
		t.Errorf("a save changed the models folder: %q", in.RedactModelDir)
	}
}

// Where the local model runs is set by its own picker, never by a
// settings save: a save from a page that doesn't know it would put the
// model back on the small GPU the user moved it off.
func TestRedactModelDeviceIsNotASettingsSave(t *testing.T) {
	cur := settings.Defaults()
	cur.RedactModelDevice = "Vulkan1"
	for _, body := range []string{`{"theme":"dark"}`, `{"theme":"dark","redactModelDevice":"cpu"}`} {
		in, err := Merge([]byte(body), cur, false)
		if err != nil {
			t.Fatal(err)
		}
		if in.RedactModelDevice != "Vulkan1" {
			t.Errorf("%s changed the device: %q", body, in.RedactModelDevice)
		}
	}
}

// What the allowance cards leave off (Yi_timeL on X): a save that doesn't
// send cardHide (the tray panel, or a page from before it) keeps it, and
// one that sends an empty list shows every part again.
func TestCardHideKeptUnlessSent(t *testing.T) {
	cur := settings.Defaults()
	cur.CardHide = []string{"pace", "whole"}
	in, err := Merge([]byte(`{"theme":"dark"}`), cur, false)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(in.CardHide, cur.CardHide) {
		t.Errorf("a save that didn't send cardHide: %v", in.CardHide)
	}
	in, err = Merge([]byte(`{"theme":"dark","cardHide":[]}`), cur, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(in.CardHide) != 0 {
		t.Errorf("cardHide sent empty: %v", in.CardHide)
	}
}

// Settings › Models › Speech (Hank on Discord) takes a model of its own
// API, "off" or Automatic, and turns away one magpie can't find, as
// Images does: a transcription model isn't one to read text aloud with.
func TestSpeechPicksChecked(t *testing.T) {
	home(t)
	if err := provider.Save(provider.Provider{ID: "voice", Name: "Voice", Chat: "https://voice.example/v1", Key: "key", Models: []string{"gpt-4o-mini-tts", "whisper-1"}}); err != nil {
		t.Fatal(err)
	}
	for _, ok := range []map[string]any{
		{"speechToText": "voice/whisper-1", "textToSpeech": "voice/gpt-4o-mini-tts"},
		{"speechToText": "off", "textToSpeech": "off"},
		{"speechToText": "", "textToSpeech": ""},
	} {
		body, _ := json.Marshal(ok)
		in, err := Merge(body, settings.Settings{}, true)
		if err != nil {
			t.Errorf("%v: %v", ok, err)
		} else if in.SpeechToText != ok["speechToText"] || in.TextToSpeech != ok["textToSpeech"] {
			t.Errorf("%v: kept %q %q", ok, in.SpeechToText, in.TextToSpeech)
		}
	}
	for _, bad := range []map[string]any{
		{"speechToText": "voice/gpt-4o-mini-tts"},
		{"textToSpeech": "voice/whisper-1"},
		{"speechToText": "gone/whisper-1"},
		{"textToSpeech": "gone/tts-1"},
	} {
		body, _ := json.Marshal(bad)
		if _, err := Merge(body, settings.Settings{}, true); err == nil {
			t.Errorf("%v was taken", bad)
		}
	}
}

// How long a held stream waits before its 200 (#1421, LoneFireBlossom): a
// save from a page that doesn't send keepHeldAfter (the tray panel, or a
// page from before it) keeps the user's value, null sets it back to
// magpie's own, and -1 (never) is kept as sent.
func TestKeepHeldAfterKeptUnlessSent(t *testing.T) {
	cur := settings.Defaults()
	n := 30
	cur.KeepHeldAfter = &n
	in, err := Merge([]byte(`{"theme":"dark"}`), cur, false)
	if err != nil {
		t.Fatal(err)
	}
	if in.KeepHeldAfter == nil || *in.KeepHeldAfter != 30 {
		t.Errorf("a save that didn't send keepHeldAfter set it to %v", in.KeepHeldAfter)
	}
	in, err = Merge([]byte(`{"theme":"dark","keepHeldAfter":null}`), cur, false)
	if err != nil {
		t.Fatal(err)
	}
	if in.KeepHeldAfter != nil {
		t.Errorf("keepHeldAfter sent null kept %d", *in.KeepHeldAfter)
	}
	in, err = Merge([]byte(`{"theme":"dark","keepHeldAfter":-1}`), cur, false)
	if err != nil {
		t.Fatal(err)
	}
	if in.KeepHeldAfter == nil || *in.KeepHeldAfter != -1 {
		t.Errorf("keepHeldAfter sent -1 saved %v", in.KeepHeldAfter)
	}
}
