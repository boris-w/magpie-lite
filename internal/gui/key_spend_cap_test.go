package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// #8308 through the provider editor's own route: a monthly spend cap keeps
// its reset day, time and zone and publishes the next reset, while an
// invalid reset is refused.
func TestKeySpendCapCustomMonthlyRoute(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("APPDATA", filepath.Join(h, "AppData"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(h, ".data"))
	mux := http.NewServeMux()
	providerRoutes(mux, nil)
	call := func(path, body string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("POST", path, strings.NewReader(body)))
		return w
	}
	if w := call("/api/provider/save", `{"id":"relay","name":"Relay","chat":"http://127.0.0.1:1/v1","key":"sk-a","new":true}`); w.Code != http.StatusOK {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	key := provider.KeyID("sk-a")
	body := `{"id":"relay","account":"` + key + `","spend":{"usd":20,"period":"month","monthly":{"day":17,"hour":16,"minute":30,"zone":"Asia/Shanghai"}}}`
	if w := call("/api/provider/keyspendcap", body); w.Code != http.StatusOK {
		t.Fatalf("spend cap: %d %s", w.Code, w.Body)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/providers", nil))
	var out struct {
		Providers []struct {
			ID      string `json:"id"`
			KeyList []struct {
				ID    string             `json:"id"`
				Spend *provider.KeySpend `json:"spend"`
			} `json:"keyList"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	var spend *provider.KeySpend
	for _, p := range out.Providers {
		if p.ID != "relay" {
			continue
		}
		for _, k := range p.KeyList {
			if k.ID == key {
				spend = k.Spend
			}
		}
	}
	if spend == nil || spend.Monthly == nil || *spend.Monthly != (provider.SpendMonthlyReset{Day: 17, Hour: 16, Minute: 30, Zone: "Asia/Shanghai"}) ||
		spend.Reset == nil || spend.Reset.IsZero() {
		t.Fatalf("custom monthly cap %+v", spend)
	}
	bad := `{"id":"relay","account":"` + key + `","spend":{"usd":20,"period":"month","monthly":{"day":32}}}`
	if w := call("/api/provider/keyspendcap", bad); w.Code == http.StatusOK {
		t.Fatalf("day 32 accepted: %s", w.Body)
	}
}
