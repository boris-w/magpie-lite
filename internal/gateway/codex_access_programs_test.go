package gateway

import (
	"encoding/json"
	"testing"
)

// json.RawMessage keeps a null the client sent as "null" (the guide's
// refused value), which Request.AccessPrograms carries on.
func TestAccessProgramsNullKept(t *testing.T) {
	r, err := parseResponses([]byte(`{"model":"m","input":"hi","access_programs":null}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(r.AccessPrograms) != "null" {
		t.Fatalf("access_programs %q", r.AccessPrograms)
	}
	var m map[string]json.RawMessage
	json.Unmarshal(buildResponses(r, "m", "chatgpt.com", false), &m)
	if string(m["access_programs"]) != "null" {
		t.Fatalf("built %s", m["access_programs"])
	}
}
