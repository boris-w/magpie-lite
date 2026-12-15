package gateway

import (
	"net/http"
	"testing"
	"time"
)

func TestResetsIn(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	for body, want := range map[string]time.Duration{
		`{"error":{"type":"usage_limit_reached","resets_at":1003600,"resets_in_seconds":5}}`: time.Hour,
		`{"error":{"type":"usage_limit_reached","resets_in_seconds":90}}`:                    90 * time.Second,
		`{"error":{"resets_at":999000}}`:                                                     0,
		`{"error":{"message":"quota"}}`:                                                      0,
		`not json`:                                                                           0,
		// a stream's error frame, kept as its error object alone
		`{"message":"豆包工作：本月额度已用完","type":"doubao_quota","status":429,"resets_at":1003600}`: time.Hour,
		`{"message":"quota","resets_in_seconds":90}`:                                        90 * time.Second,
		`{"message":"quota","resets_at":999000}`:                                            0,
	} {
		if got := resetsIn([]byte(body), now); got != want {
			t.Errorf("%s: %v, want %v", body, got, want)
		}
	}
}

func TestCallKind(t *testing.T) {
	for want, h := range map[string]map[string]string{
		"":             {},
		"guardian":     {"x-openai-subagent": " guardian ", "x-openai-codex-luna-reserve": "true"},
		"thread_title": {"x-openai-subagent": "thread_title"},
		"memgen":       {"x-openai-memgen-request": "1"},
		"luna_reserve": {"x-openai-codex-luna-reserve": "true"},
	} {
		hh := http.Header{}
		for k, v := range h {
			hh.Set(k, v)
		}
		if got := callKind(hh); got != want {
			t.Errorf("%v: %q, want %q", h, got, want)
		}
	}
	for k, want := range map[string]bool{
		"x-openai-subagent": true, "X-Codex-Turn-Metadata": true, "X-Codex-Turn-State": false, "x-openai-codex-luna-reserve": false, "X-OpenAI-Account-Routing-Override": false, "session_id": true, "Session_id": true, "session-id": true, "Thread-Id": true,
		"Authorization": false, "chatgpt-account-id": false, "x-oai-attestation": false,
		"x-openai-actor-authorization": false, "User-Agent": false, "Cookie": false,
	} {
		if codexHeader(k) != want {
			t.Errorf("codexHeader(%q) = %v", k, !want)
		}
	}
}
