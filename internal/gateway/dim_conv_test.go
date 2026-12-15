package gateway

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func dimRequest(t *testing.T, name string) (ua string, body []byte) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var captured struct {
		UserAgent string          `json:"user_agent"`
		Body      json.RawMessage `json:"body"`
	}
	if err := json.Unmarshal(b, &captured); err != nil {
		t.Fatal(err)
	}
	return captured.UserAgent, captured.Body
}

// Dim's runtime state is no words of the user's: the opening that keeps
// an account (conversationID) and the prompt's first words reach the
// prompt typed, so two Dim sessions of one folder are two conversations.
func TestDimStateIsNotTheUsersWords(t *testing.T) {
	for _, s := range []string{
		`<dim-state source="dim/environment/clients">No client connection is attached.</dim-state>`,
		"<dim-state source=\"dim/environment/date\">2026-12-01</dim-state>",
		"<dim-state source=\"dim/skills/list\">\n- plugin-authoring: Write a TypeScript Dim plugin\n</dim-state>",
	} {
		if got := userWords(s); got != "" {
			t.Errorf("userWords(%q) = %q", s, got)
		}
	}
	// a user who types a tag of their own is still heard
	if got := userWords("<dimension> is wrong"); got == "" {
		t.Error("userWords left out a prompt that begins <dim…")
	}
	_, body := dimRequest(t, "dim_chat.json")
	other := bytes.Replace(body, []byte("Please fix the flaky login test"), []byte("Add a dark mode"), 1)
	if bytes.Equal(body, other) {
		t.Fatal("the prompt is not in the fixture")
	}
	if a, b := conversationID(http.Header{}, body), conversationID(http.Header{}, other); a == b {
		t.Errorf("two Dim sessions with different prompts share conversation %s", a)
	}
}
