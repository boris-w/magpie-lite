package gateway

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/provider"
	"github.com/yetone/magpie/internal/settings"
)

var pngBytes = []byte("\x89PNG\r\n\x1a\n fake")

// easel is a vendor with an images API model and a chat model that answers
// with an image; what each path was sent is kept.
type easel struct {
	mu   sync.Mutex
	sent map[string][]string
	ct   map[string]string
}

func (e *easel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	e.mu.Lock()
	if e.sent == nil {
		e.sent, e.ct = map[string][]string{}, map[string]string{}
	}
	e.sent[r.URL.Path] = append(e.sent[r.URL.Path], string(body))
	e.ct[r.URL.Path] = r.Header.Get("Content-Type")
	e.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer key" {
		w.WriteHeader(401)
		return
	}
	b64 := base64.StdEncoding.EncodeToString(pngBytes)
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/v1/images/generations", "/v1/images/edits":
		io.WriteString(w, `{"created":1,"data":[{"b64_json":"`+b64+`"}],"usage":{"input_tokens":7,"output_tokens":100}}`)
	case "/v1/chat/completions":
		if !strings.Contains(string(body), `"modalities":["image","text"]`) {
			w.WriteHeader(400)
			return
		}
		if strings.Contains(string(body), "gemini") {
			// AIHubMix's shape: Gemini's parts, under multi_mod_content
			io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"Here you go!","multi_mod_content":[{"text":"Here you go! ","inline_data":{}},{"inline_data":{"data":"`+b64+`","mime_type":"image/png"}}]}}]}`)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"Here it is.","images":[{"type":"image_url","image_url":{"url":"data:image/png;base64,`+b64+`"}}]}}],"usage":{"prompt_tokens":3,"completion_tokens":50}}`)
	default:
		w.WriteHeader(404)
	}
}

func (e *easel) got(path string) []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.sent[path]...)
}

func easeled(t *testing.T) (*Server, *easel) {
	t.Helper()
	fresh(t)
	e := &easel{}
	up := httptest.NewServer(e)
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "art", Name: "Art", Chat: up.URL + "/v1", Key: "key", Models: []string{"text", "gpt-image-1", "painter-image-preview", "gemini-2.5-flash-image"}}); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive("art", up.URL+"/v1", []catalog.Model{{ID: "text"}}); err != nil {
		t.Fatal(err)
	}
	return New(), e
}

type imagesAnswer struct {
	Model string `json:"model"`
	Data  []struct {
		B64 string `json:"b64_json"`
	} `json:"data"`
	Text  string `json:"text"`
	Usage struct {
		Input  int `json:"input_tokens"`
		Output int `json:"output_tokens"`
	} `json:"usage"`
}

func postImages(t *testing.T, s *Server, path, ct, body string) (int, imagesAnswer, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	req.Header.Set("Content-Type", ct)
	s.Handler().ServeHTTP(rec, req)
	var a imagesAnswer
	json.Unmarshal(rec.Body.Bytes(), &a)
	return rec.Code, a, rec.Body.String()
}

func TestImagesAPIModelDraws(t *testing.T) {
	s, e := easeled(t)
	code, a, raw := postImages(t, s, "/v1/images/generations", "application/json", `{"model":"art/gpt-image-1","prompt":"a magpie","size":"1024x1024","n":2}`)
	if code != 200 || len(a.Data) != 1 || a.Usage.Output != 100 {
		t.Fatalf("%d %s", code, raw)
	}
	if b, _ := base64.StdEncoding.DecodeString(a.Data[0].B64); string(b) != string(pngBytes) {
		t.Fatalf("image %q", b)
	}
	sent := e.got("/v1/images/generations")
	if len(sent) != 1 || !strings.Contains(sent[0], `"model":"gpt-image-1"`) || !strings.Contains(sent[0], `"n":2`) || strings.Contains(sent[0], "response_format") {
		t.Fatalf("vendor was sent %v", sent)
	}
}

