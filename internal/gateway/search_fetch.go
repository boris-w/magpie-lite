package gateway

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/tidwall/gjson"

	"github.com/yetone/magpie/internal/provider"
)

// The web search MCP server's second tool, web_fetch (#2286, blackrion):
// an agent that found a page with web_search, and has no fetch tool of its
// own, reads it. The URL is the agent's, so the page is downloaded the way
// a caller's image is (publicClient): from public addresses only, through
// every redirect, so a gateway key's holder can't have magpie read a
// service only this computer, or the user's network, reaches. A page is
// read for at most webFetchTimeout and webFetchRead bytes; an HTML page is
// given as Markdown-like text, other text as it is, anything else refused.
// A long page comes in parts of max_chars characters, offset naming where
// the next starts. A search API a plugin gives may read the page in
// magpie's place, when the user picked it (page_reader.go).

const fetchMCPTool = "web_fetch"

const (
	webFetchTimeout  = 30 * time.Second
	webFetchRead     = 5 << 20
	webFetchChars    = 20000
	webFetchMaxChars = 100000
)

func fetchTool() map[string]any {
	return map[string]any{
		"name":        fetchMCPTool,
		"title":       "Web fetch",
		"description": "Fetch a web page by its http(s) URL and return its text (an HTML page as Markdown, with its links). A long page comes in parts: the answer says the offset to read on from.",
		"inputSchema": json.RawMessage(`{"type":"object","properties":{"url":{"type":"string","description":"The page's http:// or https:// URL"},"max_chars":{"type":"integer","description":"At most this many characters (default 20000, at most 100000)"},"offset":{"type":"integer","description":"The character to start from, to read on in a long page (default 0)"}},"required":["url"]}`),
		"annotations": map[string]any{"readOnlyHint": true, "openWorldHint": true},
	}
}

type fetchArgs struct {
	URL      string `json:"url"`
	MaxChars int    `json:"max_chars"`
	Offset   int    `json:"offset"`
}

func bridgeFetchTool(tools []Tool) Tool {
	name := fetchMCPTool
	for n := 2; slices.ContainsFunc(tools, func(t Tool) bool { return t.Name == name }); n++ {
		name = fmt.Sprintf("%s_%d", fetchMCPTool, n)
	}
	t := fetchTool()
	return Tool{
		Name:        name,
		Description: t["description"].(string),
		Schema:      t["inputSchema"].(json.RawMessage),
	}
}

func isClientFetchToolName(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "webfetch", "web_fetch", "fetch_url", "read_url":
		return true
	}
	return false
}

// clientOffersFetch reports whether the client offered a URL-fetching tool of
// its own (declared on tools, including defer_loading, or carried inline in
// Anthropic's deferred tool_addition / tool_definition blocks). Anthropic's
// hosted server-side web_fetch_* tools carry no input_schema and are not
// client-executed, so they leave magpie's web_fetch available.
func clientOffersFetch(req *Request, from provider.Protocol, body []byte) bool {
	for _, t := range req.Tools {
		if isClientFetchToolName(t.Name) {
			return true
		}
	}
	if from == provider.Anthropic && hasDeferredTools(body) {
		for _, t := range gjson.GetBytes(withoutDeferredTools(body), "tools").Array() {
			typ := t.Get("type").String()
			if typ != "" && typ != "custom" && !t.Get("input_schema").Exists() {
				continue
			}
			if isClientFetchToolName(t.Get("name").String()) {
				return true
			}
		}
	}
	return false
}

// fetchPart is what web_fetch answers: where the page was read from, its
// title, and the part of its text from offset, at most limit characters,
// saying where the rest starts.
func fetchPart(final, title, text string, offset, limit int) string {
	var b strings.Builder
	b.WriteString("URL: " + final + "\n")
	if title != "" {
		b.WriteString("Title: " + title + "\n")
	}
	b.WriteString("\n")
	runes := []rune(text)
	if offset >= len(runes) {
		if len(runes) == 0 {
			b.WriteString("(the page has no text)")
		} else {
			fmt.Fprintf(&b, "(the page has %d characters, none from offset %d)", len(runes), offset)
		}
		return b.String()
	}
	end := min(offset+limit, len(runes))
	b.WriteString(string(runes[offset:end]))
	if end < len(runes) {
		fmt.Fprintf(&b, "\n\n[%d more characters: call web_fetch with offset=%d to read on]", len(runes)-end, end)
	}
	return b.String()
}
