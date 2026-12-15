package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
)

// modelsAsked is a vendor answering every chat but busy on the models in
// busy, keeping which models it was asked for.
type modelsAsked struct {
	mu    sync.Mutex
	asked []string
	busy  map[string]bool
}

func (v *modelsAsked) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Model string `json:"model"`
	}
	b, _ := io.ReadAll(r.Body)
	json.Unmarshal(b, &body)
	v.mu.Lock()
	v.asked = append(v.asked, body.Model)
	v.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if v.busy[body.Model] {
		w.WriteHeader(503)
		io.WriteString(w, `{"error":{"message":"the model is busy"}}`)
		return
	}
	io.WriteString(w, `{"id":"x","model":"`+body.Model+`","choices":[{"index":0,"message":{"role":"assistant","content":"from `+body.Model+`"},"finish_reason":"stop"}],`+
		`"usage":{"prompt_tokens":3000,"completion_tokens":5}}`)
}

func (v *modelsAsked) models() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return slices.Clone(v.asked)
}

// Sun QAQ on Discord: a routing group of Hy4-Flash, Hy-Image-3.5-preview
// and seedance-2-5, in that order, on one provider. Hy4-Flash was busy,
// and the agent's conversation went on to the image model and the video
// model as chats: Usage had rows of 60k tokens on seedance-2-5 and
// Hy-Image-3.5-preview, 4 to 7 tries each. A group is a list to fall back
// on, not a pipeline, so a chat never reaches a member that only makes
// images or videos, whatever the group's routing and whether the
// provider's picks name them or it has none (a relay's list that says no
// kind). The images route still draws on the image member.
func TestChatGroupSkipsImageAndVideoMembers(t *testing.T) {
	const hy, img, video = "Hy4-Flash", "Hy-Image-3.5-preview", "seedance-2-5"
	for _, routing := range []string{"", provider.Ordered, provider.Drain} {
		for _, picked := range []bool{false, true} {
			name := routing
			if picked {
				name += "-picked"
			}
			t.Run(name, func(t *testing.T) {
				fresh(t)
				v := &modelsAsked{busy: map[string]bool{hy: true}}
				up := httptest.NewServer(v)
				t.Cleanup(up.Close)
				p := provider.Provider{ID: "tokenhub", Name: "TokenHub", Key: "k", Chat: up.URL + "/v1"}
				if picked {
					p.Models = []string{hy, img, video}
				}
				if err := provider.Save(p); err != nil {
					t.Fatal(err)
				}
				if !picked {
					// its list, as a relay's that marks no kind
					if err := catalog.SaveLive(p.ID, p.Chat, []catalog.Model{{ID: hy}, {ID: img}, {ID: video}}); err != nil {
						t.Fatal(err)
					}
				}
				if err := provider.SaveGroup(provider.Group{ID: "group-3", Name: "group-3", Routing: routing, Patience: provider.PatienceOff,
					Members: []string{"tokenhub/" + hy, "tokenhub/" + img, "tokenhub/" + video}}); err != nil {
					t.Fatal(err)
				}
				code, body := postAs(t, New(), "", `{"model":"group/group-3","messages":[{"role":"user","content":"hi"}]}`)
				asked := v.models()
				if !slices.Contains(asked, hy) || slices.Contains(asked, img) || slices.Contains(asked, video) {
					t.Fatalf("%d %s: the vendor was asked %v, an image or video model among them", code, body, asked)
				}
				if code == 200 {
					t.Fatalf("answered by a member that isn't a chat model: %s", body)
				}
				_, ms, ok := provider.FindGroup("group/group-3")
				if !ok || len(ms) != 1 || ms[0].Model != hy {
					var got []string
					for _, m := range ms {
						got = append(got, m.Provider.ID+"/"+m.Model)
					}
					t.Fatalf("the group's chat members: %v", got)
				}
				if _, ms, _ := drawingMembers("group/group-3"); !slices.ContainsFunc(ms, func(m provider.Member) bool { return m.Model == img }) {
					t.Fatalf("the images route lost its image member: %v", ms)
				}
			})
		}
	}
}