func TestChatModelDrawsWithModalities(t *testing.T) {
	s, e := easeled(t)
	code, a, raw := postImages(t, s, "/v1/images/generations", "application/json", `{"model":"art/painter-image-preview","prompt":"a magpie","size":"1536x1024","n":2}`)
	if code != 200 || len(a.Data) != 2 || a.Text != "Here it is." || a.Usage.Input != 6 {
		t.Fatalf("%d %s", code, raw)
	}
	sent := e.got("/v1/chat/completions")
	if len(sent) != 2 || !strings.Contains(sent[0], "Aspect ratio: 3:2") {
		t.Fatalf("vendor was sent %v", sent)
	}
}

func TestChatModelsGeminiPartsAreImages(t *testing.T) {
	s, _ := easeled(t)
	code, a, raw := postImages(t, s, "/v1/images/generations", "application/json", `{"model":"art/gemini-2.5-flash-image","prompt":"a magpie"}`)
	if code != 200 || len(a.Data) != 1 || a.Text != "Here you go!" {
		t.Fatalf("%d %s", code, raw)
	}
	if b, _ := base64.StdEncoding.DecodeString(a.Data[0].B64); string(b) != string(pngBytes) {
		t.Fatalf("image %q", b)
	}
}

func TestEditSendsTheImages(t *testing.T) {
	s, e := easeled(t)
	img := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
	code, _, raw := postImages(t, s, "/v1/images/edits", "application/json", `{"model":"art/gpt-image-1","prompt":"make it blue","images":[{"image_url":"`+img+`"},{"image_url":"`+img+`"}]}`)
	if code != 200 {
		t.Fatalf("%d %s", code, raw)
	}
	e.mu.Lock()
	ct := e.ct["/v1/images/edits"]
	e.mu.Unlock()
	sent := e.got("/v1/images/edits")
	if !strings.HasPrefix(ct, "multipart/form-data") || len(sent) != 1 || strings.Count(sent[0], `name="image[]"`) != 2 || !strings.Contains(sent[0], "make it blue") {
		t.Fatalf("vendor was sent %s %v", ct, sent)
	}
	// the chat model is given them in its message
	code, _, raw = postImages(t, s, "/v1/images/edits", "application/json", `{"model":"art/painter-image-preview","prompt":"make it blue","image":"`+img+`"}`)
	if code != 200 || !strings.Contains(e.got("/v1/chat/completions")[0], img) {
		t.Fatalf("%d %s", code, raw)
	}
	// an edit with no image is turned away
	if code, _, _ := postImages(t, s, "/v1/images/edits", "application/json", `{"model":"art/gpt-image-1","prompt":"x"}`); code != 400 {
		t.Fatalf("edit without image: %d", code)
	}
}

func TestDrawerIsTheSettingOrAutomatic(t *testing.T) {
	s, e := easeled(t)
	// no model named: magpie picks one the provider can draw with
	if m, ok := drawer(); !ok || !strings.HasPrefix(m, "art/") {
		t.Fatalf("drawer = %q %v", m, ok)
	}
	st := settings.Load()
	st.ImageGen = "art/painter-image-preview"
	if err := settings.Save(st); err != nil {
		t.Fatal(err)
	}
	code, a, raw := postImages(t, s, "/v1/images/generations", "application/json", `{"prompt":"a magpie"}`)
	if code != 200 || a.Model != "art/painter-image-preview" || len(e.got("/v1/chat/completions")) != 1 {
		t.Fatalf("%d %s", code, raw)
	}
	st.ImageGen = "off"
	settings.Save(st)
	if code, _, raw := postImages(t, s, "/v1/images/generations", "application/json", `{"prompt":"a magpie"}`); code != 400 || !strings.Contains(raw, "Image generation") {
		t.Fatalf("off: %d %s", code, raw)
	}
}

