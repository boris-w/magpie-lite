package catalog

import (
	"slices"
	"testing"
)

func TestKinds(t *testing.T) {
	for _, c := range []struct{ in, want []string }{
		{nil, nil},
		{[]string{}, []string{}},
		{[]string{"text", "image"}, []string{"text", "image"}},
		{[]string{"text", "image/png", "IMAGE/JPEG", "audio/wav", "video/mp4", "application/pdf", "text/plain"}, []string{"text", "image", "audio", "video", "pdf"}},
		{[]string{"text", "file", "application/zip"}, []string{"text", "file", "application/zip"}},
	} {
		if got := Kinds(c.in); !slices.Equal(got, c.want) || (got == nil) != (c.want == nil) {
			t.Errorf("Kinds(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// A list saved before Kinds, its media types kept as Go gave them and its
// models taken for text-only, is read as seeing from the first read after
// the update, not only once it is fetched again.
func TestSavedMediaTypesListSees(t *testing.T) {
	no := false
	saved := []Model{
		{ID: "kimi-k3", ImageInput: &no, InputModalities: []string{"text", "image/jpeg", "image/png", "video/mp4"}, OutputModalities: []string{"text"}},
		{ID: "glm-5.2", ImageInput: &no, InputModalities: []string{"text"}, OutputModalities: []string{"text"}},
	}
	if err := SaveLive("opencode-go-saved", "https://opencode.ai/zen/go/v1", saved); err != nil {
		t.Fatal(err)
	}
	k := LiveByID("opencode-go-saved", "kimi-k3")
	if len(k) != 1 || k[0].ImageInput == nil || !*k[0].ImageInput || !k[0].Images || !slices.Equal(k[0].InputModalities, []string{"text", "image", "video"}) {
		t.Errorf("kimi-k3 read back as %+v", k)
	}
	g := LiveByID("opencode-go-saved", "glm-5.2")
	if len(g) != 1 || g[0].ImageInput == nil || *g[0].ImageInput || g[0].Images {
		t.Errorf("glm-5.2 read back as %+v", g)
	}
}
