package gateway

import (
	"testing"
)

func TestFromLiteRemovesOnlyTheWebsocketLiteMarker(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "metadata with other fields",
			body: `{"client_metadata":{"session_id":"s","ws_request_header_x_openai_internal_codex_responses_lite":"true","x-codex-turn-metadata":"{\"thread_source\":\"thread_title\"}"},"reasoning":{"effort":"low","context":"all_turns"},"input":[]}`,
			want: `{"client_metadata":{"session_id":"s","x-codex-turn-metadata":"{\"thread_source\":\"thread_title\"}"},"reasoning":{"effort":"low"},"input":[]}`,
		},
		{
			name: "boolean marker",
			body: `{"client_metadata":{"ws_request_header_x_openai_internal_codex_responses_lite":true,"session_id":"s"},"input":[]}`,
			want: `{"client_metadata":{"session_id":"s"},"input":[]}`,
		},
		{
			name: "false marker",
			body: `{"client_metadata":{"ws_request_header_x_openai_internal_codex_responses_lite":false},"input":[]}`,
			want: `{"client_metadata":{},"input":[]}`,
		},
		{
			name: "without marker",
			body: `{"client_metadata":{"session_id":"s"},"input":[]}`,
			want: `{"client_metadata":{"session_id":"s"},"input":[]}`,
		},
		{
			name: "non object metadata",
			body: `{"client_metadata":"opaque","input":[]}`,
			want: `{"client_metadata":"opaque","input":[]}`,
		},
		{
			name: "malformed body",
			body: `{"client_metadata":{"ws_request_header_x_openai_internal_codex_responses_lite":true}`,
			want: `{"client_metadata":{"ws_request_header_x_openai_internal_codex_responses_lite":true}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := string(fromLite([]byte(test.body))); got != test.want {
				t.Fatalf("fromLite:\n got %s\nwant %s", got, test.want)
			}
		})
	}
}