func TestVendorFailureIsSaid(t *testing.T) {
	s, _ := easeled(t)
	p, _ := provider.Find("art")
	p.Key = "wrong"
	provider.Save(*p)
	code, _, raw := postImages(t, s, "/v1/images/generations", "application/json", `{"model":"art/gpt-image-1","prompt":"a magpie"}`)
	if code != 401 || !strings.Contains(raw, "401") {
		t.Fatalf("%d %s", code, raw)
	}
}

func TestViaFor(t *testing.T) {
	google := provider.Provider{Chat: "https://generativelanguage.googleapis.com/v1beta/openai"}
	router := provider.Provider{Chat: "https://openrouter.ai/api/v1"}
	openai := provider.Provider{Chat: "https://api.openai.com/v1"}
	for _, tc := range []struct {
		p     provider.Provider
		model string
		want  drawVia
	}{
		{google, "gemini-2.5-flash-image", viaGemini},
		{google, "imagen-4.0-generate-001", viaImages},
		{router, "openai/gpt-image-2", viaImages},
		{router, "openai/gpt-5-image", viaChat},
		{router, "google/gemini-2.5-flash-image", viaChat},
		{openai, "gpt-image-1", viaImages},
		{openai, "dall-e-3", viaImages},
		{openai, "gpt-5-image", viaChat},
	} {
		if got := viaFor(tc.p, tc.model); got != tc.want {
			t.Errorf("%s at %s: %s, want %s", tc.model, tc.p.Chat, got, tc.want)
		}
	}
}

func TestOpenRouterImagesAPIDrawsImageModels(t *testing.T) {
	fresh(t)
	p := provider.Provider{ID: "openrouter", Name: "OpenRouter", Chat: "https://openrouter.ai/api/v1", Key: "key", Models: []string{"openai/gpt-image-2"}}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	var path, requestBody string
	s := New()
	s.client = &http.Client{Transport: countTransport(func(r *http.Request) (*http.Response, error) {
		path = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		requestBody = string(b)
		response := `{"data":[{"b64_json":"` + base64.StdEncoding.EncodeToString(pngBytes) + `","media_type":"image/png"}],"usage":{"prompt_tokens":3,"completion_tokens":7}}`
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(response))}, nil
	})}
	ref := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes)
	code, answer, raw := postImages(t, s, "/v1/images/generations", "application/json", `{"model":"openrouter/openai/gpt-image-2","prompt":"a magpie","images":["`+ref+`"]}`)
	if code != http.StatusOK || len(answer.Data) != 1 || answer.Usage.Input != 3 || answer.Usage.Output != 7 {
		t.Fatalf("%d %s", code, raw)
	}
	if path != "/api/v1/images" {
		t.Fatalf("OpenRouter was asked at %q, want /api/v1/images", path)
	}
	var got struct {
		Model           string `json:"model"`
		Prompt          string `json:"prompt"`
		InputReferences []struct {
			Type     string `json:"type"`
			ImageURL struct {
				URL string `json:"url"`
			} `json:"image_url"`
		} `json:"input_references"`
	}
	if err := json.Unmarshal([]byte(requestBody), &got); err != nil {
		t.Fatal(err)
	}
	if got.Model != "openai/gpt-image-2" || got.Prompt != "a magpie" || len(got.InputReferences) != 1 || got.InputReferences[0].Type != "image_url" || got.InputReferences[0].ImageURL.URL != ref {
		t.Fatalf("OpenRouter request: %s", requestBody)
	}
}

