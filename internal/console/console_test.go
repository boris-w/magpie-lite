package console

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/boris-w/magpie-lite/internal/config"
	"github.com/boris-w/magpie-lite/internal/gateway"
)

func TestManagement(t *testing.T) {
	store, err := config.Open(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	h := Handler(store, gateway.New(store), "demo")
	initial := store.Load()
	admin, key := initial.AdminKey, initial.GatewayKey
	do := func(method, path, body, credential string, status int) string {
		t.Helper()
		req := httptest.NewRequest(method, "http://127.0.0.1:3426"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Magpie-Admin", credential)
		req.Header.Set("Authorization", "Bearer "+credential)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s got %d, want %d", method, path, w.Code, status)
		}
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") || w.Header().Get("Referrer-Policy") != "no-referrer" {
			t.Fatal("missing browser policy")
		}
		if strings.Contains(w.Body.String(), admin) || strings.Contains(w.Body.String(), "upstream-fixture") {
			t.Fatal("credential in reply")
		}
		return w.Body.String()
	}
	for _, path := range []string{"/", "/style.css", "/app.js", "/bird.svg", "/healthz"} {
		if do("GET", path, "", "", 200) == "" {
			t.Errorf("empty %s", path)
		}
	}
	for _, secret := range []string{"", key} {
		do("GET", "/api/state", "", secret, 401)
		do("GET", "/api/key", "", secret, 401)
		do("PUT", "/api/config", "{}", secret, 401)
		do("POST", "/api/rotate", "{}", secret, 401)
		do("POST", "/api/discover", "{}", secret, 401)
	}
	do("GET", "/v1/models", "", admin, 401)
	do("GET", "/v1/models", "", key, 200)
	for _, input := range []string{"", "null", "[]", `{} {}`, `{"revision":1,"adminKey":"x"}`, `{"revision":1,"providers":[{"typo":123}]}`} {
		status := 400
		if input == "null" {
			status = 409
		}
		do("PUT", "/api/config", input, admin, status)
	}
	body := `{"revision":1,"providers":[{"id":"a","key":"upstream-fixture","protocol":"chat","baseURL":"https://example.org","models":["m"]}],"routes":[]}`
	do("PUT", "/api/config", body, admin, 204)
	do("PUT", "/api/config", body, admin, 409)
	state := do("GET", "/api/state", "", admin, 200)
	if strings.Contains(state, key) || !strings.Contains(state, `"keepKey":true`) {
		t.Fatal("invalid public state")
	}
	input := strings.Replace(body, "example.org", "other.example.org", 1)
	input = strings.Replace(input, `"key":"upstream-fixture"`, `"keepKey":true`, 1)
	input = strings.Replace(input, `"revision":1`, `"revision":2`, 1)
	do("PUT", "/api/config", input, admin, 400)
	if store.Load().Providers[0].Key != "upstream-fixture" {
		t.Fatal("lost provider key")
	}
	do("POST", "/api/rotate", `{"revision":2}`, admin, 204)
	do("GET", "/v1/models", "", key, 401)
	var data struct{ Key string }
	if err := json.Unmarshal([]byte(do("GET", "/api/key", "", admin, 200)), &data); err != nil || data.Key == key || data.Key == "" {
		t.Fatal("invalid rotated key")
	}
	do("GET", "/v1/models", "", data.Key, 200)
	do("GET", "/api/stats", "", admin, 200)
}

func TestLocalOnly(t *testing.T) {
	store, err := config.Open(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	h := Handler(store, gateway.New(store), "test")
	for _, tc := range []struct {
		host, origin string
		status       int
	}{
		{"localhost:3426", "http://localhost:3426", 200},
		{"127.0.0.1:3426", "", 200},
		{"other.example:3426", "", 403},
		{"localhost:3426", "http://other.example", 403},
		{"localhost:3426", "null", 403},
	} {
		req := httptest.NewRequest("GET", "http://"+tc.host+"/healthz", nil)
		req.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Errorf("host=%s origin=%s got %d", tc.host, tc.origin, w.Code)
		}
	}
}
