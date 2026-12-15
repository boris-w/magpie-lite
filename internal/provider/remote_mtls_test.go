package provider

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A 403 is "isn't shared" only when the magpie there says so. A client
// certificate check's refusal — magpie's own, or a proxy's page in front
// of it — is said as it came, never as sharing to turn on.
func TestRemoteForbiddenSaysWhatRefused(t *testing.T) {
	for name, c := range map[string]struct {
		ctype, body string
		shared      bool
		has         string
	}{
		"not shared (quotas)": {"application/json", `{"error":{"message":"magpie's quotas are told to another machine only when magpie is shared on the local network (Settings → Network and sharing → Share on local network) and the request carries its API key"}}`, true, ""},
		"not shared (guard)":  {"text/plain", "magpie isn't shared on the local network\n", true, ""},
		"no client cert":      {"text/plain", "magpie asks other computers for a client certificate it issued (Settings → Network and sharing → Require a client certificate), and this request came without a good one\n", false, "client certificate"},
		"a proxy's page":      {"text/html", "<html><head><title>403 Forbidden</title></head><body><center><h1>403 Forbidden</h1></center><hr><center>nginx</center></body></html>", false, "client certificate"},
		"empty":               {"text/plain", "", false, "403"},
	} {
		t.Run(name, func(t *testing.T) {
			azureHome(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", c.ctype)
				w.WriteHeader(http.StatusForbidden)
				io.WriteString(w, c.body)
			}))
			t.Cleanup(srv.Close)
			p := Provider{ID: "office", Name: "Office", Preset: RemoteMagpiePreset, Key: "k", Chat: srv.URL, Anthropic: srv.URL}
			for what, err := range map[string]error{
				"cards": func() error {
					_, err := remoteBody(context.Background(), p, http.MethodGet, RemoteCardsPath, remoteWait)
					return err
				}(),
				"key limit": func() error { _, err := askRemoteKeyLimit(context.Background(), p, "k"); return err }(),
			} {
				if err == nil {
					t.Fatalf("%s: no error", what)
				}
				if got := err.Error() == errRemoteNotShared; got != c.shared {
					t.Errorf("%s: %q, isn't shared = %v, want %v", what, err, got, c.shared)
				}
				if c.has != "" && !strings.Contains(err.Error(), c.has) {
					t.Errorf("%s: %q, want it to say %q", what, err, c.has)
				}
				if errors.Is(err, errKeyHeld) {
					t.Errorf("%s: held", what)
				}
			}
		})
	}
}