// An OpenRouter image model whose id names no images API (Riverflow,
// Recraft) draws at its /images when its list says it answers with an
// image alone, as /images/models lists it (iwinux on Discord); a chat image
// model stays on chat completions. A size in pixels goes as aspect_ratio
// and resolution: Riverflow V2 answered "1024x1024" with 400 "does not
// support explicit pixel sizes" on 2026-11-06.
func TestOpenRouterImageOnlyModelsDrawAtItsImageAPI(t *testing.T) {
	fresh(t)
	if err := provider.Save(provider.Provider{ID: "openrouter", Name: "OpenRouter", Chat: "https://openrouter.ai/api/v1", Key: "key"}); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive("openrouter", "https://openrouter.ai/api/v1", []catalog.Model{
		{ID: "sourceful/riverflow-v2-fast", Draws: true, OutputModalities: []string{"image"}},
		{ID: "recraft/recraft-v4-vector", Draws: true, OutputModalities: []string{"image"}},
		{ID: "recraft/recraft-v4.1-flash-v2:free", Draws: true, OutputModalities: []string{"image"}},
		{ID: "google/gemini-2.5-flash-image", Draws: true, OutputModalities: []string{"image", "text"}},
	}); err != nil {
		t.Fatal(err)
	}
	p, _ := provider.Find("openrouter")
	for model, want := range map[string]drawVia{
		"sourceful/riverflow-v2-fast":        viaImages,
		"recraft/recraft-v4-vector":          viaImages,
		"recraft/recraft-v4.1-flash-v2:free": viaImages,
		"google/gemini-2.5-flash-image":      viaChat,
		"openai/gpt-5-image":                 viaChat,
	} {
		if got := viaFor(*p, model); got != want {
			t.Errorf("%s: %s, want %s", model, got, want)
		}
	}
	var path string
	var got map[string]any
	s := New()
	s.client = &http.Client{Transport: countTransport(func(r *http.Request) (*http.Response, error) {
		path = r.URL.Path
		json.NewDecoder(r.Body).Decode(&got)
		response := `{"created":1,"data":[{"b64_json":"` + base64.StdEncoding.EncodeToString(pngBytes) + `","media_type":"image/png"}],"usage":{"prompt_tokens":0,"completion_tokens":1,"total_tokens":1,"cost":0.02}}`
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(response))}, nil
	})}
	for size, want := range map[string]map[string]any{
		"1024x1024": {"aspect_ratio": "1:1"},
		"1536x1024": {"aspect_ratio": "3:2", "resolution": "2K"},
		"16:9":      {"aspect_ratio": "16:9"},
		"auto":      {"size": "auto"},
	} {
		got, path = nil, ""
		code, _, raw := postImages(t, s, "/v1/images/generations", "application/json", `{"model":"openrouter/sourceful/riverflow-v2-fast","prompt":"a magpie","size":"`+size+`"}`)
		if code != http.StatusOK || path != "/api/v1/images" {
			t.Fatalf("%s: %d at %q: %s", size, code, path, raw)
		}
		for _, k := range []string{"size", "aspect_ratio", "resolution"} {
			if got[k] != want[k] {
				t.Errorf("%s: %s = %v, want %v (%v)", size, k, got[k], want[k], got)
			}
		}
	}
	// a variant (AllenH__ on X) is asked by its own id, ":free" and all
	got, path = nil, ""
	code, _, raw := postImages(t, s, "/v1/images/generations", "application/json", `{"model":"openrouter/recraft/recraft-v4.1-flash-v2:free","prompt":"a magpie"}`)
	if code != http.StatusOK || path != "/api/v1/images" || got["model"] != "recraft/recraft-v4.1-flash-v2:free" {
		t.Fatalf("the free Recraft: %d at %q as %v: %s", code, path, got["model"], raw)
	}
}

func TestOpenRouterImagesAPIFailureIsReturnedWithoutChatRetry(t *testing.T) {
	fresh(t)
	if err := provider.Save(provider.Provider{ID: "openrouter", Name: "OpenRouter", Chat: "https://openrouter.ai/api/v1", Key: "key", Models: []string{"openai/gpt-image-2"}}); err != nil {
		t.Fatal(err)
	}
	var paths []string
	s := New()
	s.client = &http.Client{Transport: countTransport(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.URL.Path)
		message := `{"error":{"message":"image model is unavailable on the images endpoint"}}`
		return &http.Response{StatusCode: http.StatusNotFound, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(message))}, nil
	})}
	code, _, raw := postImages(t, s, "/v1/images/generations", "application/json", `{"model":"openrouter/openai/gpt-image-2","prompt":"a magpie"}`)
	if code != http.StatusNotFound || !strings.Contains(raw, "images endpoint") {
		t.Fatalf("%d %s", code, raw)
	}
	if len(paths) != 1 || paths[0] != "/api/v1/images" {
		t.Fatalf("OpenRouter image request paths: %v", paths)
	}
}

