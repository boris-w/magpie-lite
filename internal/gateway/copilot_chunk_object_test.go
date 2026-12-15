package gateway

import (
	"strings"
	"testing"
)

func TestChatTidyChunkObjectIncremental(t *testing.T) {
	present := `data: {"object":"custom","choices":[]}`
	missing := `data: {"choices":[],"id":"later"}`
	tidy := chatTidy{object: true}
	if got := string(tidy.write([]byte(present + "\n" + missing))); got != present+"\n" {
		t.Fatalf("first read = %q, want only the complete line", got)
	}
	got := string(tidy.write([]byte("\n")))
	got += string(tidy.flush())
	if !strings.Contains(got, `"object":"chat.completion.chunk"`) || !strings.Contains(got, `"id":"later"`) {
		t.Fatalf("second read = %q", got)
	}
}

func TestChatTidyChunkObjectMixedReads(t *testing.T) {
	missing := `data: {"choices":[{"delta":{"content":"Hi","object":"nested"}}],"id":"c"}`
	present := `data: {"object":"chat.completion.chunk","choices":[]}`
	for _, input := range []string{
		present + "\n" + missing + "\n",
		missing + "\n" + present + "\n",
	} {
		for _, step := range []int{1, len(input)} {
			tidy := chatTidy{object: true}
			var out []byte
			for i := 0; i < len(input); i += step {
				out = append(out, tidy.write([]byte(input[i:min(i+step, len(input))]))...)
			}
			out = append(out, tidy.flush()...)
			if got := strings.Count(string(out), `"object":"chat.completion.chunk"`); got != 2 {
				t.Fatalf("object chunks = %d for %q: %s", got, input, out)
			}
		}
	}
}
