package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/boris-w/magpie-lite/internal/config"
)

func client() *http.Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 3 * time.Minute
	t.MaxIdleConnsPerHost = 8
	return &http.Client{
		Transport: t,
		Timeout:   30 * time.Minute,
		// A configured API key is scoped to exactly one endpoint.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func endpoint(wire config.Protocol, model string, stream bool) string {
	switch wire {
	case config.Anthropic:
		return "/messages"
	case config.Responses:
		return "/responses"
	case config.Gemini:
		method := ":generateContent"
		if stream {
			method = ":streamGenerateContent?alt=sse"
		}
		return "/models/" + url.PathEscape(model) + method
	default:
		return "/chat/completions"
	}
}

func (s *Server) send(ctx context.Context, p config.Provider, wire config.Protocol, path string, body []byte, in http.Header) (*http.Response, error) {
	method := http.MethodPost
	if body == nil {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, method, p.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "magpie-lite")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	switch wire {
	case config.Anthropic:
		req.Header.Set("anthropic-version", "2023-06-01")
		for _, name := range []string{"anthropic-version", "anthropic-beta"} {
			if v := in.Get(name); v != "" {
				req.Header.Set(name, v)
			}
		}
		if p.Key != "" {
			req.Header.Set("x-api-key", p.Key)
		}
	case config.Gemini:
		if p.Key != "" {
			req.Header.Set("x-goog-api-key", p.Key)
		}
	default:
		if p.Key != "" {
			req.Header.Set("Authorization", "Bearer "+p.Key)
		}
	}
	return s.http.Do(req)
}

// Discover never runs in the background. The user selects which returned
// IDs become routable; a refresh cannot silently remove an active route.
func (s *Server) Discover(ctx context.Context, p config.Provider) ([]string, error) {
	if err := p.Prepare(s.store.Load()); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	res, err := s.send(ctx, p, p.Protocol, "/models", nil, nil)
	if err != nil {
		return nil, errors.New("无法连接供应商，请检查地址或网络")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("获取模型失败（HTTP %d），请检查地址和 API Key，或手动填写模型", res.StatusCode)
	}
	var data struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []struct {
			Name string `json:"name"`
			ID   string `json:"id"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&data); err != nil {
		return nil, errors.New("无法解析模型列表，请手动填写模型")
	}
	var names []string
	add := func(name string) {
		if config.ValidModel(name) && name != p.Key {
			names = append(names, name)
		}
	}
	for _, m := range data.Data {
		add(m.ID)
	}
	for _, m := range data.Models {
		n := m.Name
		if n == "" {
			n = m.ID
		}
		add(strings.TrimPrefix(n, "models/"))
	}
	if len(names) == 0 {
		return nil, errors.New("供应商未返回模型，请手动填写模型")
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}
