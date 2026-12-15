// Package console serves the embedded UI. The management API and the model
// APIs deliberately authenticate with different keys.
package console

import (
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"strings"

	"github.com/boris-w/magpie-lite/internal/config"
	"github.com/boris-w/magpie-lite/internal/gateway"
)

//go:embed web/*
var assets embed.FS

func Handler(store *config.Store, gw *gateway.Server, version string) http.Handler {
	mux := http.NewServeMux()
	files, _ := fs.Sub(assets, "web")
	ui := http.FileServerFS(files)
	for _, p := range []string{"/{$}", "/app.js", "/style.css", "/bird.svg"} {
		mux.Handle("GET "+p, ui)
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, map[string]string{"status": "ok"})
	})
	admin := http.NewServeMux()
	admin.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		c := store.Load()
		reply(w, 200, map[string]any{"config": c.Redacted(), "stats": gw.Stats(), "version": version})
	})
	admin.HandleFunc("GET /api/stats", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, gw.Stats()) })
	admin.HandleFunc("GET /api/key", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, map[string]string{"key": store.Load().GatewayKey})
	})
	admin.HandleFunc("PUT /api/config", func(w http.ResponseWriter, r *http.Request) {
		var settings config.Settings
		if !decode(w, r, &settings) {
			return
		}
		result(w, store.Save(settings))
	})
	admin.HandleFunc("POST /api/rotate", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Revision uint64 `json:"revision"`
		}
		if !decode(w, r, &body) {
			return
		}
		result(w, store.Rotate(body.Revision))
	})
	admin.HandleFunc("POST /api/discover", func(w http.ResponseWriter, r *http.Request) {
		var p config.Provider
		if !decode(w, r, &p) {
			return
		}
		models, err := gw.Discover(r.Context(), p)
		if err != nil {
			result(w, err)
			return
		}
		reply(w, 200, map[string]any{"models": models})
	})
	mux.Handle("/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Magpie-Admin")), []byte(store.Load().AdminKey)) != 1 {
			reply(w, 401, map[string]string{"error": "管理链接无效，请使用终端显示的完整链接"})
			return
		}
		admin.ServeHTTP(w, r)
	}))
	mux.Handle("/", gw.Handler())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; object-src 'none'")
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		origin := r.Header.Get("Origin")
		if (host != "127.0.0.1" && host != "localhost" && host != "::1") || (origin != "" && origin != "http://"+r.Host) {
			http.Error(w, "local requests only", 403)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, config.MaxBytes))
	d.DisallowUnknownFields()
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") || d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		reply(w, 400, map[string]string{"error": "配置格式无效或超过 2 MiB"})
		return false
	}
	return true
}
func result(w http.ResponseWriter, err error) {
	if err == nil {
		w.WriteHeader(204)
		return
	}
	status, msg := 400, err.Error()
	var pathErr *fs.PathError
	switch {
	case errors.Is(err, config.ErrConflict):
		status = 409
	case errors.As(err, &pathErr):
		status, msg = 500, "配置保存失败，请检查文件权限或磁盘空间"
	}
	reply(w, status, map[string]string{"error": msg})
}
func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
