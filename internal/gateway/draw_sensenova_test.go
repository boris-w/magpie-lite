package gateway

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
)

// senseNova is token.sensenova.cn as its docs describe it: an OpenAI
// model list, /images/generations in JSON, /images/edits in JSON alone
// with the images as [{"image_url": "data:…"}] (a multipart form is
// turned away), and a link unless b64_json is asked for.
type senseNova struct {
	mu   sync.Mutex
	sent map[string][]string
}

func (v *senseNova) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	v.mu.Lock()
	if v.sent == nil {
		v.sent = map[string][]string{}
	}
	v.sent[r.URL.Path] = append(v.sent[r.URL.Path], string(body))
	v.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/v1/models":
		io.WriteString(w, `{"object":"list","data":[{"id":"sensenova-6.8-flash-lite","object":"model"},{"id":"sensenova-u1.5-lite","object":"model"}]}`)
	case "/v1/images/generations", "/v1/images/edits":
		var req struct {
			Format string `json:"response_format"`
			Images []struct {
				URL string `json:"image_url"`
			} `json:"images"`
		}
		if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || json.Unmarshal(body, &req) != nil {
			w.WriteHeader(400)
			io.WriteString(w, `{"error":{"message":"invalid request body"}}`)
			return
		}
		if r.URL.Path == "/v1/images/edits" && (len(req.Images) == 0 || !strings.HasPrefix(req.Images[0].URL, "data:image/")) {
			w.WriteHeader(400)
			io.WriteString(w, `{"error":{"message":"images is required"}}`)
			return
		}
		if req.Format != "b64_json" {
			io.WriteString(w, `{"created":1,"data":[{"url":"https://sensenova.invalid/out.png"}]}`)
			return
		}
		io.WriteString(w, `{"created":1,"data":[{"b64_json":"`+base64.StdEncoding.EncodeToString(pngBytes)+`"}]}`)
	default:
		w.WriteHeader(404)
	}
}

func (v *senseNova) got(path string) []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return append([]string(nil), v.sent[path]...)
}

// sentJSON is the last body v was sent at path, as JSON.
func (v *senseNova) sentJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	sent := v.got(path)
	if len(sent) == 0 {
		t.Fatalf("nothing was sent to %s", path)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(sent[len(sent)-1]), &m); err != nil {
		t.Fatalf("%s was sent %q: %v", path, sent[len(sent)-1], err)
	}
	return m
}

// dall-e answers in a link unless asked otherwise, as SenseNova's U1
// does: a caller asking for url is answered by the link, not the bytes.
func TestDallEKeepsAskedURL(t *testing.T) {
	fresh(t)
	v := &senseNova{}
	up := httptest.NewServer(v)
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "art", Name: "Art", Chat: up.URL + "/v1", Key: "key", Models: []string{"text", "dall-e-3"}}); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive("art", up.URL+"/v1", []catalog.Model{{ID: "text"}}); err != nil {
		t.Fatal(err)
	}
	s := New()
	code, _, raw := postImages(t, s, "/v1/images/generations", "application/json", `{"model":"art/dall-e-3","prompt":"a magpie","response_format":"url"}`)
	if code != 200 {
		t.Fatalf("%d %s", code, raw)
	}
	if m := v.sentJSON(t, "/v1/images/generations"); m["response_format"] != "url" {
		t.Fatalf("sent %v", m)
	}
	if got := imageURLs(t, raw); len(got) != 1 || got[0] != "https://sensenova.invalid/out.png" {
		t.Fatalf("asked for url, answered %s", raw)
	}
	code, a, raw := postImages(t, s, "/v1/images/generations", "application/json", `{"model":"art/dall-e-3","prompt":"a magpie"}`)
	if code != 200 || len(a.Data) != 1 || a.Data[0].B64 == "" {
		t.Fatalf("%d %s", code, raw)
	}
	if m := v.sentJSON(t, "/v1/images/generations"); m["response_format"] != "b64_json" {
		t.Fatalf("sent %v", m)
	}
}
