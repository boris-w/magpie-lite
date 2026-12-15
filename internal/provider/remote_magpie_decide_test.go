package provider

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/yetone/magpie/internal/catalog"
)

func TestRemoteMagpieUnlistedDecisions(t *testing.T) {
	azureHome(t)
	p := normalize(Provider{ID: "office", Preset: RemoteMagpiePreset, Chat: "http://127.0.0.1:1/typesafe"})
	if err := Save(p); err != nil {
		t.Fatal(err)
	}
	if err := catalog.SaveLive(p.ID, p.Chat, []catalog.Model{
		{ID: "judge/custom", Decides: true},
		{ID: "judge/jev-preview"},
	}); err != nil {
		t.Fatal(err)
	}
	if got, ok := resolveDecideModel(p, "judge/custom"); !ok || got != "judge/custom" {
		t.Fatalf("listed decision: %q %v", got, ok)
	}
	for _, name := range []string{"judge/missing", "judge/jev-preview", "jev-latest", "jev-preview", "typesafe-ai/jev", "@cf/cloudflare/clef"} {
		if got, ok := resolveDecideModel(p, name); ok || got != "" {
			t.Errorf("unlisted decision %q resolved as %q", name, got)
		}
		if _, _, err := RouteDecider(p.ID + "/" + name); err == nil {
			t.Errorf("unlisted decision %q routed", name)
		}
	}
}

func TestRemoteMagpieEndpointTests(t *testing.T) {
	for _, decisions := range []bool{false, true} {
		t.Run(fmt.Sprint(decisions), func(t *testing.T) {
			azureHome(t)
			var lists atomic.Int32
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/v1/models" {
					lists.Add(1)
					list := `{"data":[{"id":"lib/m1"}`
					if decisions {
						list += `,{"id":"judge/custom","kind":"decision"}`
					}
					io.WriteString(w, list+`]}`)
					return
				}
				io.WriteString(w, `{"choices":[{"message":{"content":"hello"}}]}`)
			}))
			t.Cleanup(up.Close)
			if err := Save(Provider{ID: "office", Preset: RemoteMagpiePreset, Chat: up.URL, Key: "remote-key"}); err != nil {
				t.Fatal(err)
			}
			p, _ := Find("office")
			var decide []Result
			for _, r := range p.Test(context.Background()) {
				if r.Protocol == "decide" {
					decide = append(decide, r)
				} else if !r.OK || r.Model != "lib/m1" {
					t.Errorf("conversation probe: %+v", r)
				}
			}
			if decisions {
				if len(decide) != 1 || !decide[0].OK || decide[0].Model != "judge/custom" {
					t.Errorf("listed decision probe: %+v", decide)
				}
			} else if len(decide) != 0 {
				t.Errorf("unlisted decision reported as tested: %+v", decide)
			}
			if n := lists.Load(); n != 1 {
				t.Errorf("model list fetched %d times; want once", n)
			}
		})
	}
}