func TestAspectOf(t *testing.T) {
	for size, want := range map[string]string{"1024x1024": "1:1", "1536x1024": "3:2", "1024x1536": "2:3", "1792x1024": "16:9", "auto": "", "": "", "4:3": "4:3"} {
		if got := aspectOf(size); got != want {
			t.Errorf("aspectOf(%q) = %q, want %q", size, got, want)
		}
	}
}

func TestVolcengineAgentPlanDrawers(t *testing.T) {
	p, err := provider.FromPreset("volcengine")
	if err != nil {
		t.Fatal(err)
	}
	pr := provider.Preset("volcengine")
	p.Chat, p.Responses, p.Anthropic = pr.Regions[1].Chat, pr.Regions[1].Responses, pr.Regions[1].Anthropic
	ds, want := Drawers(p), p.PlanDrawers()
	if len(ds) == 0 || !slices.EqualFunc(ds, want, func(a, b catalog.Model) bool { return a.ID == b.ID }) {
		t.Fatalf("Agent Plan drawers: %+v, want preset plan's %+v", ds, want)
	}
	p.Chat, p.Responses, p.Anthropic = pr.Regions[0].Chat, pr.Regions[0].Responses, pr.Regions[0].Anthropic
	if ds := Drawers(p); len(ds) != 0 {
		t.Fatalf("Coding Plan drawers: %+v", ds)
	}
}

func TestCatalogDrawers(t *testing.T) {
	fresh(t)
	for _, id := range catalog.Providers() {
		for _, m := range catalog.Drawers(id) {
			if l := strings.ToLower(m.ID); strings.Contains(l, "deep-research") || strings.HasSuffix(l, "/auto") {
				t.Errorf("%s/%s is a drawer", id, m.ID)
			}
		}
	}
}

