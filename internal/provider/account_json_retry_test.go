package provider

import (
	"testing"
)

// 蛋仔 on Discord (12-14): with many ChatGPT accounts on Usage, a few of
// them said "As of … — couldn't be read just now" and "Couldn't reach
// ChatGPT" while the others read, a refresh cleared it, and it came back
// a while later. Every account's read goes to one host over HTTP/1.1
// (codexBackend), whose transport keeps two idle connections to it; HTTP/1.1
// has no ping to find one whose path died while it sat idle (a proxy's
// way out, a NAT forgetting the flow), so the next reads handed one waited
// out their whole 20 seconds and failed, and nothing tried again. A dead
// connection, or one dropped as it was dialled, is now tried once more on
// a connection of its own.

// Go's words for a connection the path dropped say nothing about the
// account: the last reading stands under them as under EOF.
func TestDroppedConnectionWordsArePassing(t *testing.T) {
	for _, s := range []string{
		"couldn't reach chatgpt.com for the usage read: http: server closed idle connection",
		"couldn't reach chatgpt.com for the usage read: write tcp 127.0.0.1:50000->127.0.0.1:7901: write: broken pipe",
		"couldn't reach chatgpt.com for the usage read: net/http: HTTP/1.x transport connection broken: malformed HTTP response",
		"couldn't reach chatgpt.com for the usage read: EOF",
	} {
		if !passing.MatchString(s) {
			t.Errorf("%q isn't passing", s)
		}
	}
	for _, s := range []string{"couldn't reach chatgpt.com for the usage read: tls: failed to verify certificate: x509: certificate signed by unknown authority", "HTTP 401: token expired"} {
		if passing.MatchString(s) {
			t.Errorf("%q is passing", s)
		}
	}
}
