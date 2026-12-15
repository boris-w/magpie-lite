package gateway

import (
	"net/http/httptest"
	"strings"
)

func askGo(s *Server, model string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/v1/chat/completions",
		strings.NewReader(`{"model":"go/`+model+`","stream":true,"messages":[{"role":"user","content":"hello `+model+`"}]}`)))
	return rec
}