// A vendor's own list that names image models: they draw, and they aren't
// among the models offered to talk to.
func TestListedImageModelsDraw(t *testing.T) {
	fresh(t)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"data":[{"id":"gpt-5.5"},{"id":"gpt-image-2"},{"id":"flux-kontext-pro"},{"id":"text-embedding-3-small"}]}`)
	}))
	defer up.Close()
	p := provider.Provider{ID: "relay", Name: "Relay", Chat: up.URL + "/v1", Key: "key"}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	ms, err := p.Fetch(t.Context())
	if err != nil || len(ms) != 1 || ms[0].ID != "gpt-5.5" {
		t.Fatalf("fetched %v %v", ms, err)
	}
	if live, _, _ := catalog.Live("relay"); len(live) != 1 {
		t.Fatalf("live %v", live)
	}
	var ids []string
	for _, m := range Drawers(p) {
		ids = append(ids, m.ID)
	}
	if strings.Join(ids, ",") != "gpt-image-2,flux-kontext-pro" {
		t.Fatalf("drawers %v", ids)
	}
}

func TestAspectAmong(t *testing.T) {
	for size, want := range map[string]string{
		"1792x1024": "16:9", "1024x1792": "9:16", "1024x1024": "1:1", "2048x1024": "2:1", "1536x1024": "3:2",
		"16:9": "16:9", "garbage": "", "": "", "0x10": "",
	} {
		if got := aspectAmong(size, grokAspects); got != want {
			t.Errorf("aspectAmong(%q, grok) = %q, want %q", size, got, want)
		}
	}
	// the ratios the other vendors take are unchanged
	if got := aspectOf("1024x1280"); got != "4:5" {
		t.Errorf("aspectOf(1024x1280) = %q, want 4:5", got)
	}
}

// #1837: Agnes answers its image model on chat completions with 400 "is an
// image model. Use /v1/images/generations" (the reporter's words, as omp
// showed them). Its name reads like gemini's -flash image models, which
// chat, so magpie asks chat first; the vendor's refusal sends it to the
// images API, where it draws. The other way round, a refusal on the images
// API naming chat completions sends it to chat. #8958's relay says it with
// a 403 ("仅开放图片接口，请使用 /v1/images/generations"), and is followed
// the same way.
func TestDrawGoesWhereTheVendorPointsIt(t *testing.T) {
	fresh(t)
	b64 := base64.StdEncoding.EncodeToString(pngBytes)
	var mu sync.Mutex
	var paths []string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		chatOnly := strings.Contains(string(body), "chat-drawer")
		switch r.URL.Path {
		case "/v1/chat/completions":
			if strings.Contains(string(body), "image-2.6") {
				// #8958's relay, word for word: its keys reach the images
				// API alone, and it says so with a 403
				w.WriteHeader(403)
				io.WriteString(w, `{"error":{"message":"站点用户 API 仅开放图片接口，请使用 /v1/images/generations 或 /v1/images/edits","type":"permission_error","code":"permission_denied"}}`)
				return
			}
			if !chatOnly {
				w.WriteHeader(400)
				io.WriteString(w, `{"error":{"message":"Model agnes-image-2.5-flash is an image model. Use /v1/images/generations","type":"invalid_request_error"}}`)
				return
			}
			io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok","images":[{"type":"image_url","image_url":{"url":"data:image/png;base64,`+b64+`"}}]}}]}`)
		case "/v1/images/generations":
			if chatOnly {
				w.WriteHeader(400)
				io.WriteString(w, `{"error":{"message":"seedream-chat-drawer draws on /v1/chat/completions"}}`)
				return
			}
			io.WriteString(w, `{"created":1,"data":[{"b64_json":"`+b64+`"}]}`)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "agnes", Name: "Agnes", Chat: up.URL + "/v1", Key: "key", Models: []string{"agnes-image-2.5-flash", "seedream-chat-drawer", "image-2.6"}}); err != nil {
		t.Fatal(err)
	}
	s := New()
	for _, tc := range []struct {
		model string
		want  []string
	}{
		{"agnes/agnes-image-2.5-flash", []string{"/v1/chat/completions", "/v1/images/generations"}},
		{"agnes/seedream-chat-drawer", []string{"/v1/images/generations", "/v1/chat/completions"}},
		{"agnes/image-2.6", []string{"/v1/chat/completions", "/v1/images/generations"}},
	} {
		mu.Lock()
		paths = nil
		mu.Unlock()
		code, a, raw := postImages(t, s, "/v1/images/generations", "application/json", `{"model":"`+tc.model+`","prompt":"a magpie"}`)
		if code != 200 || len(a.Data) != 1 {
			t.Fatalf("%s: %d %s", tc.model, code, raw)
		}
		mu.Lock()
		got := slices.Clone(paths)
		mu.Unlock()
		if !slices.Equal(got, tc.want) {
			t.Fatalf("%s asked %v, want %v", tc.model, got, tc.want)
		}
	}
}

// A 403 that names no other API is the vendor's answer, told as it is:
// the drawing isn't asked again elsewhere.
func TestDrawForbiddenStaysWhereAsked(t *testing.T) {
	fresh(t)
	var mu sync.Mutex
	var paths []string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(403)
		io.WriteString(w, `{"error":{"message":"permission denied","type":"permission_error"}}`)
	}))
	t.Cleanup(up.Close)
	if err := provider.Save(provider.Provider{ID: "locked", Name: "Locked", Chat: up.URL + "/v1", Key: "key", Models: []string{"locked-drawer"}}); err != nil {
		t.Fatal(err)
	}
	code, _, raw := postImages(t, New(), "/v1/images/generations", "application/json", `{"model":"locked/locked-drawer","prompt":"a magpie"}`)
	if code == 200 {
		t.Fatalf("drew: %s", raw)
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(paths, []string{"/v1/chat/completions"}) {
		t.Fatalf("asked %v, want chat completions alone", paths)
	}
}
