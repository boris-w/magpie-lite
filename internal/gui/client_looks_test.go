package gui

import (
	"maps"
	"testing"

	"github.com/yetone/magpie/internal/clientapp"
	"github.com/yetone/magpie/internal/settings"
)

// TJHHHH on Discord: an app found holding a caller's connection gives
// its client the name and icon the system shows it by, until the user
// gives one; the user's name and icon each win over the found one.
func TestFoundAppIsTheClientsLook(t *testing.T) {
	sandboxHome(t)
	clientapp.Remember("Local-Notes", clientapp.App{Name: "Local Notes", Icon: []byte("png")}, func([]byte) (string, error) { return "file:found.png", nil })
	clientapp.Remember("Chatbox", clientapp.App{Name: "Chatbox"}, nil)
	clientapp.Remember("codex", clientapp.App{Name: "Not Codex"}, nil)             // written by hand: a known agent keeps its name
	clientapp.Remember("Cherry-Studio", clientapp.App{Name: "Cherry Studio"}, nil) // so does an app magpie knows as an agent
	looks := func() map[string][2]string {
		out := map[string][2]string{}
		for _, l := range namedClients() {
			out[l.ID] = [2]string{l.Name, l.Icon}
		}
		return out
	}
	want := map[string][2]string{"Local-Notes": {"Local Notes", "file:found.png"}, "Chatbox": {"Chatbox", "generic"}}
	if got := looks(); !maps.Equal(got, want) {
		t.Fatalf("found looks = %v, want %v", got, want)
	}
	s := settings.Load()
	s.ClientLooks = map[string]settings.ClientLook{
		"Local-Notes": {Name: "Notes"},
		"Chatbox":     {Name: "Chatbox", Icon: "file:mine.png"},
	}
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	want = map[string][2]string{"Local-Notes": {"Notes", "file:found.png"}, "Chatbox": {"Chatbox", "file:mine.png"}}
	if got := looks(); !maps.Equal(got, want) {
		t.Errorf("with the user's looks = %v, want %v", got, want)
	}
}
